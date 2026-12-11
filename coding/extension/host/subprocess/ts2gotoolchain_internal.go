package subprocess

import (
	"archive/zip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

//go:embed ts2go_toolchain.zip
var ts2goToolchainFS embed.FS

//go:embed ts2go_toolchain_darwin_arm64.zip
var ts2goToolchainDarwinArmFS embed.FS

func toolchainArchiveFS() embed.FS {
	if runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" {
		return ts2goToolchainDarwinArmFS
	}
	return ts2goToolchainFS
}

type fsFile struct {
	*zip.File
}

func (f fsFile) Open() (fs.File, error) {
	r, err := f.File.Open()
	if err != nil {
		return nil, err
	}
	return fsFileReader{ReadCloser: r, info: f.File.FileInfo()}, nil
}

func (f fsFile) Stat() (fs.FileInfo, error) { return f.File.FileInfo(), nil }

type fsFileReader struct {
	io.ReadCloser
	info fs.FileInfo
}

func (f fsFileReader) Stat() (fs.FileInfo, error) { return f.info, nil }

// ts2goPack is a read-only ZIP filesystem with directory entries synthesized
// from path prefixes. The generated archive carries fixed timestamps so builds
// are stable across checkouts. digest is the first 8 bytes of the SHA-256 of
// the toolchain archive itself: it names the materialized cache directory, so
// a toolchain bump gets a fresh directory instead of reusing the one a
// different artifact (the Go source modules) used to name.
type ts2goPack struct {
	files  map[string]*zip.File
	dirs   map[string][]string
	digest string
}

func openTs2goPack(source fs.FS) (*ts2goPack, error) {
	if source == nil {
		return nil, errors.New("embedded ts2go toolchain is unavailable in this build")
	}
	data, err := fs.ReadFile(source, "ts2go_toolchain.zip")
	if err != nil {
		return nil, fmt.Errorf("read embedded ts2go toolchain: %w", err)
	}
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:8])
	zr, err := zip.NewReader(strings.NewReader(string(data)), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("open embedded ts2go toolchain: %w", err)
	}
	pack := &ts2goPack{files: map[string]*zip.File{}, dirs: map[string][]string{".": nil}, digest: digest}
	seenDirs := map[string]bool{".": true}
	for _, file := range zr.File {
		name := strings.TrimPrefix(file.Name, "./")
		pack.files[name] = file
		for dir := pathDir(name); dir != "." && dir != ""; dir = pathDir(dir) {
			if !seenDirs[dir] {
				seenDirs[dir] = true
				parent := pathDir(dir)
				pack.dirs[parent] = append(pack.dirs[parent], pathBase(dir))
			}
		}
	}
	for dir := range pack.dirs {
		sortStrings(pack.dirs[dir])
	}
	return pack, nil
}

func pathDir(name string) string {
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		return name[:i]
	}
	return "."
}

func pathBase(name string) string {
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		return name[i+1:]
	}
	return name
}

func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}

func (p *ts2goPack) Open(name string) (fs.File, error) {
	name = strings.TrimPrefix(filepath.ToSlash(name), "./")
	if file := p.files[name]; file != nil {
		r, err := file.Open()
		if err != nil {
			return nil, err
		}
		return fsFileReader{ReadCloser: r, info: file.FileInfo()}, nil
	}
	if _, ok := p.dirs[name]; ok {
		return &packDir{name: name, pack: p}, nil
	}
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}

func (p *ts2goPack) Stat(name string) (fs.FileInfo, error) {
	name = strings.TrimPrefix(filepath.ToSlash(name), "./")
	if file := p.files[name]; file != nil {
		return file.FileInfo(), nil
	}
	if _, ok := p.dirs[name]; ok {
		return packDirInfo(name), nil
	}
	return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrNotExist}
}

func (p *ts2goPack) ReadDir(name string) ([]fs.DirEntry, error) {
	name = strings.TrimPrefix(filepath.ToSlash(name), "./")
	if name == "" {
		name = "."
	}
	children, ok := p.dirs[name]
	if !ok {
		if _, isFile := p.files[name]; isFile {
			return nil, &fs.PathError{Op: "readdir", Path: name, Err: errors.New("not a directory")}
		}
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrNotExist}
	}
	entries := make([]fs.DirEntry, 0, len(children))
	for _, child := range children {
		full := child
		if name != "." {
			full = name + "/" + child
		}
		if _, isDir := p.dirs[full]; isDir {
			entries = append(entries, packEntry{info: packDirInfo(child)})
			continue
		}
		info := p.files[full].FileInfo()
		entries = append(entries, packEntry{info: info})
	}
	return entries, nil
}

type packDir struct {
	name string
	pack *ts2goPack
	off  int
}

func (d *packDir) Stat() (fs.FileInfo, error) { return packDirInfo(d.name), nil }
func (d *packDir) Read([]byte) (int, error)   { return 0, fs.ErrInvalid }
func (d *packDir) Close() error               { return nil }
func (d *packDir) ReadDir(n int) ([]fs.DirEntry, error) {
	entries, err := d.pack.ReadDir(d.name)
	if err != nil {
		return nil, err
	}
	if n <= 0 || d.off >= len(entries) {
		rest := entries[d.off:]
		d.off = len(entries)
		return rest, nil
	}
	end := d.off + n
	if end > len(entries) {
		end = len(entries)
	}
	rest := entries[d.off:end]
	d.off = end
	return rest, nil
}

type packEntry struct{ info fs.FileInfo }

func (e packEntry) Info() (fs.FileInfo, error) { return e.info, nil }
func (e packEntry) Name() string               { return e.info.Name() }
func (e packEntry) IsDir() bool                { return e.info.IsDir() }
func (e packEntry) Type() fs.FileMode          { return e.info.Mode().Type() }

type packDirInfo string

func (packDirInfo) Name() string       { return "" }
func (d packDirInfo) NameBase() string { return pathBase(string(d)) }
func (packDirInfo) Size() int64        { return 0 }
func (packDirInfo) Mode() fs.FileMode  { return fs.ModeDir | 0o555 }
func (packDirInfo) ModTime() time.Time { return time.Unix(0, 0).UTC() }
func (packDirInfo) IsDir() bool        { return true }
func (packDirInfo) Sys() any           { return nil }

func materializePack(pack *ts2goPack, root string) (compiler, node, checkout string, err error) {
	targetOS := runtime.GOOS
	if pack.fileExists("compiler/ts2go.exe") {
		targetOS = "windows"
	}
	compilerName, nodeName := "ts2go", "node"
	if targetOS == "windows" {
		compilerName, nodeName = compilerName+".exe", nodeName+".exe"
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", "", "", err
	}
	compiler = filepath.Join(root, compilerName)
	node = filepath.Join(root, nodeName)
	checkout = filepath.Join(root, "root")
	if err := extractPack(pack, "compiler", root, compilerName, true); err != nil {
		return "", "", "", fmt.Errorf("extract compiler: %w", err)
	}
	if err := extractPack(pack, "node", root, nodeName, true); err != nil {
		return "", "", "", fmt.Errorf("extract Node: %w", err)
	}
	if err := extractPack(pack, "root", checkout, "", false); err != nil {
		return "", "", "", fmt.Errorf("extract TypeScript assets: %w", err)
	}
	return compiler, node, checkout, nil
}

func (p *ts2goPack) fileExists(name string) bool { return p.files[name] != nil }

func extractPack(pack *ts2goPack, prefix, dest, only string, single bool) error {
	filtered := make([]string, 0, len(pack.files))
	for name := range pack.files {
		if !strings.HasPrefix(name, prefix+"/") {
			continue
		}
		if single && name != prefix+"/"+only {
			continue
		}
		filtered = append(filtered, name)
	}
	sortStrings(filtered)
	if len(filtered) == 0 {
		return fmt.Errorf("stat %s: file does not exist", prefix)
	}
	for _, name := range filtered {
		rel, err := filepath.Rel(prefix, name)
		if err != nil {
			return err
		}
		target := filepath.Join(dest, rel)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		data, err := fs.ReadFile(pack, name)
		if err != nil {
			return err
		}
		mode := fs.FileMode(0o644)
		if name == "compiler/ts2go" || name == "compiler/ts2go.exe" || name == "node/node" || name == "node/node.exe" {
			mode = 0o755
		}
		if err := os.WriteFile(target, data, mode); err != nil {
			return err
		}
	}
	return nil
}

var _ fs.ReadDirFS = (*ts2goPack)(nil)
