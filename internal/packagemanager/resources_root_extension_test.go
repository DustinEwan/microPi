package packagemanager

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/MichaelKinsy/PiG/coding/packagecontent"
	"github.com/MichaelKinsy/PiG/internal/codingagent"
	"github.com/MichaelKinsy/PiG/tui"
)

// writeStandaloneTs2goExtensionAt writes the standalone TypeScript extension
// shape D57 narrowed the install refusal for: a ts2go.json, a TypeScript
// entrypoint and a package.json, with no pi manifest of any kind, so the root
// contributes zero Package resources of its own.
func writeStandaloneTs2goExtensionAt(t *testing.T, root string) {
	t.Helper()
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"ts2go.json":   `{"entry":"index.ts"}`,
		"index.ts":     "export default function extension(pi) {}\n",
		"package.json": `{"name":"demoext","version":"1.0.0"}`,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func collectRootExtensionItems(t *testing.T, cwd, agentDir, source, root string) []tui.ResourceItem {
	t.Helper()
	sm := codingagent.NewSettingsManager(cwd, agentDir)
	gotRoot, err := SourceRootForResources(cwd, agentDir, sm, source, false)
	if err != nil {
		t.Fatal(err)
	}
	if gotRoot != root {
		t.Fatalf("SourceRootForResources(%q) = %q, want %q", source, gotRoot, root)
	}
	pkg := ConfiguredPackage{Source: codingagent.PackageSource{Source: source}, Scope: "user", InstalledPath: root}
	items, err := CollectPackageResourceItems(root, pkg, false)
	if err != nil {
		t.Fatal(err)
	}
	return items
}

// T21 item (c), D57 narrowed review: the root-as-extension fallback
// (package-manager.ts:1377-1384) used to fire only for local directories, so
// an npm or Git root that is a standalone TypeScript extension and contributes
// no Package resources was a silent no-op. The fallback must now load such a
// root for npm and Git sources too.
func TestCollectPackageResourceItemsLoadsTs2goExtensionRootFromNpmAndGit(t *testing.T) {
	for _, source := range []string{"npm:demoext", "git:github.com/example/demoext"} {
		t.Run(source, func(t *testing.T) {
			cwd, agentDir := t.TempDir(), t.TempDir()
			root, err := SourceRootForResources(cwd, agentDir, codingagent.NewSettingsManager(cwd, agentDir), source, false)
			if err != nil {
				t.Fatal(err)
			}
			writeStandaloneTs2goExtensionAt(t, root)
			if packagecontent.DescribesResources(root) {
				t.Fatal("fixture must contribute no Package resources of its own")
			}
			items := collectRootExtensionItems(t, cwd, agentDir, source, root)
			if len(items) != 1 ||
				items[0].ResourceType != tui.ResourceExtensions ||
				!items[0].Enabled ||
				items[0].Path != root ||
				items[0].BaseDir != root ||
				items[0].PackageRoot != root {
				t.Fatalf("npm/Git ts2go extension root contributed %+v; want the root itself as its one enabled extension", items)
			}
		})
	}
}

// The fallback stays narrow: Go, Rust and Python roots keep their refusal (the
// D57 exemption is TypeScript-only), a mixed Go/ts2go root resolves to Go and
// is not loaded as an extension, and a plain npm library without ts2go.json is
// never loaded as an extension.
func TestCollectPackageResourceItemsRootExtensionFallbackStaysNarrow(t *testing.T) {
	cases := []struct {
		name   string
		source string
		files  map[string]string
	}{
		{
			name:   "go extension root",
			source: "npm:demoext",
			files: map[string]string{
				"go.mod":  "module demoext\n\ngo 1.26\n",
				"main.go": "package main\n\nfunc main() {}\n",
			},
		},
		{
			name:   "mixed go and ts2go root",
			source: "npm:demoext",
			files: map[string]string{
				"ts2go.json": `{"entry":"index.ts"}`,
				"index.ts":   "export default function extension(pi) {}\n",
				"go.mod":     "module demoext\n\ngo 1.26\n",
				"main.go":    "package main\n\nfunc main() {}\n",
			},
		},
		{
			name:   "plain npm library",
			source: "npm:demoext",
			files: map[string]string{
				"package.json": `{"name":"demoext","type":"module"}`,
				"index.js":     "export default function extension(pi) {}\n",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cwd, agentDir := t.TempDir(), t.TempDir()
			root, err := SourceRootForResources(cwd, agentDir, codingagent.NewSettingsManager(cwd, agentDir), tc.source, false)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(root, 0o755); err != nil {
				t.Fatal(err)
			}
			for name, content := range tc.files {
				if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			items := collectRootExtensionItems(t, cwd, agentDir, tc.source, root)
			if len(items) != 0 {
				t.Fatalf("%s contributed %+v; want no resources without a pi manifest", tc.name, items)
			}
		})
	}
}
