package subprocess

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/MichaelKinsy/PiG/internal/linkerexec"
	"github.com/MichaelKinsy/PiG/internal/toolchain"
	"golang.org/x/mod/modfile"
)

// ts2goCompilerVersion invalidates every ts2go cache entry when the generated
// main scaffold or compile sequence changes.
const ts2goCompilerVersion = "v6"

type ts2goConfig struct {
	Entry       string            `json:"entry"`
	OutDir      string            `json:"outDir"`
	Module      string            `json:"module"`
	Package     string            `json:"package"`
	HostImport  string            `json:"hostImport"`
	HostPackage string            `json:"hostPackage"`
	HostABI     string            `json:"hostABI"`
	Commands    map[string]string `json:"commands"`
	Events      map[string]string `json:"events"`
	Register    string            `json:"register"`
}

const (
	defaultTS2GoHostImport  = "github.com/MichaelKinsy/PiG/lib/ts2goext"
	defaultTS2GoHostPackage = "ts2goext"
	defaultTS2GoHostABI     = "micropi/v1"
)

// buildTs2go transpiles a TS source directory into Go and compiles the
// generated library with a small SDK main package. The result is an ordinary
// native extension binary: no plugin loading and no special runtime path.
func buildTs2go(ctx context.Context, cacheRoot, srcDir, outPath, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	compilerEnv := os.Environ()
	ts2go, err := exec.LookPath("ts2go")
	if err != nil {
		ts2go, err = embeddedTs2goToolchain(cacheRoot)
		if err != nil {
			return fmt.Errorf("cannot build ts2go extension: %w", err)
		}
		compilerEnv = ts2goCompilerEnvironment(ts2go)
	}
	workDir, err := os.MkdirTemp(cacheRoot, "ts2go-src-")
	if err != nil {
		return err
	}
	if os.Getenv("TS2GO_KEEP_WORKDIR") == "" {
		defer func() { _ = os.RemoveAll(workDir) }()
	} else {
		fmt.Fprintf(os.Stderr, "ts2go workdir preserved: %s\n", workDir)
	}

	stageSource := srcDir
	if info, err := os.Stat(srcDir); err == nil && !info.IsDir() {
		stageSource = ts2goStageRoot(srcDir)
	}
	if err := stageTs2goSource(stageSource, workDir); err != nil {
		return fmt.Errorf("stage ts2go source: %w", err)
	}
	// The ts2go compiler resolves bare specifiers by walking node_modules in
	// the staged source tree, so an extension that declares dependencies must
	// carry its node_modules into workDir or every bare import fails with
	// TSG1004/TSG0001. Directory staging already copies a node_modules that
	// sits inside the staged tree; single-file entries and source-mapped
	// directories stage without it, so materialize the package's own
	// node_modules when the staged tree does not carry one.
	if err := ts2goMaterializeNodeModules(findPackageRoot(srcDir), workDir); err != nil {
		return fmt.Errorf("stage node_modules: %w", err)
	}
	configPath := filepath.Join(workDir, "ts2go.json")
	data, err := os.ReadFile(configPath)
	if os.IsNotExist(err) {
		entryRel := filepath.Base(srcDir)
		if info, statErr := os.Stat(srcDir); statErr == nil && !info.IsDir() {
			if mapped := tsSourceForNodeEntry(findPackageRoot(srcDir), srcDir); mapped != srcDir {
				entryRel, _ = filepath.Rel(stageSource, mapped)
			} else if !isSingleFileEntry(srcDir) {
				if resolved, err := resolveNodeEntrypoint(findPackageRoot(srcDir)); err == nil {
					entryRel, _ = filepath.Rel(stageSource, resolved)
				} else if rel, relErr := filepath.Rel(stageSource, srcDir); relErr == nil {
					// The package manifest resolves no entry (a nested .js entry under
					// a dist/ package.json that declares none, say). The staged copy
					// still lives at the entry's path relative to the stage root; using
					// the base name here makes the .js -> .ts rename miss it (ENOENT).
					entryRel = rel
				}
			} else if stageSource != srcDir {
				// A single-file entry staged alongside its package (the stage root
				// is a directory containing the entry, e.g. a dist/ subpath): the
				// staged copy lives at the entry's path relative to the stage root,
				// not at the root under its base name. Using the base name here
				// makes the .js -> .ts rename below miss the file (ENOENT).
				if rel, relErr := filepath.Rel(stageSource, srcDir); relErr == nil {
					entryRel = rel
				}
			}
		} else {
			// A directory entry resolves through its package manifest. When
			// resolution fails, report that stable error instead of falling
			// through to a rename of the directory's own name, which can only
			// fail and leaks the temporary workDir path into the message.
			resolved, err := resolveNodeEntrypoint(srcDir)
			if err != nil {
				return err
			}
			entryRel, _ = filepath.Rel(srcDir, resolved)
		}
		if !strings.HasSuffix(strings.ToLower(entryRel), ".ts") {
			// ts2go requires the project entry to be a .ts file (a JS entry
			// fails TSG0002). Rename the staged JavaScript entry to .ts so the
			// bridge and compiler consume it as a TypeScript source; the
			// compiler's allowJs resolution still covers any JavaScript the
			// entry imports.
			renamed, renameErr := ts2goJsEntryToTS(workDir, entryRel)
			if renameErr != nil {
				return renameErr
			}
			entryRel = renamed
		}
		if err := synthesizePiAPIBridge(workDir, filepath.ToSlash(entryRel)); err != nil {
			return err
		}
		data, err = os.ReadFile(configPath)
		if err != nil {
			return fmt.Errorf("read synthesized ts2go config: %w", err)
		}
	} else if err != nil {
		return fmt.Errorf("read ts2go config: %w", err)
	}

	var cfg ts2goConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return fmt.Errorf("parse ts2go config: %w", err)
	}

	outDir := cfg.OutDir
	if outDir == "" {
		outDir = "generated"
	}
	compilerOut := filepath.Join(workDir, outDir)
	args := []string{"library", workDir, "-o", compilerOut}
	if cfg.Entry != "" {
		args = append(args, "--entry", cfg.Entry)
	}
	if cfg.HostImport == "" {
		args = append(args,
			"--host-import", defaultTS2GoHostImport,
			"--host-package", defaultTS2GoHostPackage,
			"--host-abi", defaultTS2GoHostABI)
	}
	cmd := linkerexec.CommandContext(ctx, ts2go, args...)
	cmd.Env = compilerEnv
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("ts2go library: %w: %s", err, strings.TrimSpace(string(out)))
	}

	modulePath := cfg.Module
	if modulePath == "" {
		modulePath = "pig.local/ts2go/" + fileNameComponent(name)
	}
	hostImport := cfg.HostImport
	if hostImport == "" {
		hostImport = defaultTS2GoHostImport
	}
	hostPkg := cfg.HostPackage
	if hostPkg == "" {
		hostPkg = defaultTS2GoHostPackage
	}
	if cfg.HostABI != "" && cfg.HostABI != defaultTS2GoHostABI {
		return fmt.Errorf("unsupported ts2go host ABI %q in %s; this build expects %q", cfg.HostABI, configPath, defaultTS2GoHostABI)
	}
	exports, err := generatedExports(compilerOut)
	if err != nil {
		return err
	}
	if err := writeTs2goModule(workDir, outDir, modulePath, hostImport, hostPkg, name, cfg, exports, ts2go); err != nil {
		return err
	}
	goToolchain, err := toolchain.ResolveGo()
	if err != nil {
		return err
	}
	tidy := linkerexec.CommandContext(ctx, goToolchain.Command, "mod", "tidy")
	tidy.Dir = workDir
	tidy.Env = goBuildEnvironment(workDir, os.Environ())
	out, err = tidy.CombinedOutput()
	if err != nil {
		return fmt.Errorf("resolve generated ts2go module: %w: %s", err, strings.TrimSpace(string(out)))
	}
	tmpPath := outPath + ".tmp"
	build := linkerexec.CommandContext(ctx, goToolchain.Command, "build", "-buildvcs=false", "-trimpath", "-ldflags", "-s -w", "-o", tmpPath, ".")
	build.Dir = workDir
	build.Env = goBuildEnvironment(workDir, os.Environ())
	out, err = build.CombinedOutput()
	if err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("build generated ts2go extension: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return os.Rename(tmpPath, outPath)
}

// generatedExports reads exported wrapper functions from the compiler output.
// A `Typed` wrapper is an alternate form of the same export; only the untyped
// wrapper is registered.
func generatedExports(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read generated Go: %w", err)
	}
	seen := map[string]bool{}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		for _, line := range strings.Split(string(data), "\n") {
			if !strings.HasPrefix(line, "func ") {
				continue
			}
			field := strings.Fields(strings.TrimPrefix(line, "func "))
			if len(field) == 0 {
				continue
			}
			name := field[0]
			if i := strings.IndexByte(name, '('); i >= 0 {
				name = name[:i]
			}
			if strings.HasSuffix(name, "Typed") || strings.HasSuffix(name, "__fn") || strings.HasPrefix(name, "__") || name == "main" || name == "init" || seen[name] {
				continue
			}
			seen[name] = true
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names, nil
}

// ts2goGeneratedXSysVersion is the golang.org/x/sys version the generated
// ts2go module pins in its go.mod require block.
//
// golang.org/x/sys is imported by ts2goext/node_os_stats_darwin.go
// (//go:build darwin). `go mod tidy` scans all GOOS/GOARCH, so it must resolve
// x/sys even when building on Linux. The generated module cannot inherit the
// require from the packaged pig/go.mod (which does not list x/sys), so without
// an explicit pin tidy reaches for the module proxy and fails offline. Pinning
// makes resolution deterministic off the local module cache.
//
// Keep in sync with the repo's go.mod —
// TestTs2goModulePinsXSysMatchesRepoGoMod enforces that.
const ts2goGeneratedXSysVersion = "v0.49.0"

// golang.org/x/text is imported by the internal packages the host ABI closure
// packages alongside lib/ts2goext (internal/yaml12, internal/jsstring and
// internal/codingagent/frontmatter reach it through golang.org/x/text/encoding).
// The same offline-resolution argument as x/sys applies: without an explicit
// pin tidy reaches for the module proxy.
//
// Keep in sync with the repo's go.mod —
// TestTs2goModulePinsXTextMatchesRepoGoMod enforces that.
const ts2goGeneratedXTextVersion = "v0.43.0"

func writeTs2goModule(root, outDir, modulePath, hostImport, hostPkg, name string, cfg ts2goConfig, exports []string, ts2goBinary string) error {
	pigRoot, sdkRoot, ts2goRoot, err := ts2goModuleRoots(filepath.Dir(root))
	if err != nil {
		return err
	}
	ts2goVersion, err := ts2goModuleVersion()
	if err != nil {
		return err
	}
	// Replace paths are quoted when needed (AutoQuote): a cache root
	// containing a space otherwise breaks go.mod parsing ("malformed module
	// path ... empty path element") and every go command that consumes the
	// generated module, including the go mod tidy below.
	goMod := fmt.Sprintf("module %s\n\ngo 1.27.0\n\nrequire (\n\tgithub.com/MichaelKinsy/PiG v0.0.0\n\tgithub.com/MichaelKinsy/PiG/extensions/sdk v0.0.0\n\tgithub.com/DustinEwan/ts2go %s\n\tgolang.org/x/sys %s\n\tgolang.org/x/text %s\n)\n\nreplace github.com/MichaelKinsy/PiG => %s\n\nreplace github.com/MichaelKinsy/PiG/extensions/sdk => %s\n\nreplace github.com/DustinEwan/ts2go => %s\n",
		modulePath, ts2goVersion, ts2goGeneratedXSysVersion, ts2goGeneratedXTextVersion, modfile.AutoQuote(filepath.ToSlash(pigRoot)), modfile.AutoQuote(filepath.ToSlash(sdkRoot)), modfile.AutoQuote(filepath.ToSlash(ts2goRoot)))
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte(goMod), 0o644); err != nil {
		return err
	}

	commands := cfg.Commands
	if commands == nil {
		commands = map[string]string{}
	}
	events := cfg.Events
	if events == nil {
		events = map[string]string{}
	}
	commandNames := sortedStringKeys(commands)
	eventNames := sortedStringKeys(events)

	var main strings.Builder
	main.WriteString("package main\n\nimport (\n")
	main.WriteString("\t\"fmt\"\n\t\"os\"\n\n")
	main.WriteString(fmt.Sprintf("\tgen \"%s/%s\"\n", modulePath, filepath.ToSlash(outDir)))
	main.WriteString(fmt.Sprintf("\t\"%s\"\n", hostImport))
	main.WriteString("\t\"github.com/MichaelKinsy/PiG/extensions/sdk\"\n)\n\n")
	main.WriteString("func main() {\n")
	main.WriteString(fmt.Sprintf("\tif err := %s.Run(%q, func() error {\n", hostPkg, name))
	if cfg.Register != "" && knownExport(cfg.Register, exports) {
		main.WriteString(fmt.Sprintf("\t\tgen.%s()\n", cfg.Register))
	} else {
		for _, export := range exports {
			main.WriteString(fmt.Sprintf("\t\tgen.%s()\n", export))
		}
	}
	main.WriteString(fmt.Sprintf("\t\t%s.SetRunners(func(ctx sdk.Context, command string) error {\n", hostPkg))
	main.WriteString("\t\t\tswitch command {\n")
	for _, command := range commandNames {
		export := commands[command]
		if !knownExport(export, exports) {
			continue
		}
		if command == "*" {
			main.WriteString(fmt.Sprintf("\t\t\tdefault:\n\t\t\t\tgen.%s()\n", export))
			continue
		}
		main.WriteString(fmt.Sprintf("\t\t\tcase %q:\n\t\t\t\tgen.%s()\n", command, export))
	}
	main.WriteString("\t\t\t}\n\t\t\treturn nil\n\t\t}, func(ctx sdk.Context, event string, data map[string]any) error {\n")
	main.WriteString("\t\t\tswitch event {\n")
	for _, event := range eventNames {
		export := events[event]
		if !knownExport(export, exports) {
			continue
		}
		if event == "*" {
			main.WriteString(fmt.Sprintf("\t\t\tdefault:\n\t\t\t\tgen.%s()\n", export))
			continue
		}
		main.WriteString(fmt.Sprintf("\t\t\tcase %q:\n\t\t\t\tgen.%s()\n", event, export))
	}
	main.WriteString("\t\t\t}\n\t\t\treturn nil\n\t\t})\n")
	main.WriteString("\t\treturn nil\n\t}); err != nil {\n")
	main.WriteString("\t\tfmt.Fprintln(os.Stderr, err)\n\t\tos.Exit(1)\n\t}\n}\n")
	return os.WriteFile(filepath.Join(root, "main.go"), []byte(main.String()), 0o644)
}

func sortedStringKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func knownExport(name string, exports []string) bool {
	for _, export := range exports {
		if export == name {
			return true
		}
	}
	return false
}

// ts2goModuleVersion returns the module version the generated go.mod requires
// for github.com/DustinEwan/ts2go. The module is replaced by a local path, so the
// version only needs to be a syntactically valid one; reading it from the
// compiler binary would need the go tool on PATH, which a stripped host does
// not have.
func ts2goModuleVersion() (string, error) {
	return "v0.0.0", nil
}

// copyDirContents copies a source tree into a temporary build directory.
func copyDirContents(src, dst string, skip map[string]bool) error {
	return copyDirContentsGuarded(src, dst, skip, map[string]bool{})
}

// copyDirContentsGuarded copies a source tree, tracking the real paths of the
// directories on the current recursion path. ancestors holds symlink-resolved
// paths, so a symlink loop (a directory that is its own ancestor) terminates
// instead of exhausting the stack; two links to the same target on different
// branches still copy independently.
func copyDirContentsGuarded(src, dst string, skip, ancestors map[string]bool) error {
	real, err := filepath.EvalSymlinks(src)
	if err != nil {
		return err
	}
	if ancestors[real] {
		return nil
	}
	ancestors[real] = true
	defer delete(ancestors, real)
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if skip[entry.Name()] {
			continue
		}
		from := filepath.Join(src, entry.Name())
		to := filepath.Join(dst, entry.Name())
		// DirEntry.IsDir() is Lstat-based: a symlink to a directory reports
		// false, and the file branch then fails with "is a directory". npm and
		// pnpm layouts are full of such links, so Stat (which follows the link)
		// decides the branch and symlinked directories copy as real trees.
		info, err := os.Stat(from)
		if err != nil {
			// A dangling symlink or an entry removed between ReadDir and Stat
			// (npm's hidden .package-lock.json and its transient links) must not
			// abort staging; skip it.
			if os.IsNotExist(err) {
				continue
			}
			return err
		}
		if info.IsDir() {
			if err := os.MkdirAll(to, 0o755); err != nil {
				return err
			}
			if err := copyDirContentsGuarded(from, to, skip, ancestors); err != nil {
				return err
			}
			continue
		}
		data, err := os.ReadFile(from)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return err
		}
		if err := os.WriteFile(to, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// ts2goMaterializeNodeModules copies pkgRoot's node_modules into the staged
// tree at workDir/node_modules so the ts2go compiler can resolve bare
// specifiers there. A node_modules the source staging already copied is left
// untouched; a package without dependencies stages nothing.
func ts2goMaterializeNodeModules(pkgRoot, workDir string) error {
	dst := filepath.Join(workDir, "node_modules")
	if _, err := os.Stat(dst); err == nil {
		return nil
	}
	src := filepath.Join(pkgRoot, "node_modules")
	info, err := os.Stat(src)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !info.IsDir() {
		return nil
	}
	// copyDirContents does not create the destination root, and workDir exists
	// but workDir/node_modules does not; create it or the first file write hits
	// ENOENT (npm's hidden .package-lock.json sorts first and surfaces it).
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	return copyDirContents(src, dst, nil)
}

// ts2goJsEntryToTS renames a staged JavaScript entry to its .ts counterpart.
// ts2go requires the project entry to be a .ts file (a JS entrypoint fails
// TSG0002), and the Pi bridge rewrites local .js specifiers to .ts, so a shim
// importing the .js file would be rewritten to a specifier that does not
// exist. Renaming the entry in place lets the bridge and compiler consume it
// as a TypeScript source; the compiler's allowJs resolution still covers any
// JavaScript the entry imports.
func ts2goJsEntryToTS(workDir, entryRel string) (string, error) {
	target := strings.TrimSuffix(entryRel, filepath.Ext(entryRel)) + ".ts"
	if err := os.Rename(filepath.Join(workDir, filepath.FromSlash(entryRel)), filepath.Join(workDir, filepath.FromSlash(target))); err != nil {
		return "", fmt.Errorf("stage ts2go JavaScript entry as %s: %w", target, err)
	}
	return target, nil
}

// findPackageRoot walks up from a package entry file to the nearest package.json.
// Published sources can live outside the declared dist directory.
func findPackageRoot(entry string) string {
	dir := filepath.Dir(entry)
	for {
		if fileExists(filepath.Join(dir, "package.json")) {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return filepath.Dir(entry)
		}
		dir = parent
	}
}

// ts2goStageRoot returns the path staged for a single-file entry: a
// source-mapped JS entry stages the mapped TS source's directory, a
// standalone single-file extension (.ts, .mjs, .cjs) stages its entry file
// itself, and any other entry stages the nearest package root.
func ts2goStageRoot(entry string) string {
	root := findPackageRoot(entry)
	if mapped := tsSourceForNodeEntry(root, entry); mapped != entry {
		return filepath.Dir(mapped)
	}
	if isSingleFileEntry(entry) {
		// An entry that references a local relative module is the front of a
		// multi-file package: the referenced sources must be staged too, or ts2go
		// fails to resolve "./scanner.ts" etc. This holds whether the entry sits at
		// its own package root or is nested in a subdirectory such as extensions/
		// (pi.extensions entries are commonly nested, and a root-only sibling scan
		// misses them), so a local reference alone stages the whole package root.
		if entryReferencesLocalModules(entry) {
			return root
		}
		// A .ts entry sitting at its own package root that has sibling .ts sources
		// is the entry of a multi-file package: staging only the file drops the
		// siblings. A nested entry (the bundled single-file examples) or a lone
		// entry stages as its own file.
		if filepath.Dir(entry) == root && packageHasTsSibling(root, entry) {
			return root
		}
		return entry
	}
	return root
}

// piLocalModuleRef matches a relative module specifier in an import, re-export,
// dynamic import, or require. An entry that references one of these is the
// front of a multi-file package: the referenced sources must be staged too.
var piLocalModuleRef = regexp.MustCompile(`(?:\bfrom\s*|\brequire\s*\(\s*|\bimport\s*\(\s*|\bimport\s+)["']\.[^"']*["']`)

// entryReferencesLocalModules reports whether the entry source imports or
// re-exports a relative local module. Published packages keep their sources in
// subdirectories (src/, lib/) that a root-only sibling scan misses, so the
// entry's own references are the reliable multi-file signal.
func entryReferencesLocalModules(entry string) bool {
	data, err := os.ReadFile(entry)
	if err != nil {
		return false
	}
	return piLocalModuleRef.Match(data)
}

// packageHasTsSibling reports whether dir holds a .ts source other than entry,
// i.e. the entry belongs to a multi-file package rather than standing alone.
// Only the package root is scanned: a published package's sibling sources sit
// beside its entry, and a recursive walk would drag every nested fixture into
// the decision.
func packageHasTsSibling(dir, entry string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasSuffix(name, ".ts") || strings.HasSuffix(name, ".d.ts") {
			continue
		}
		if filepath.Join(dir, name) == entry {
			continue
		}
		return true
	}
	return false
}

// isSingleFileEntry reports whether entry is a standalone single-file
// extension entry (.ts, .mjs or .cjs) that stages as its own file. Bare .js
// entries keep package-root staging: their source maps and package
// entrypoints are resolved against the package.
func isSingleFileEntry(entry string) bool {
	lower := strings.ToLower(entry)
	return strings.HasSuffix(lower, ".ts") || strings.HasSuffix(lower, ".mjs") || strings.HasSuffix(lower, ".cjs")
}

// stageTs2goSource stages stage (a file or a directory) into workDir. The
// ts2go bridge compiles every .ts file it is given, so a standalone
// single-file extension (.ts, .mjs, .cjs) stages only its entry file: a
// package's shared extensions/ directory holds one file per extension, and
// staging siblings would merge unrelated extensions into one package
// (redeclared symbols), while staging the nearest package root would drag
// the whole package into the compiler (755 files for coding-agent), OOMing
// or hanging it.
func stageTs2goSource(stage, workDir string) error {
	if info, err := os.Stat(stage); err == nil && !info.IsDir() {
		data, err := os.ReadFile(stage)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(workDir, filepath.Base(stage)), data, 0o644)
	}
	return copyDirContents(stage, workDir, map[string]bool{".ts2go-build": true})
}

// tsSourceForNodeEntry maps a published JavaScript entrypoint back to the
// TypeScript source shipped beside it. npm packages commonly declare a dist
// entry while shipping their sources; the source map is the package's own
// statement of which source produced that entry.
func tsSourceForNodeEntry(srcDir, entry string) string {
	if !strings.HasSuffix(strings.ToLower(entry), ".js") {
		return entry
	}
	mapPath := entry + ".map"
	data, err := os.ReadFile(mapPath)
	if err != nil {
		return entry
	}
	var sourceMap struct {
		Sources []string `json:"sources"`
	}
	if err := json.Unmarshal(data, &sourceMap); err != nil {
		return entry
	}
	for _, source := range sourceMap.Sources {
		if source == "" || strings.HasPrefix(source, "webpack:") {
			continue
		}
		candidate := filepath.Clean(filepath.Join(filepath.Dir(entry), filepath.FromSlash(source)))
		if rel, err := filepath.Rel(srcDir, candidate); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() && strings.HasSuffix(candidate, ".ts") {
			return candidate
		}
	}
	return entry
}
