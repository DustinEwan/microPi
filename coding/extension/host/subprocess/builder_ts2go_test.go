package subprocess

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/mod/modfile"
)

func TestTSourceForNodeEntry(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "dist"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(dir, "dist", "index.js")
	if err := os.WriteFile(entry, []byte("export default function() {}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "src", "index.ts"), []byte("export default function() {}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(entry+".map", []byte(`{"sources":["../src/index.ts"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dir, "src", "index.ts")
	if got := tsSourceForNodeEntry(dir, entry); got != want {
		t.Fatalf("tsSourceForNodeEntry = %q, want %q", got, want)
	}
	tsEntry := filepath.Join(dir, "src", "index.ts")
	if got := tsSourceForNodeEntry(dir, tsEntry); got != tsEntry {
		t.Fatalf("TS entry was rewritten: %q", got)
	}
}

// A JavaScript entry fails TSG0002, so the builder stages it as a .ts source.
// The bridge must then consume it as the plain TypeScript entry it now is.
func TestTs2goJsEntryToTS(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.js"), []byte("export default function factory() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	target, err := ts2goJsEntryToTS(dir, "index.js")
	if err != nil {
		t.Fatalf("ts2goJsEntryToTS: %v", err)
	}
	if target != "index.ts" {
		t.Fatalf("target = %q, want index.ts", target)
	}
	if _, err := os.Stat(filepath.Join(dir, "index.js")); !os.IsNotExist(err) {
		t.Fatalf("original .js entry still present after rename")
	}
	if err := synthesizePiAPIBridge(dir, target); err != nil {
		t.Fatalf("synthesizePiAPIBridge over renamed entry: %v", err)
	}
	source, err := os.ReadFile(filepath.Join(dir, target))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(source), "__pi_extension = function factory") {
		t.Fatalf("renamed JS entry was not rewritten as a factory:\n%s", string(source))
	}
}

// A standalone single-file TypeScript extension stages only its entry
// file: the ts2go bridge compiles every .ts file it is given, so staging
// siblings (a shared extensions/ directory holds one file per extension)
// merges unrelated extensions into one package, and staging the enclosing
// package root drags every sibling source into the bridge and OOMs or hangs
// it (T16 corpus hangs).
func TestTs2goStageRootScopesStandaloneTSExtension(t *testing.T) {
	dir := t.TempDir()
	pkg := filepath.Join(dir, "packages", "coding-agent")
	extDir := filepath.Join(pkg, "examples", "extensions")
	if err := os.MkdirAll(extDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkg, "package.json"), []byte(`{"name":"coding-agent","main":"./dist/index.js"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	// Unrelated sibling sources of the enclosing package.
	for i := 0; i < 20; i++ {
		name := filepath.Join(pkg, fmt.Sprintf("sibling%d.ts", i))
		if err := os.WriteFile(name, []byte("export default function() {}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ext := filepath.Join(extDir, "my-ext.ts")
	if err := os.WriteFile(ext, []byte("export default function factory() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Sibling extensions sharing the entry's directory: they are separate
	// extensions and must not be staged with it.
	siblingExt := filepath.Join(extDir, "other-ext.ts")
	if err := os.WriteFile(siblingExt, []byte("export default function other() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A standalone TypeScript extension stages its entry file itself, not
	// its directory and not the enclosing package root.
	if got := ts2goStageRoot(ext); got != ext {
		t.Fatalf("ts2goStageRoot = %q, want %q", got, ext)
	}
	// The staged tree carries only the entry file, and the bridge sees only
	// it.
	workDir := t.TempDir()
	if err := stageTs2goSource(ts2goStageRoot(ext), workDir); err != nil {
		t.Fatal(err)
	}
	files, err := piSourceFiles(workDir, "my-ext.ts")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0] != "my-ext.ts" {
		t.Fatalf("piSourceFiles = %v, want [my-ext.ts]", files)
	}
	if _, err := os.Stat(filepath.Join(workDir, "other-ext.ts")); !os.IsNotExist(err) {
		t.Fatalf("sibling extension was staged alongside the entry")
	}
}

func TestTs2goStageRootPreservesExistingScopes(t *testing.T) {
	dir := t.TempDir()
	// .js entry with a source map stages the mapped TS source's directory.
	dist := filepath.Join(dir, "dist")
	src := filepath.Join(dir, "src")
	if err := os.MkdirAll(dist, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(dist, "index.js")
	os.WriteFile(entry, []byte("export default function() {}"), 0o644)
	os.WriteFile(filepath.Join(src, "index.ts"), []byte("export default function() {}"), 0o644)
	os.WriteFile(entry+".map", []byte(`{"sources":["../src/index.ts"]}`), 0o644)
	os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"name":"pkg"}`), 0o644)
	if got := ts2goStageRoot(entry); got != src {
		t.Fatalf("ts2goStageRoot(mapped js) = %q, want %q", got, src)
	}
	// The mapped directory still stages as a directory.
	workDir := t.TempDir()
	if err := stageTs2goSource(ts2goStageRoot(entry), workDir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(workDir, "index.ts")); err != nil {
		t.Fatalf("mapped TS source not staged: %v", err)
	}
	// Bare .js entry without a map keeps staging the package root.
	bare := filepath.Join(dir, "cli.js")
	os.WriteFile(bare, []byte("export default function() {}"), 0o644)
	if got := ts2goStageRoot(bare); got != dir {
		t.Fatalf("ts2goStageRoot(bare js) = %q, want %q", got, dir)
	}
}

func TestWriteTs2goModuleQuotesReplacePathsWithSpaces(t *testing.T) {
	// The generated go.mod replaces two modules (the PiG root and the SDK) with
	// local filesystem paths derived from the cache root. Interpolating those
	// paths unquoted makes the go.mod unparseable for any cache root containing
	// a space ("malformed module path ... empty path element"), which fails go
	// mod tidy for real users whose home or cache directory contains a space.
	base := t.TempDir()
	cacheRoot := filepath.Join(base, "cache with spaces")
	root := filepath.Join(cacheRoot, "build")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	err := writeTs2goModule(root, "gen", "example.com/ext/test", defaultTS2GoHostImport, defaultTS2GoHostPackage, "test", ts2goConfig{}, nil, "ts2go")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	// modfile is the go.mod parser the go command uses; before the fix the
	// unquoted space-containing paths failed to parse here.
	file, err := modfile.Parse("go.mod", data, nil)
	if err != nil {
		t.Fatalf("generated go.mod does not parse: %v\n%s", err, data)
	}
	pigRoot, sdkRoot, err := ts2goModuleRoots(cacheRoot)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"github.com/MichaelKinsy/PiG":                filepath.ToSlash(pigRoot),
		"github.com/MichaelKinsy/PiG/extensions/sdk": filepath.ToSlash(sdkRoot),
	}
	if len(file.Replace) != len(want) {
		t.Fatalf("replace count = %d, want %d:\n%s", len(file.Replace), len(want), data)
	}
	for _, r := range file.Replace {
		path, ok := want[r.Old.Path]
		if !ok {
			t.Errorf("unexpected replace %q in generated go.mod", r.Old.Path)
			continue
		}
		if r.New.Path != path {
			t.Errorf("replace %q => %q, want %q", r.Old.Path, r.New.Path, path)
		}
		delete(want, r.Old.Path)
	}
	for path := range want {
		t.Errorf("generated go.mod is missing replace %q:\n%s", path, data)
	}
	// ts2go is an ordinary tagged dependency: required at the real version and
	// never replaced.
	var ts2goRequired bool
	for _, r := range file.Require {
		if r.Mod.Path == "github.com/DustinEwan/ts2go" {
			ts2goRequired = true
			if r.Mod.Version != ts2goVersion {
				t.Errorf("ts2go require = %q, want %q", r.Mod.Version, ts2goVersion)
			}
		}
	}
	if !ts2goRequired {
		t.Errorf("generated go.mod does not require github.com/DustinEwan/ts2go %s:\n%s", ts2goVersion, data)
	}
	for _, r := range file.Replace {
		if r.Old.Path == "github.com/DustinEwan/ts2go" {
			t.Errorf("generated go.mod replaces github.com/DustinEwan/ts2go; ts2go must be an ordinary tagged dependency:\n%s", data)
		}
	}
}

func TestTs2goStageRootScopesSingleFileJSExtensions(t *testing.T) {
	dir := t.TempDir()
	// A package.json ancestor so findPackageRoot would otherwise win.
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"name":"pkg"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ext.mjs", "ext.cjs"} {
		entry := filepath.Join(dir, name)
		if err := os.WriteFile(entry, []byte("export default function() {}"), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := ts2goStageRoot(entry); got != entry {
			t.Errorf("ts2goStageRoot(%s) = %q, want the entry file itself", name, got)
		}
	}
	// Bare .js keeps package-root staging (invariant).
	js := filepath.Join(dir, "ext.js")
	if err := os.WriteFile(js, []byte("export default function() {}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := ts2goStageRoot(js); got != dir {
		t.Errorf("ts2goStageRoot(bare js) = %q, want package root %q", got, dir)
	}
}

func TestTs2goStageRootStagesNestedEntryWithLocalImports(t *testing.T) {
	// pi.extensions entries are commonly nested (extensions/index.ts) and import
	// sibling sources by relative path. Staging only the entry drops them and
	// ts2go fails to resolve "./scanner.ts", so a local reference must stage the
	// whole package root regardless of how deeply the entry is nested.
	dir := t.TempDir()
	extDir := filepath.Join(dir, "extensions")
	if err := os.MkdirAll(extDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"name":"pkg","pi":{"extensions":["./extensions/index.ts"]}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(extDir, "index.ts")
	if err := os.WriteFile(entry, []byte("import { scan } from \"./scanner.ts\";\nexport default function() { return scan(); }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(extDir, "scanner.ts"), []byte("export function scan(): string { return \"ok\"; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := ts2goStageRoot(entry); got != dir {
		t.Fatalf("ts2goStageRoot(nested local-import entry) = %q, want package root %q", got, dir)
	}
	workDir := t.TempDir()
	if err := stageTs2goSource(ts2goStageRoot(entry), workDir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(workDir, "extensions", "scanner.ts")); err != nil {
		t.Fatalf("referenced sibling not staged: %v", err)
	}
}

func TestTs2goDirectoryEntryWithMissingDeclaredEntryFailsStably(t *testing.T) {
	// A dummy ts2go on PATH keeps buildTs2go from extracting the embedded
	// toolchain; the failure happens at entry resolution, before the
	// compiler runs.
	binDir := t.TempDir()
	dummy := filepath.Join(binDir, "ts2go")
	if err := os.WriteFile(dummy, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	cacheRoot := t.TempDir()
	pkg := filepath.Join(cacheRoot, "pkg")
	if err := os.MkdirAll(pkg, 0o755); err != nil {
		t.Fatal(err)
	}
	// The declared entry is deliberately absent: the package was never built.
	if err := os.WriteFile(filepath.Join(pkg, "package.json"), []byte(`{"name":"pkg","pi":{"extensions":["./entry.mjs"]}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	err := buildTs2go(t.Context(), cacheRoot, pkg, filepath.Join(cacheRoot, "out"), "pkg")
	if err == nil {
		t.Fatal("buildTs2go succeeded; want a resolution error")
	}
	if !strings.Contains(err.Error(), "build the package first") {
		t.Errorf("error = %q, want the stable resolution message", err)
	}
	if strings.Contains(err.Error(), "ts2go-src-") {
		t.Errorf("error leaks the temporary workDir path: %q", err)
	}
}

func TestWriteTs2goModulePinsXSysRequire(t *testing.T) {
	// T33: the generated module imports ts2goext, whose darwin-only file
	// (node_os_stats_darwin.go) pulls in golang.org/x/sys. `go mod tidy` scans
	// all GOOS/GOARCH, so an unpinned x/sys sends tidy to the module proxy and
	// fails offline. The generated go.mod must carry an explicit require so tidy
	// resolves x/sys from the local module cache.
	base := t.TempDir()
	cacheRoot := filepath.Join(base, "cache")
	root := filepath.Join(cacheRoot, "build")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	err := writeTs2goModule(root, "gen", "example.com/ext/test", defaultTS2GoHostImport, defaultTS2GoHostPackage, "test", ts2goConfig{}, nil, "ts2go")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	file, err := modfile.Parse("go.mod", data, nil)
	if err != nil {
		t.Fatalf("generated go.mod does not parse: %v\n%s", err, data)
	}
	for _, req := range file.Require {
		if req.Mod.Path == "golang.org/x/sys" {
			if req.Mod.Version != ts2goGeneratedXSysVersion {
				t.Errorf("x/sys require = %s, want %s", req.Mod.Version, ts2goGeneratedXSysVersion)
			}
			return
		}
	}
	t.Fatalf("generated go.mod is missing the golang.org/x/sys require:\n%s", data)
}

func TestWriteTs2goModulePinsXTextRequire(t *testing.T) {
	// The host ABI closure packages internal/yaml12, internal/jsstring and
	// internal/codingagent/frontmatter beside lib/ts2goext, and they import
	// golang.org/x/text/encoding. Without an explicit pin tidy reaches for the
	// module proxy and fails offline, exactly as for x/sys.
	base := t.TempDir()
	cacheRoot := filepath.Join(base, "cache")
	root := filepath.Join(cacheRoot, "build")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	err := writeTs2goModule(root, "gen", "example.com/ext/test", defaultTS2GoHostImport, defaultTS2GoHostPackage, "test", ts2goConfig{}, nil, "ts2go")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	file, err := modfile.Parse("go.mod", data, nil)
	if err != nil {
		t.Fatalf("generated go.mod does not parse: %v\n%s", err, data)
	}
	for _, req := range file.Require {
		if req.Mod.Path == "golang.org/x/text" {
			if req.Mod.Version != ts2goGeneratedXTextVersion {
				t.Errorf("x/text require = %s, want %s", req.Mod.Version, ts2goGeneratedXTextVersion)
			}
			return
		}
	}
	t.Fatalf("generated go.mod is missing the golang.org/x/text require:\n%s", data)
}

func TestTs2goModulePinsXSysMatchesRepoGoMod(t *testing.T) {
	// Drift gate: ts2goGeneratedXSysVersion is hardcoded because
	// writeTs2goModule runs on end-user machines where this repo's go.mod does
	// not exist. The constant must still track the repo's own golang.org/x/sys
	// version, or the generated module pins a version the repo no longer uses.
	// This test runs in-tree, so it reads the repo go.mod and enforces the
	// match — a genuine gate, not a tautology comparing generated output to the
	// generator's own stale input.
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	dir := filepath.Dir(thisFile)
	var repoGoMod []byte
	for {
		if data, err := os.ReadFile(filepath.Join(dir, "go.mod")); err == nil {
			repoGoMod = data
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no go.mod found walking up from the test file")
		}
		dir = parent
	}
	file, err := modfile.Parse("go.mod", repoGoMod, nil)
	if err != nil {
		t.Fatalf("repo go.mod does not parse: %v", err)
	}
	for _, req := range file.Require {
		if req.Mod.Path == "golang.org/x/sys" {
			if req.Mod.Version != ts2goGeneratedXSysVersion {
				t.Fatalf("repo go.mod pins golang.org/x/sys %s but ts2goGeneratedXSysVersion = %s; update the constant to match", req.Mod.Version, ts2goGeneratedXSysVersion)
			}
			return
		}
	}
	t.Fatal("repo go.mod does not require golang.org/x/sys; ts2goGeneratedXSysVersion may be stale")
}

func TestTs2goModulePinsXTextMatchesRepoGoMod(t *testing.T) {
	// Same drift gate as TestTs2goModulePinsXSysMatchesRepoGoMod for the x/text
	// pin the host ABI closure needs.
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	dir := filepath.Dir(thisFile)
	var repoGoMod []byte
	for {
		if data, err := os.ReadFile(filepath.Join(dir, "go.mod")); err == nil {
			repoGoMod = data
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no go.mod found walking up from the test file")
		}
		dir = parent
	}
	file, err := modfile.Parse("go.mod", repoGoMod, nil)
	if err != nil {
		t.Fatalf("repo go.mod does not parse: %v", err)
	}
	for _, req := range file.Require {
		if req.Mod.Path == "golang.org/x/text" {
			if req.Mod.Version != ts2goGeneratedXTextVersion {
				t.Fatalf("repo go.mod pins golang.org/x/text %s but ts2goGeneratedXTextVersion = %s; update the constant to match", req.Mod.Version, ts2goGeneratedXTextVersion)
			}
			return
		}
	}
	t.Fatal("repo go.mod does not require golang.org/x/text; ts2goGeneratedXTextVersion may be stale")
}
