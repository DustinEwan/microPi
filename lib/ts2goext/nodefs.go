// Node filesystem host bridges for the ts2go-generated Pi extensions. These
// implement the __ts2goHost_* declarations surfaced by the node:fs shim in
// builder_ts2go_pi.go. Option arguments are passed through as raw values and
// interpreted here so the TypeScript shim stays a thin wrapper.
package ts2goext

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/DustinEwan/ts2go/runtime/tsgo"
)

// optBool extracts a boolean from a node-style options argument, which may be
// undefined, a bare boolean, or an object carrying the named field.
func optBool(opts tsgo.Value, key string) bool {
	if opts.IsUndefined() || opts.IsNull() {
		return false
	}
	if opts.Kind() == tsgo.KindObject {
		return tsgo.Get(opts, tsgo.String(key)).ToBoolean()
	}
	return opts.ToBoolean()
}

// AppendFileSync implements __ts2goHost_appendFileSync.
func AppendFileSync(path, content tsgo.Value) tsgo.Value {
	f, err := os.OpenFile(txt(path), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return tsgo.Undefined
	}
	defer func() { _ = f.Close() }()
	_, _ = f.WriteString(txt(content))
	return tsgo.Undefined
}

// MkdirSync implements __ts2goHost_mkdirSync.
func MkdirSync(path, opts tsgo.Value) tsgo.Value {
	if optBool(opts, "recursive") {
		_ = os.MkdirAll(txt(path), 0o755)
	} else {
		_ = os.Mkdir(txt(path), 0o755)
	}
	return tsgo.Undefined
}

// ReaddirSync implements __ts2goHost_readdirSync. With { withFileTypes: true }
// it returns an array of Dirent objects carrying the same predicate methods as
// node:fs (name/isFile/isDirectory/...); otherwise it returns a JSON array of
// entry names, matching the historical string[] contract.
func ReaddirSync(path, opts tsgo.Value) tsgo.Value {
	entries, err := os.ReadDir(txt(path))
	if err != nil {
		return strv("[]")
	}
	if optBool(opts, "withFileTypes") {
		dirents := make([]tsgo.Value, 0, len(entries))
		for _, entry := range entries {
			dirents = append(dirents, direntValue(entry))
		}
		return tsgo.NewArray(dirents...)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	out, err := json.Marshal(names)
	if err != nil {
		return strv("[]")
	}
	return strv(string(out))
}

// direntValue builds a Dirent-shaped object for a directory entry so TS code
// can call entry.name / entry.isFile() / entry.isDirectory() / ... exactly as
// against node:fs withFileTypes results. Predicates mirror the os.DirEntry
// mode bits; the type-only Dirent interface in the node:fs shim gives them types.
func direntValue(entry os.DirEntry) tsgo.Value {
	mode := entry.Type()
	pred := func(test func(fs.FileMode) bool) tsgo.Value {
		return tsgo.Native(func(args ...tsgo.Value) tsgo.Value { return boolv(test(mode)) })
	}
	res := tsgo.NewObject()
	tsgo.Set(res, tsgo.String("name"), strv(entry.Name()))
	tsgo.Set(res, tsgo.String("isFile"), pred(func(m fs.FileMode) bool { return m.IsRegular() }))
	tsgo.Set(res, tsgo.String("isDirectory"), pred(func(m fs.FileMode) bool { return m.IsDir() }))
	tsgo.Set(res, tsgo.String("isSymbolicLink"), pred(func(m fs.FileMode) bool { return m&fs.ModeSymlink != 0 }))
	tsgo.Set(res, tsgo.String("isFIFO"), pred(func(m fs.FileMode) bool { return m&fs.ModeNamedPipe != 0 }))
	tsgo.Set(res, tsgo.String("isSocket"), pred(func(m fs.FileMode) bool { return m&fs.ModeSocket != 0 }))
	tsgo.Set(res, tsgo.String("isCharacterDevice"), pred(func(m fs.FileMode) bool { return m&fs.ModeCharDevice != 0 }))
	tsgo.Set(res, tsgo.String("isBlockDevice"), pred(func(m fs.FileMode) bool { return m&fs.ModeDevice != 0 }))
	return res
}

// CloseSync implements __ts2goHost_closeSync. The ts2go fs bridges address
// files by path rather than by descriptor (there is no openSync), so no
// descriptor is held open; this no-op keeps fd-closing extensions loadable.
func CloseSync(fd tsgo.Value) tsgo.Value {
	return tsgo.Undefined
}

// RmSync implements __ts2goHost_rmSync.
func RmSync(path, opts tsgo.Value) tsgo.Value {
	if optBool(opts, "recursive") {
		_ = os.RemoveAll(txt(path))
	} else {
		_ = os.Remove(txt(path))
	}
	return tsgo.Undefined
}

// RmdirSync implements __ts2goHost_rmdirSync. Node's rmdirSync removes a
// directory; with { recursive: true } it removes the directory tree. We map it
// onto the same remove logic as rmSync.
func RmdirSync(path, opts tsgo.Value) tsgo.Value {
	if optBool(opts, "recursive") {
		_ = os.RemoveAll(txt(path))
	} else {
		_ = os.Remove(txt(path))
	}
	return tsgo.Undefined
}

// UnlinkSync implements __ts2goHost_unlinkSync.
func UnlinkSync(path tsgo.Value) tsgo.Value {
	_ = os.Remove(txt(path))
	return tsgo.Undefined
}

// CopyFileSync implements __ts2goHost_copyFileSync.
func CopyFileSync(src, dest tsgo.Value) tsgo.Value {
	data, err := os.ReadFile(txt(src))
	if err != nil {
		return tsgo.Undefined
	}
	_ = os.WriteFile(txt(dest), data, 0o644)
	return tsgo.Undefined
}

// AccessSync implements __ts2goHost_accessSync.
func AccessSync(path tsgo.Value) tsgo.Value {
	_, _ = os.Stat(txt(path))
	return tsgo.Undefined
}

// RealpathSync implements __ts2goHost_realpathSync.
func RealpathSync(path tsgo.Value) tsgo.Value {
	resolved, err := filepath.EvalSymlinks(txt(path))
	if err != nil {
		return strv("")
	}
	return strv(resolved)
}

// ChmodSync implements __ts2goHost_chmodSync.
func ChmodSync(path, mode tsgo.Value) tsgo.Value {
	_ = os.Chmod(txt(path), fs.FileMode(uint32(mode.ToNumber())))
	return tsgo.Undefined
}

// RenameSync implements __ts2goHost_renameSync.
func RenameSync(oldPath, newPath tsgo.Value) tsgo.Value {
	_ = os.Rename(txt(oldPath), txt(newPath))
	return tsgo.Undefined
}

// MkdtempSync implements __ts2goHost_mkdtempSync.
func MkdtempSync(prefix tsgo.Value) tsgo.Value {
	p := txt(prefix)
	tmp, err := os.MkdirTemp(filepath.Dir(p), filepath.Base(p))
	if err != nil {
		return strv("")
	}
	return strv(tmp)
}

// Stat implements __ts2goHost_stat (fs/promises.stat): stat a path and return
// a Stats object. Fake-async: the work is synchronous, so `await` on the
// result passes the Stats value straight through.
func Stat(path tsgo.Value) tsgo.Value {
	info, err := os.Stat(txt(path))
	if err != nil {
		return tsgo.Undefined
	}
	return nodeStatsValue(info)
}

// StatSync implements __ts2goHost_statSync (fs.statSync): stat a path and
// return a node-compatible Stats object. Sync callers (extensions walking
// directories) read st.isDirectory()/st.size/st.mtimeMs off the result.
func StatSync(path tsgo.Value) tsgo.Value {
	info, err := os.Stat(txt(path))
	if err != nil {
		return tsgo.Undefined
	}
	return nodeStatsValue(info)
}

// Lstat implements __ts2goHost_lstat (fs/promises.lstat): like Stat but does
// not follow symlinks.
func Lstat(path tsgo.Value) tsgo.Value {
	info, err := os.Lstat(txt(path))
	if err != nil {
		return tsgo.Undefined
	}
	return nodeStatsValue(info)
}

// nodeStatsValue builds the object returned by stat/lstat/fstat. Method
// members are native closures over the captured FileInfo; numeric members use
// mtime as an approximation for atime/birthtime (not tracked by os.FileInfo).
func nodeStatsValue(info os.FileInfo) tsgo.Value {
	res := tsgo.NewObject()
	mode := info.Mode()
	mtimeMs := float64(info.ModTime().UnixNano()) / 1e6
	tsgo.Set(res, tsgo.String("isFile"), tsgo.Native(func(args ...tsgo.Value) tsgo.Value { return boolv(mode.IsRegular()) }))
	tsgo.Set(res, tsgo.String("isDirectory"), tsgo.Native(func(args ...tsgo.Value) tsgo.Value { return boolv(info.IsDir()) }))
	tsgo.Set(res, tsgo.String("isBlockDevice"), tsgo.Native(func(args ...tsgo.Value) tsgo.Value { return boolv(mode&os.ModeDevice != 0) }))
	tsgo.Set(res, tsgo.String("isCharacterDevice"), tsgo.Native(func(args ...tsgo.Value) tsgo.Value { return boolv(false) }))
	tsgo.Set(res, tsgo.String("isSymbolicLink"), tsgo.Native(func(args ...tsgo.Value) tsgo.Value { return boolv(mode&os.ModeSymlink != 0) }))
	tsgo.Set(res, tsgo.String("isFIFO"), tsgo.Native(func(args ...tsgo.Value) tsgo.Value { return boolv(mode&os.ModeNamedPipe != 0) }))
	tsgo.Set(res, tsgo.String("isSocket"), tsgo.Native(func(args ...tsgo.Value) tsgo.Value { return boolv(false) }))
	tsgo.Set(res, tsgo.String("size"), tsgo.Number(float64(info.Size())))
	tsgo.Set(res, tsgo.String("mtimeMs"), tsgo.Number(mtimeMs))
	tsgo.Set(res, tsgo.String("atimeMs"), tsgo.Number(mtimeMs))
	tsgo.Set(res, tsgo.String("birthtimeMs"), tsgo.Number(mtimeMs))
	tsgo.Set(res, tsgo.String("mode"), tsgo.Number(float64(mode.Perm())))
	return res
}
