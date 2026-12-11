package subprocess

import (
	"fmt"
	"os"
	"path/filepath"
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

func TestWriteTs2goModuleEmitsNoReplace(t *testing.T) {
	// The generated go.mod is an ordinary module definition: it requires the
	// PiG root module, the extension SDK module, and the ts2go runtime module
	// at published versions and carries NO replace directives. This proves the
	// template writeTs2goModule emits; `go mod tidy` rewrites the file in place
	// afterwards, so it does not prove the post-tidy module.
	root := t.TempDir()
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
	if len(file.Replace) != 0 {
		t.Fatalf("generated go.mod carries %d replace directive(s), want none:\n%s", len(file.Replace), data)
	}
	want := map[string]string{
		"github.com/MichaelKinsy/PiG":                ts2goPiModuleVersion,
		"github.com/MichaelKinsy/PiG/extensions/sdk": ts2goSDKVersion,
		"github.com/DustinEwan/ts2go":                ts2goRuntimeVersion,
	}
	for _, req := range file.Require {
		version, ok := want[req.Mod.Path]
		if !ok {
			t.Errorf("unexpected require %q in generated go.mod", req.Mod.Path)
			continue
		}
		if req.Mod.Version != version {
			t.Errorf("require %q = %s, want %s", req.Mod.Path, req.Mod.Version, version)
		}
		delete(want, req.Mod.Path)
	}
	for path := range want {
		t.Errorf("generated go.mod is missing require %q:\n%s", path, data)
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
