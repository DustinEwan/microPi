package subprocess

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// This file keeps the source-normalizing passes the pisdk shim path
// (synthesizePiSDKBridge in builder_ts2go_pisdk.go) applies to staged
// extensions: the shared lowering passes (default-export factory binding,
// local .js -> .ts specifiers, UI.custom generic erasure, Error construction)
// plus the local-module and ts2go.json helpers they need. The regex SDK stub
// synthesis passes (ambient/node stub generation, import rewriting, namespace,
// theme, TUI, tool-method and buffer lowering) were removed with the regex
// pipeline: the embedded pisdk shim modules satisfy the ts2go compiler
// constraints directly and pisdk.HostDeclarations supplies the host contracts.

var (
	piNamespaceImport    = regexp.MustCompile(`(?m)^[ \t]*import[ \t]+\*[ \t]+as[ \t]+([A-Za-z_$][\w$]*)[ \t]+from[ \t]+["']([^"']+)["'];?[ \t]*\r?\n?`)
	piDefaultExportFunc  = regexp.MustCompile(`(?m)^([ \t]*)export[ \t]+default[ \t]+((?:async[ \t]+)?function(?:[ \t]+[A-Za-z_$][\w$]*)?)`)
	piDefaultExportParen = regexp.MustCompile(`(?m)^([ \t]*)export[ \t]+default[ \t]+(\()`)
	piDefaultExportIdent = regexp.MustCompile(`([ \t]*)export[ \t]+default[ \t]+([A-Za-z_$][\w$]*)[ \t]*;?`)
	piDefaultReExport    = regexp.MustCompile(`(?m)^[ \t]*export[ \t]*\{[ \t]*default[ \t]*\}[ \t]*from[ \t]*["']([^"']+)["'];?`)
	piNamedExport        = regexp.MustCompile(`[ \t]*export[ \t]+\{([^}]*)\}[ \t]*;?[ \t]*\r?\n?`)
	piLocalDefaultImport = regexp.MustCompile(`(?m)^([ \t]*)import[ \t]+([A-Za-z_$][\w$]*)[ \t]+from[ \t]+["'](\.[^"']+)["'];?[ \t]*\r?\n?`)
	piUICustomGeneric    = regexp.MustCompile(`(\.ui\.custom)[ \t]*<[^<>]*>[ \t]*\(`)
	piNewError           = regexp.MustCompile(`\bnew[ \t]+Error[ \t]*\(`)
	piNodeMembers        = map[string][]string{
		"node:child_process": {"execSync", "execFileSync", "spawnSync", "spawn"},
		"node:crypto":        {"createHash", "createHmac", "randomUUID", "randomBytes", "randomInt", "timingSafeEqual"},
		"node:fs":            {"existsSync", "readFileSync", "writeFileSync", "appendFileSync", "mkdirSync", "readdirSync", "rmSync", "rmdirSync", "unlinkSync", "copyFileSync", "accessSync", "realpathSync", "chmodSync", "renameSync", "mkdtempSync", "closeSync", "statSync"},
		"node:fs/promises":   {"readFile", "writeFile", "readdir", "rename", "mkdir", "rm", "unlink", "chmod", "appendFile", "mkdtemp", "stat", "lstat"},
		"node:os":            {"homedir", "hostname", "tmpdir", "platform", "arch", "release", "type", "uptime", "loadavg", "totalmem", "freemem", "cpus", "endianness", "userInfo", "EOL"},
		"node:path":          {"basename", "join", "resolve", "isAbsolute", "dirname", "extname", "normalize", "relative", "sep", "delimiter", "parse"},
		"node:buffer":        {"toBase64"},
		"node:events":        {"EventEmitter"},
		"node:process":       {"argv", "pid", "platform", "version", "env", "exit", "cwd", "hrtime", "nextTick"},
		"node:url":           {"fileURLToPath", "pathToFileURL", "URL"},
		"node:util":          {"inspect", "format", "isDeepStrictEqual", "stripVTControlCharacters"},
	}
)

var piLocalImport = regexp.MustCompile(`(["'])(?:\.\.?/[^"']+)\.js["']`)

// piLocalJSToTS rewrites a published TypeScript extension's runtime `.js`
// specifiers to the `.ts` sources the compiler consumes. The resolver does the
// same mapping for package entrypoints; staged sources need the same treatment.
func piLocalJSToTS(source string) string {
	return piLocalImport.ReplaceAllStringFunc(source, func(text string) string {
		return strings.TrimSuffix(text, `.js`+text[len(text)-1:]) + `.ts` + text[len(text)-1:]
	})
}

// piLocalModuleSpec returns the compiler-facing specifier for a staged sibling
// module. Published packages use Node's .js runtime spelling even in TS source;
// ts2go compiles the staged .ts files and needs the explicit extension.
func piLocalModuleSpec(spec string) string {
	if strings.HasSuffix(spec, ".js") {
		return strings.TrimSuffix(spec, ".js") + ".ts"
	}
	return spec
}

func piSourceFiles(workDir, entry string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(workDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if path != workDir && (name == "node_modules" || (name == "dist" && !strings.HasPrefix(filepath.ToSlash(entry), "dist/")) || name == "generated" || strings.HasPrefix(name, ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(d.Name(), ".ts") && !strings.HasSuffix(d.Name(), ".d.ts") {
			rel, err := filepath.Rel(workDir, path)
			if err != nil {
				return err
			}
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	return files, err
}

// writePiTsConfig pins contextual typing to the non-strict mode the bridge
// config uses. Published extensions often rely on Pi's loose callback types.
func writePiTsConfig(workDir string) error {
	config := "{\"compilerOptions\":{\"noImplicitAny\":false,\"strict\":false,\"lib\":[\"lib.es2022.d.ts\",\"lib.dom.d.ts\"]}}\n"
	return os.WriteFile(filepath.Join(workDir, "tsconfig.json"), []byte(config), 0o644)
}

// rewritePiUICustomGenerics erases type arguments from local UI.custom calls:
// ts2go compiles the shim method as an untyped call that rejects them.
func rewritePiUICustomGenerics(source string) string {
	return piUICustomGeneric.ReplaceAllString(source, "$1(")
}

// rewritePiErrors avoids ts2go's unsupported Error inheritance by substituting
// a plain local class; only compilation, not error runtime semantics, matters.
func rewritePiErrors(source string) string {
	return piNewError.ReplaceAllString(source, "new __PiError(")
}

// rewritePiDefaultExport returns the factory expression the Register wrapper
// invokes. It handles named/anonymous default functions and async functions,
// parenthesized function/arrow expressions, identifier defaults, named factory
// exports, and local default re-exports whose source is rewritten in place.
func rewritePiDefaultExport(workDir, entry, source string) (factory, rewritten string, ok bool) {
	if piDefaultExportFunc.MatchString(source) {
		rewritten = piDefaultExportFunc.ReplaceAllString(source, "${1}const __pi_extension = $2")
		return "__pi_extension", rewritten, true
	}
	if piDefaultExportParen.MatchString(source) {
		rewritten = piDefaultExportParen.ReplaceAllString(source, "${1}const __pi_extension = $2")
		return "__pi_extension", rewritten, true
	}

	rewritten = source
	for _, match := range piDefaultReExport.FindAllStringSubmatch(source, -1) {
		spec := match[1]
		target := resolvePiLocalModule(workDir, entry, spec)
		if target == "" {
			continue
		}
		data, err := os.ReadFile(target)
		if err != nil {
			continue
		}
		if !piDefaultExportFunc.Match(data) && !piDefaultExportParen.Match(data) && !piDefaultExportIdent.Match(data) {
			continue
		}
		if err := os.WriteFile(target, []byte(rewriteLocalPiFactory(string(data))), 0o644); err != nil {
			continue
		}
		rewritten = strings.Replace(rewritten, match[0], "import { __pi_extension } from "+strconv.Quote(piLocalModuleSpec(spec))+";", 1)
		return "__pi_extension", rewritten, true
	}
	for _, match := range piNamedExport.FindAllStringSubmatch(source, -1) {
		for _, part := range strings.Split(match[1], ",") {
			part = strings.TrimSpace(part)
			fields := strings.Fields(part)
			if len(fields) >= 3 && fields[1] == "as" && fields[2] == "default" {
				return fields[0], rewritten, true
			}
			if len(fields) == 3 && fields[0] == "default" && fields[1] == "as" {
				return fields[2], rewritten, true
			}
			if len(fields) == 1 && fields[0] != "default" && piLocalFactoryDeclared(source, fields[0]) {
				rewritten = strings.Replace(rewritten, match[0], "", 1)
				return fields[0], rewritten, true
			}
		}
	}
	found := false
	rewritten = piLocalDefaultImport.ReplaceAllStringFunc(rewritten, func(text string) string {
		if found {
			return text
		}
		match := piLocalDefaultImport.FindStringSubmatch(text)
		binding, spec := match[2], match[3]
		exportMatch := piDefaultExportIdent.FindStringSubmatch(rewritten)
		if exportMatch == nil || exportMatch[2] != binding {
			return text
		}
		target := resolvePiLocalModule(workDir, entry, spec)
		if target == "" {
			return text
		}
		data, err := os.ReadFile(target)
		if err != nil {
			return text
		}
		dep := string(data)
		if !piDefaultExportFunc.MatchString(dep) && !piDefaultExportParen.MatchString(dep) && !piDefaultExportIdent.MatchString(dep) {
			return text
		}
		if err := os.WriteFile(target, []byte(rewriteLocalPiFactory(dep)), 0o644); err != nil {
			return text
		}
		found = true
		return match[1] + "import { __pi_extension as " + binding + " } from " + strconv.Quote(piLocalModuleSpec(spec)) + ";\n"
	})
	if found {
		rewritten = strings.Replace(rewritten, piDefaultExportIdent.FindString(rewritten), "", 1)
		return "__pi_extension", rewritten, true
	}
	if piDefaultExportIdent.MatchString(rewritten) {
		rewritten = piDefaultExportIdent.ReplaceAllString(rewritten, "${1}const __pi_extension = $2;")
		return "__pi_extension", rewritten, true
	}
	return "", source, false
}

func piLocalFactoryDeclared(source, name string) bool {
	patterns := []*regexp.Regexp{
		regexp.MustCompile(`(?m)^\s*(?:export\s+)?(?:async\s+)?function\s+` + regexp.QuoteMeta(name) + `\b`),
		regexp.MustCompile(`(?m)^\s*(?:export\s+)?(?:const|let|var)\s+` + regexp.QuoteMeta(name) + `\b`),
	}
	for _, re := range patterns {
		if re.MatchString(source) {
			return true
		}
	}
	return false
}

func rewriteLocalPiFactory(source string) string {
	if piDefaultExportFunc.MatchString(source) {
		return piDefaultExportFunc.ReplaceAllString(source, "${1}export const __pi_extension = $2")
	}
	if piDefaultExportParen.MatchString(source) {
		return piDefaultExportParen.ReplaceAllString(source, "${1}export const __pi_extension = $2")
	}
	return piDefaultExportIdent.ReplaceAllString(source, "${1}export const __pi_extension = $2;")
}

func resolvePiLocalModule(workDir, entry, spec string) string {
	if !strings.HasPrefix(spec, ".") {
		return ""
	}
	dir := filepath.Dir(filepath.Join(workDir, filepath.FromSlash(entry)))
	path := filepath.Join(dir, filepath.FromSlash(spec))
	if strings.HasSuffix(path, ".js") {
		path = strings.TrimSuffix(path, ".js") + ".ts"
	}
	return path
}

// ts2goShimFingerprint returns a stable digest of the Pi shim surface the
// compiler consumes: the global preamble prepended to every staged source and
// the embedded pisdk shim modules. The extension-binary cache key is computed
// from the staged source BEFORE buildTs2go synthesizes the bridge, so without
// this a builder change that alters the shims (e.g. a shim source edit) would
// not invalidate an already-published binary and a stale one would keep being
// served. Folding this in makes the cache key track the shim output the
// compiler actually consumes.
func ts2goShimFingerprint() string {
	h := sha256.New()
	_, _ = io.WriteString(h, "preamble\x00"+piSDKGlobalPreamble+"\x00")
	_, _ = io.WriteString(h, "pisdk\x00"+pisdkShimFingerprint()+"\x00")
	return hex.EncodeToString(h.Sum(nil))
}
