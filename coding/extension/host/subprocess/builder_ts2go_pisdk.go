package subprocess

// The pisdk shim path (T12): wires the embedded pi SDK shim modules from
// lib/ts2goext/pisdk into the ts2go build through moduleAliases. T6 removed
// the regex stub-synthesis pipeline from builder_ts2go_pi.go, so this is the
// only ts2go bridge path; host contracts come from pisdk.HostDeclarations()
// and the shim modules satisfy the compiler constraints directly (factories
// instead of constructing imported classes, no subclassing of imported
// classes).
//
// What the shim path keeps from the shared lowering passes:
//   - rewritePiDefaultExport (default-exported factory -> __pi_extension)
//   - piLocalJSToTS (local .js specifiers resolve as .ts)
//   - rewritePiErrors (new Error(...) -> new __PiError(...); the compiler
//     only supports `new` on class declarations) and the global preamble
//     that declares process/performance and defines __PiError
//   - rewritePiUICustomGenerics (erases type arguments the shim UI.custom
//     signature would reject)
//   - namespace-import flattening (rewritePiSDKNodeImports; the compiler
//     rejects `import * as ns` outright)
//   - a shim-specific Register/Command/Event wrapper (piSDKAPIWrapper) that
//     imports the bridge entry points from the shim modules
//
// What is gone: the SDK-specifier synthesis passes (rewritePiImports,
// writePiAmbientModules, writePiNodeModules, the __pi_*.ts stub files and
// value stubs). Specifier resolution, the registration surface, and the
// host-call contract come from pisdk instead.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/MichaelKinsy/PiG/lib/ts2goext/pisdk"
)

// pisdkShimFingerprint digests the embedded shim surface the shim path feeds
// the compiler: every module alias with its target and source, plus the
// hostDeclarations contract. It is folded into ts2goShimFingerprint so the
// extension-binary cache key tracks shim changes.
func pisdkShimFingerprint() string {
	h := sha256.New()
	sources := pisdk.Sources()
	aliases := pisdk.ModuleAliases()
	specs := make([]string, 0, len(aliases))
	for spec := range aliases {
		specs = append(specs, spec)
	}
	sort.Strings(specs)
	for _, spec := range specs {
		target := aliases[spec]
		source := sources[target]
		_, _ = io.WriteString(h, "alias\x00"+spec+"\x00"+target+"\x00"+source+"\x00")
	}
	declarations, err := json.Marshal(pisdk.HostDeclarations())
	if err != nil {
		_, _ = io.WriteString(h, "decls\x00error\x00")
	} else {
		_, _ = io.WriteString(h, "decls\x00"+string(declarations))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// piSDKNodeSpecifier resolves an admitted namespace-import specifier to the
// node:-prefixed form whose member table (piNodeMembers) drives flattening.
// pisdk.NodeModules admits bare specifiers ("os", "child_process", ...); they
// normalize to their node: form so every admitted spec has flattening
// coverage. A spec without member coverage is rejected here: its import line
// stays untouched rather than being stripped while the binding goes undefined.
func piSDKNodeSpecifier(spec string) (string, bool) {
	if _, ok := pisdk.NodeModules[spec]; !ok {
		return "", false
	}
	if !strings.HasPrefix(spec, "node:") {
		spec = "node:" + spec
	}
	if _, ok := piNodeMembers[spec]; !ok {
		return "", false
	}
	return spec, true
}

// rewritePiSDKNodeImports flattens Node namespace imports the way the regex
// pipeline's rewritePiNodeImports does, but emits the named imports against
// the resolved specifier (the node: form, resolved through moduleAliases to
// the shim module) instead of a relative stub file. The compiler rejects
// `import * as ns` outright (TSG1001), so every path must flatten before it
// reaches the compiler.
func rewritePiSDKNodeImports(source string) string {
	for _, match := range piNamespaceImport.FindAllStringSubmatch(source, -1) {
		spec, ok := piSDKNodeSpecifier(strings.Trim(match[2], `"'`))
		if !ok {
			continue
		}
		binding := match[1]
		for _, member := range piNodeMembers[spec] {
			source = strings.ReplaceAll(source, binding+"."+member, binding+"_"+member)
		}
		if spec == "node:fs" {
			source = strings.ReplaceAll(source, binding+".Dirent", binding+"_Dirent")
			for _, member := range piNodeMembers["node:fs/promises"] {
				source = strings.ReplaceAll(source, binding+".promises."+member, binding+"_promises_"+member)
			}
		}
	}
	return piNamespaceImport.ReplaceAllStringFunc(source, func(text string) string {
		match := piNamespaceImport.FindStringSubmatch(text)
		spec, ok := piSDKNodeSpecifier(strings.Trim(match[2], `"'`))
		if !ok {
			return text
		}
		var out strings.Builder
		for _, member := range piNodeMembers[spec] {
			// Only emit an import for a member the source actually references; a
			// blanket import bloats the module and can collide with TS keywords.
			if !strings.Contains(source, match[1]+"_"+member) {
				continue
			}
			fmt.Fprintf(&out, "import { %s as %s_%s } from \"%s\";\n", member, match[1], member, spec)
		}
		if spec == "node:fs" && strings.Contains(source, match[1]+"_Dirent") {
			fmt.Fprintf(&out, "import { Dirent as %s_Dirent } from \"%s\";\n", match[1], spec)
		}
		if spec == "node:fs" {
			for _, member := range piNodeMembers["node:fs/promises"] {
				if strings.Contains(source, match[1]+"_promises_"+member) {
					fmt.Fprintf(&out, "import { %s as %s_promises_%s } from \"node:fs/promises\";\n", member, match[1], member)
				}
			}
		}
		return out.String()
	})
}

// piSDKShimDir is the staged subdirectory holding the embedded shim modules.
const piSDKShimDir = "_pisdk"

// piSDKGlobalPreamble declares the Node globals extensions use without
// importing them and defines the error class the Error rewrite constructs.
// The regex pipeline gets the same surface from the prepended piAPIShim
// (`declare const process: any;`, the performance clock, __PiError); the shim
// path prepends an equivalent preamble to every staged source so bare global
// usage and error construction keep compiling.
// __PiError carries its message: rewritePiErrors substitutes it for Error, and
// a bridge that catches a thrown value reads .message off the object (see
// jsErrorMessage in lib/ts2goext/pi_bridge_ui.go). A constructor that dropped
// the argument would leave every rewritten throw unreadable downstream.
const piSDKGlobalPreamble = "declare const process: any;\ndeclare const performance: { now(): number };\nclass __PiError { message: string; constructor(message: string) { this.message = message; } }\n"

// piSDKAPIWrapper is the shim-path Register/Command/Event trio. The regex
// pipeline's piAPIWrapper calls the host dispatch functions directly because
// piAPIShim is prepended to the entry and declares them; the shim path
// imports equivalents from the shim's pi_coding_agent module instead.
const piSDKAPIWrapper = `
import { __pi_register, __pi_dispatchCommand, __pi_dispatchEvent } from "@earendil-works/pi-coding-agent";
export function Register(): void { __pi_register(__pi_extension); }
export function Command(): void { __pi_dispatchCommand(); }
export function Event(): void { __pi_dispatchEvent(); }
`

// writePiSDKShims materializes every embedded shim module into
// workDir/_pisdk and returns the moduleAliases map with targets rewritten to
// the staged paths (ts2go alias targets must resolve inside the project
// root).
func writePiSDKShims(workDir string) (map[string]string, error) {
	dir := filepath.Join(workDir, piSDKShimDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create pi sdk shim dir: %w", err)
	}
	sources := pisdk.Sources()
	aliases := make(map[string]string, len(pisdk.ModuleAliases()))
	for spec, target := range pisdk.ModuleAliases() {
		source, ok := sources[target]
		if !ok {
			return nil, fmt.Errorf("pi sdk shim module %s is missing for %s", target, spec)
		}
		if err := os.WriteFile(filepath.Join(dir, target), []byte(source), 0o644); err != nil {
			return nil, fmt.Errorf("write pi sdk shim module %s: %w", target, err)
		}
		aliases[spec] = piSDKShimDir + "/" + target
	}
	return aliases, nil
}

// piSDKShimIncludes lists the staged shim modules for the ts2go.json include
// list, sorted for stable fingerprints.
func piSDKShimIncludes() []string {
	includes := make([]string, 0, len(pisdk.ModuleAliases()))
	seen := map[string]bool{}
	for _, target := range pisdk.ModuleAliases() {
		include := piSDKShimDir + "/" + target
		if seen[include] {
			continue
		}
		seen[include] = true
		includes = append(includes, include)
	}
	sort.Strings(includes)
	return includes
}

// synthesizePiSDKBridge stages the pi SDK shim and writes the ts2go.json that
// compiles the extension against it. See the package comment above.
func synthesizePiSDKBridge(workDir, entry string) error {
	files, err := piSourceFiles(workDir, entry)
	if err != nil {
		return err
	}
	aliases, err := writePiSDKShims(workDir)
	if err != nil {
		return err
	}
	for _, rel := range files {
		path := filepath.Join(workDir, filepath.FromSlash(rel))
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read extension source %s: %w", rel, err)
		}
		source := piLocalJSToTS(string(data))
		source = piSDKGlobalPreamble + source
		source = rewritePiSDKNodeImports(source)
		source = rewritePiErrors(source)
		// ui.custom<T>(...) carries an explicit result type; the lowering pass
		// strips the type arguments the way the regex pipeline does.
		source = rewritePiUICustomGenerics(source)
		if rel == filepath.ToSlash(entry) {
			factory, rewritten, ok := rewritePiDefaultExport(workDir, entry, source)
			if !ok {
				return fmt.Errorf("plain Pi extension needs a default-exported registration function")
			}
			if factory != "__pi_extension" {
				rewritten += "\nconst __pi_extension = " + factory + ";\n"
			}
			rewritten += piSDKAPIWrapper
			source = rewritten
		}
		if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
			return fmt.Errorf("write bridged source %s: %w", rel, err)
		}
	}
	if err := writePiTsConfig(workDir); err != nil {
		return err
	}
	inputs := append([]string{}, files...)
	inputs = append(inputs, piSDKShimIncludes()...)
	cfg := map[string]any{
		"entry":            piLocalModuleSpec(entry),
		"library":          true,
		"strict":           false,
		"hostABI":          "micropi/v1",
		"hostImport":       defaultTS2GoHostImport,
		"hostPackage":      defaultTS2GoHostPackage,
		"package":          "generated",
		"register":         "Register",
		"commands":         map[string]string{"*": "Command"},
		"events":           map[string]string{"*": "Event"},
		"moduleAliases":    aliases,
		"compilerOptions":  map[string]any{"allowImportingTsExtensions": true},
		"hostDeclarations": pisdk.HostDeclarations(),
	}
	if inputs != nil {
		cfg["include"] = inputs
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(workDir, "ts2go.json"), append(data, '\n'), 0o644)
}
