package subprocess

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
