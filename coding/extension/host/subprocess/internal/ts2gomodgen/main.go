// Command ts2gomodgen packages the Go modules a generated ts2go extension
// needs, so a upi binary can build extensions without a source checkout.
package main

import (
	"archive/zip"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const modulePrefix = "github.com/MichaelKinsy/PiG/"

// localClosure returns the module-internal packages lib/ts2goext and
// extensions/sdk import that the hosted trees do not carry themselves.
func localClosure() ([]string, error) {
	out, err := exec.Command("go", "list", "-deps", "./lib/ts2goext", "./extensions/sdk").Output()
	if err != nil {
		return nil, fmt.Errorf("go list -deps for the ts2go module closure: %w", err)
	}
	var extra []string
	for _, line := range strings.Split(string(out), "\n") {
		pkg := strings.TrimSpace(line)
		if !strings.HasPrefix(pkg, modulePrefix) {
			continue
		}
		rel := strings.TrimPrefix(pkg, modulePrefix)
		if rel == "lib/ts2goext" || strings.HasPrefix(rel, "lib/ts2goext/") || rel == "extensions/sdk" || strings.HasPrefix(rel, "extensions/sdk/") {
			continue
		}
		extra = append(extra, rel)
	}
	sort.Strings(extra)
	return extra, nil
}

func main() {
	out := flag.String("out", "coding/extension/host/subprocess/ts2go_modules.zip", "zip output")
	libDir := flag.String("lib", "lib/ts2go", "local module output")
	ts2goRoot := flag.String("ts2go", "", "ts2go source checkout containing runtime/tsgo")
	flag.Parse()
	if err := generate(*out, *libDir, *ts2goRoot); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func generate(out, libDir, ts2goRoot string) error {
	files := map[string][]byte{
		"pig/go.mod":   []byte("module github.com/MichaelKinsy/PiG\n\ngo 1.27.0\n"),
		"ts2go/go.mod": []byte("module github.com/DustinEwan/ts2go\n\ngo 1.26\n"),
	}
	// Embed every top-level lib/ts2goext source file so generated extensions
	// can resolve the full host ABI (T14 added the node builtin coverage
	// files; the previous hardcoded pair went stale the moment they landed).
	// Test files and subpackages (pisdk) are not part of the generated
	// extension build and stay out.
	if err := addTree(files, "pig/lib/ts2goext", "lib/ts2goext", func(path string) bool {
		return !strings.Contains(path, "/") && strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go")
	}); err != nil {
		return err
	}
	if err := addTree(files, "sdk", "extensions/sdk", func(path string) bool { return true }); err != nil {
		return err
	}
	// The host ABI reaches beyond its own tree: pi_host_methods.go reuses the
	// repo's frontmatter, YAML and number implementations. Package their whole
	// module-internal closure so the generated module resolves without a
	// source checkout.
	closure, err := localClosure()
	if err != nil {
		return err
	}
	for _, rel := range closure {
		if err := addTree(files, "pig/"+rel, rel, func(path string) bool {
			return strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go")
		}); err != nil {
			return err
		}
	}
	if err := addTree(files, "ts2go/runtime/tsgo", filepath.Join(ts2goRoot, "runtime", "tsgo"), func(path string) bool {
		return !strings.HasSuffix(path, "_test.go") && !strings.HasPrefix(path, ".") && !strings.HasPrefix(path, "_")
	}); err != nil {
		return err
	}

	if err := writeLibModule(libDir, files); err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		h := &zip.FileHeader{Name: name, Method: zip.Deflate}
		h.SetModTime(time.Unix(0, 0).UTC())
		h.SetMode(0o644)
		w, err := zw.CreateHeader(h)
		if err != nil {
			return err
		}
		if _, err := w.Write(files[name]); err != nil {
			return err
		}
	}
	return zw.Close()
}

func addFile(files map[string][]byte, name, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	files[name] = data
	return nil
}

func addTree(files map[string][]byte, prefix, root string, include func(string) bool) error {
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if entry.IsDir() {
			if entry.Name() == ".git" || entry.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		rel = filepath.ToSlash(rel)
		if !include(rel) {
			return nil
		}
		return addFile(files, prefix+"/"+rel, path)
	})
}

func writeLibModule(dir string, files map[string][]byte) error {
	for name, data := range files {
		rel, ok := strings.CutPrefix(name, "ts2go/")
		if !ok {
			continue
		}
		target := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}
