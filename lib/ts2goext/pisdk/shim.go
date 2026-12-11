package pisdk

import (
	"embed"
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strings"
)

// tsModules holds the shim module sources injected through ts2go's
// moduleAliases. Each file is a complete module: ambient __ts2goHost_*
// declarations plus the exported surface extensions import from the SDK
// package it stands in for.
//
//go:embed ts/*.ts
var tsModules embed.FS

// PiModules maps each canonical SDK package specifier to the shim module
// file that stands in for it. The map is the single source of truth for the
// moduleAliases entries of a ts2go.json built from a Pi extension; the
// builder must not synthesize stub files per import any more. typebox and
// pi-agent-core ship because extensions import them directly alongside the
// SDK packages.
var PiModules = map[string]string{
	"@earendil-works/pi-coding-agent": "pi_coding_agent.ts",
	"@earendil-works/pi-tui":          "pi_tui.ts",
	"@earendil-works/pi-ai":           "pi_ai.ts",
	"@earendil-works/pi-ai/compat":    "pi_ai_compat.ts",
	"@earendil-works/pi-agent-core":   "pi_agent_core.ts",
	"typebox":                         "typebox.ts",
}

// LegacyScopes maps the npm scopes older published extensions still import
// to their canonical specifier. Both scopes name the same host-provided SDK,
// so both resolve to one shim module.
var LegacyScopes = map[string]string{
	"@mariozechner/pi-coding-agent": "@earendil-works/pi-coding-agent",
	"@mariozechner/pi-tui":          "@earendil-works/pi-tui",
	"@mariozechner/pi-ai":           "@earendil-works/pi-ai",
}

// NodeModules maps the Node builtins extensions import to the shim modules
// that implement them over the host ABI. Members outside this set stay
// unresolved so ts2go reports them instead of inventing behavior. The bare
// specifiers are the unprefixed forms measured in the gallery corpus; they
// resolve to the same shim modules as their node:-prefixed forms.
var NodeModules = map[string]string{
	"node:fs":            "node_fs.ts",
	"node:fs/promises":   "node_fs_promises.ts",
	"node:os":            "node_os.ts",
	"node:path":          "node_path.ts",
	"node:buffer":        "node_buffer.ts",
	"node:events":        "node_events.ts",
	"node:process":       "node_process.ts",
	"node:url":           "node_url.ts",
	"node:util":          "node_util.ts",
	"node:child_process": "node_child_process.ts",
	"node:crypto":        "node_crypto.ts",
	"fs":                 "node_fs.ts",
	"os":                 "node_os.ts",
	"path":               "node_path.ts",
	"crypto":             "node_crypto.ts",
	"child_process":      "node_child_process.ts",
}

// Canonical resolves a specifier through LegacyScopes to its canonical form.
// Unknown specifiers resolve to themselves.
func Canonical(spec string) string {
	if canonical, ok := LegacyScopes[spec]; ok {
		return canonical
	}
	return spec
}

// ModuleAliases returns the full moduleAliases fragment for ts2go.json:
// every canonical SDK specifier, every legacy scope, and every Node builtin
// mapped to its shim module file. ts2go resolves the bare specifier through
// this map, so staged extension sources keep their original import lines.
func ModuleAliases() map[string]string {
	aliases := make(map[string]string, len(PiModules)+len(LegacyScopes)+len(NodeModules))
	for spec, target := range PiModules {
		aliases[spec] = target
	}
	for spec, canonical := range LegacyScopes {
		if target, ok := PiModules[canonical]; ok {
			aliases[spec] = target
		}
	}
	for spec, target := range NodeModules {
		aliases[spec] = target
	}
	return aliases
}

// ShimFiles lists every shim module file, sorted, for the ts2go.json include
// list. The builder materializes these files into the staged working
// directory (a dedicated subdirectory) so the moduleAliases targets resolve.
func ShimFiles() []string {
	files := make([]string, 0, len(PiModules)+len(NodeModules))
	seen := map[string]bool{}
	for _, target := range PiModules {
		if !seen[target] {
			seen[target] = true
			files = append(files, target)
		}
	}
	for _, target := range NodeModules {
		if !seen[target] {
			seen[target] = true
			files = append(files, target)
		}
	}
	sort.Strings(files)
	return files
}

// Sources returns every embedded shim module source keyed by its file name.
func Sources() map[string]string {
	sources := map[string]string{}
	for _, file := range ShimFiles() {
		data, err := tsModules.ReadFile("ts/" + file)
		if err != nil {
			// The embed pattern guarantees every listed file exists.
			panic(fmt.Sprintf("pisdk: missing embedded shim %s: %v", file, err))
		}
		sources[file] = string(data)
	}
	return sources
}

// hostDeclarationLine matches one ambient host declaration in a shim module.
// The same shape the builder's piHostDeclarationsFrom scans for; keeping the
// pattern here lets the shim sources stay the single source of the ABI
// contract without importing the builder package.
var hostDeclarationLine = regexp.MustCompile(`(?m)^declare function (__ts2goHost_\w+)\((.*)\):\s*([^;]+);\s*$`)

// HostDeclarations extracts the __ts2goHost_* declarations of every shim
// module into the ts2go.json hostDeclarations contract: declaration name
// without the prefix, the original declaration line as "ts", and
// callbackOwner "caller" for declarations that take a callback. This
// replaces scanning the regex-synthesized shim and stub sources. ShimFiles()
// is sorted, so the merge order (and the surviving entry of a byte-identical
// duplicate) is deterministic.
func HostDeclarations() map[string]any {
	decls := map[string]any{}
	sources := Sources()
	for _, file := range ShimFiles() {
		mergeHostDeclarations(decls, sources[file])
	}
	return decls
}

// mergeHostDeclarations folds one shim module's ambient __ts2goHost_*
// declarations into decls. Several specifiers may alias one module, so a
// byte-identical duplicate declaration is fine. The same name declared with
// differing content is an authoring bug the old silent map overwrite hid
// (map iteration order made the surviving entry random); it panics here,
// matching Sources()'s style of failing loudly on a broken shim surface.
func mergeHostDeclarations(decls map[string]any, source string) {
	for _, match := range hostDeclarationLine.FindAllStringSubmatch(source, -1) {
		entry := map[string]any{"ts": strings.TrimSpace(match[0])}
		if strings.Contains(match[2], "=> void") {
			entry["callbackOwner"] = "caller"
		}
		name := strings.TrimPrefix(match[1], "__ts2goHost_")
		if prev, ok := decls[name]; ok {
			if !reflect.DeepEqual(prev, entry) {
				panic(fmt.Sprintf("pisdk: conflicting host declarations for %q: %v vs %v", name, prev, entry))
			}
			continue
		}
		decls[name] = entry
	}
}

// ConfigFragment returns the ts2go.json fragment the builder merges into its
// config when the pisdk shim path is selected (TS2GO_PI_SDK_SHIM): the
// moduleAliases map, the hostDeclarations contract, and the shim include list.
// The regex pipeline stays the default until T6 deletes it.
func ConfigFragment() map[string]any {
	return map[string]any{
		"moduleAliases":    ModuleAliases(),
		"hostDeclarations": HostDeclarations(),
		"shimFiles":        ShimFiles(),
	}
}
