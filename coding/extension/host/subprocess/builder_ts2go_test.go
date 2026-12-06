package subprocess

import (
	"os"
	"path/filepath"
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
