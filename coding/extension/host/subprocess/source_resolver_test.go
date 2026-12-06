package subprocess

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/mod/modfile"

	"github.com/MichaelKinsy/PiG/coding/extension/host/runtimecell"
	"github.com/MichaelKinsy/PiG/internal/testenv"
)

func TestResolveExtConfigMapsConventionalFactory(t *testing.T) {
	root := t.TempDir()
	writeResolverFile(t, filepath.Join(root, "go.mod"), "module example.com/review\n\ngo 1.26\n")
	writeResolverFile(t, filepath.Join(root, "extension.go"), "package review\nimport sdk \"github.com/MichaelKinsy/PiG/extensions/sdk\"\nfunc Extension() *sdk.Extension { return nil }\n")
	config, definition, err := ResolveExtConfigWithIdentity(root, "review")
	if err != nil {
		t.Fatal(err)
	}
	if config.Name != "review" || config.Source != root || config.RuntimeLanguage != "go" || config.EntrypointKind != "factory" || config.Factory != "Extension" || config.Isolation != "shared-ok" {
		t.Fatalf("config = %#v", config)
	}
	if definition == nil || !definition.Packable {
		t.Fatalf("definition = %#v", definition)
	}
}

func TestResolveExtConfigBuildsEachExactFactoryPackageInOneModule(t *testing.T) {
	root := t.TempDir()
	sdkRoot, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "extensions", "sdk"))
	if err != nil {
		t.Fatal(err)
	}
	writeResolverFile(t, filepath.Join(root, "go.mod"), fmt.Sprintf("module example.com/multi\n\ngo 1.26\n\nrequire github.com/MichaelKinsy/PiG/extensions/sdk v0.0.0\nreplace github.com/MichaelKinsy/PiG/extensions/sdk => %s\n", modfile.AutoQuote(sdkRoot)))
	for _, name := range []string{"alpha", "beta"} {
		writeResolverFile(t, filepath.Join(root, name, "extension.go"), "package "+name+"\nimport sdk \"github.com/MichaelKinsy/PiG/extensions/sdk\"\nfunc Extension() *sdk.Extension { return sdk.New(\""+name+"\") }\n")
	}
	if _, _, err := ResolveExtConfig(root); err == nil || !strings.Contains(err.Error(), "example.com/multi/alpha") || !strings.Contains(err.Error(), "example.com/multi/beta") {
		t.Fatalf("module root ambiguity = %v", err)
	}
	cacheRoot := t.TempDir()
	for _, name := range []string{"alpha", "beta"} {
		config, definition, err := ResolveExtConfig(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		if config.Name != name || config.Source != root || config.Package != "example.com/multi/"+name || definition.Root != root {
			t.Fatalf("%s config=%#v definition=%#v", name, config, definition)
		}
		extension, err := goExtensionFromConfig(config)
		if err != nil {
			t.Fatal(err)
		}
		cell, err := runtimecell.BuildGoPackedCell(context.Background(), cacheRoot, "exact-"+name, []runtimecell.GoExtension{extension})
		if err != nil {
			t.Fatalf("build %s: %v", name, err)
		}
		if _, err := os.Stat(cell.BinaryPath); err != nil {
			t.Fatalf("%s binary: %v", name, err)
		}
	}
}

// A Go factory selected through a directory link keeps the link's name as its
// identity and builds from the selected path, as the same module selected
// directly does.
func TestResolveExtConfigNamesLinkedGoFactoryBySelectedPath(t *testing.T) {
	parent := t.TempDir()
	sdkRoot, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "extensions", "sdk"))
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(parent, "x", "extension")
	writeResolverFile(t, filepath.Join(target, "go.mod"), fmt.Sprintf("module example.com/x/extension\n\ngo 1.26\n\nrequire github.com/MichaelKinsy/PiG/extensions/sdk v0.0.0\nreplace github.com/MichaelKinsy/PiG/extensions/sdk => %s\n", modfile.AutoQuote(sdkRoot)))
	writeResolverFile(t, filepath.Join(target, "extension.go"), "package extension\nimport sdk \"github.com/MichaelKinsy/PiG/extensions/sdk\"\nfunc Extension() *sdk.Extension { return sdk.New(\"linked\") }\n")
	link := filepath.Join(parent, "extensions", "linked")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	testenv.RequireDirectoryLink(t, target, link)
	config, _, err := ResolveExtConfig(link)
	if err != nil {
		t.Fatal(err)
	}
	if config.Name != "linked" || config.Source != link || config.Package != "example.com/x/extension" || config.EntrypointKind != "factory" || config.Isolation != "shared-ok" {
		t.Fatalf("config = %#v", config)
	}
	extension, err := goExtensionFromConfig(config)
	if err != nil {
		t.Fatal(err)
	}
	cell, err := runtimecell.BuildGoPackedCell(context.Background(), t.TempDir(), "linked", []runtimecell.GoExtension{extension})
	if err != nil {
		t.Fatalf("build linked factory: %v", err)
	}
	if _, err := os.Stat(cell.BinaryPath); err != nil {
		t.Fatalf("linked factory binary: %v", err)
	}
}

// A linked Go factory whose target is a member of a go.work builds against
// the workspace's sibling modules, as the target selected directly does.
func TestResolveExtConfigBuildsLinkedGoFactoryInTargetWorkspace(t *testing.T) {
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sdkRoot, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "extensions", "sdk"))
	if err != nil {
		t.Fatal(err)
	}
	workspace := filepath.Join(parent, "x")
	writeResolverFile(t, filepath.Join(workspace, "go.work"), "go 1.26\n\nuse (\n\t./extension\n\t./lib\n)\n")
	writeResolverFile(t, filepath.Join(workspace, "lib", "go.mod"), "module example.com/lib\n\ngo 1.26\n")
	writeResolverFile(t, filepath.Join(workspace, "lib", "lib.go"), "package lib\n\nconst Name = \"linked\"\n")
	target := filepath.Join(workspace, "extension")
	writeResolverFile(t, filepath.Join(target, "go.mod"), fmt.Sprintf("module example.com/x/extension\n\ngo 1.26\n\nrequire (\n\tgithub.com/MichaelKinsy/PiG/extensions/sdk v0.0.0\n\texample.com/lib v0.0.0\n)\n\nreplace github.com/MichaelKinsy/PiG/extensions/sdk => %s\n", modfile.AutoQuote(sdkRoot)))
	writeResolverFile(t, filepath.Join(target, "extension.go"), "package extension\n\nimport (\n\t\"example.com/lib\"\n\tsdk \"github.com/MichaelKinsy/PiG/extensions/sdk\"\n)\n\nfunc Extension() *sdk.Extension { return sdk.New(lib.Name) }\n")
	link := filepath.Join(parent, "extensions", "linked")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	testenv.RequireDirectoryLink(t, target, link)
	config, _, err := ResolveExtConfig(link)
	if err != nil {
		t.Fatal(err)
	}
	extension, err := goExtensionFromConfig(config)
	if err != nil {
		t.Fatal(err)
	}
	cell, err := runtimecell.BuildGoPackedCell(context.Background(), t.TempDir(), "linked", []runtimecell.GoExtension{extension})
	if err != nil {
		t.Fatalf("build linked workspace member: %v", err)
	}
	if _, err := os.Stat(cell.BinaryPath); err != nil {
		t.Fatalf("linked workspace member binary: %v", err)
	}
}

// A ts2go directory compiles to a native binary and is resolved as an
// isolated factory rooted at the source directory, with its own SDK identity.
func TestResolveExtConfigMapsTs2goFactory(t *testing.T) {
	root := t.TempDir()
	writeResolverFile(t, filepath.Join(root, "ts2go.json"), `{"entry":"index.ts"}`)
	writeResolverFile(t, filepath.Join(root, "index.ts"), "export default function extension(pi) {}\n")
	config, definition, err := ResolveExtConfigWithIdentity(root, "review")
	if err != nil {
		t.Fatal(err)
	}
	if config.RuntimeLanguage != "ts2go" || config.EntrypointKind != "factory" || config.Isolation != "isolated" || config.SDKName != "micropi/ts2go" || config.Source != root || definition.Packable {
		t.Fatalf("ts2go config/definition = %#v / %#v", config, definition)
	}
}

func TestResolveExtConfigMapsPlainTypeScriptToTs2go(t *testing.T) {
	root := t.TempDir()
	writeResolverFile(t, filepath.Join(root, "index.js"), "export default function extension(pi) {}\n")
	config, definition, err := ResolveExtConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	if config.RuntimeLanguage != "ts2go" || config.EntrypointKind != "factory" || definition.Language != "ts2go" {
		t.Fatalf("plain TypeScript config/definition = %#v / %#v", config, definition)
	}
}

func TestResolveExtConfigMapsExactExecutableToStandalone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "standalone")
	writeResolverFile(t, path, "binary")
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatal(err)
	}
	config, _, err := ResolveExtConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if config.Name != "standalone" || config.Path != path || config.Source != "" || config.EntrypointKind != "standalone" || config.Isolation != "isolated" {
		t.Fatalf("config = %#v", config)
	}
}

func writeResolverFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
