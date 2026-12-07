package subprocess

import (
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
