// Command ts2gopackgen packages the compiler, Node, and TypeScript compiler
// API assets upi needs to build ts2go extensions without a source checkout or
// a separately installed ts2go toolchain.
package main

import (
	"archive/zip"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

func main() {
	out := flag.String("out", "coding/extension/host/subprocess/ts2go_toolchain.zip", "zip output")
	compiler := flag.String("compiler", "", "ts2go compiler binary (default: ts2go on PATH)")
	node := flag.String("node", "", "Node binary (default: node on PATH)")
	tsapi := flag.String("tsapi", "../ts2go/tools/tsapi", "ts2go TypeScript API bridge directory")
	versions := flag.String("versions", "../ts2go/versions.json", "ts2go versions.json")
	goos := flag.String("goos", "", "target GOOS (default: runtimeGOOS)")
	goarch := flag.String("goarch", "", "target GOARCH (default: runtimeGOARCH)")
	flag.Parse()
	if err := generate(*out, *compiler, *node, *tsapi, *versions, *goos, *goarch); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func generate(out, compiler, node, tsapi, versions, goos, goarch string) error {
	if compiler == "" {
		path, err := exec.LookPath("ts2go")
		if err != nil {
			return fmt.Errorf("find ts2go compiler: %w", err)
		}
		compiler = path
	}
	if node == "" {
		path, err := exec.LookPath("node")
		if err != nil {
			return fmt.Errorf("find Node binary: %w", err)
		}
		node = path
	}
	bin := "compiler/ts2go"
	nodeBin := "node/node"
	if strings.EqualFold(goos, "windows") {
		bin += ".exe"
		nodeBin += ".exe"
	}
	files := map[string][]byte{}
	if err := addFile(files, bin, compiler); err != nil {
		return err
	}
	if err := addFile(files, nodeBin, node); err != nil {
		return err
	}
	if err := addFile(files, "root/versions.json", versions); err != nil {
		return err
	}
	if err := addFile(files, "root/tools/tsapi/bridge.js", filepath.Join(tsapi, "bridge.js")); err != nil {
		return err
	}
	if err := addFile(files, "root/tools/tsapi/package.json", filepath.Join(tsapi, "package.json")); err != nil {
		return err
	}
	typescript := filepath.Join(tsapi, "node_modules", "typescript")
	info, err := os.Stat(typescript)
	if err != nil {
		return fmt.Errorf("pinned TypeScript package: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("pinned TypeScript package %s is not a directory", typescript)
	}
	if err := addTree(files, "root/tools/tsapi/node_modules/typescript", typescript); err != nil {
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
	if err := zw.Close(); err != nil {
		return err
	}
	return f.Close()
}

func addFile(files map[string][]byte, name, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	files[name] = data
	return nil
}

func addTree(files map[string][]byte, prefix, root string) error {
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
		return addFile(files, prefix+"/"+filepath.ToSlash(rel), path)
	})
}
func targetGOOS() string {
	if value := os.Getenv("GOOS"); value != "" {
		return value
	}
	return runtime.GOOS
}

func targetGOARCH() string {
	if value := os.Getenv("GOARCH"); value != "" {
		return value
	}
	return runtime.GOARCH
}
