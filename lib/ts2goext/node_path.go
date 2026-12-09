package ts2goext

// Node builtin host coverage: node:path (T14 batch 1).
//
// The functions below implement the __ts2goHost_path* declarations used by
// the node:path shim modules (lib/ts2goext/pisdk/ts/node_path.ts and the
// builder's __pi_node_path.ts stub). Basename, Join, PathResolve and
// PathIsAbsolute live in ts2goext.go; everything else added here is
// additive.
//
// Semantics follow Node's POSIX path module on POSIX hosts and the Windows
// path module on Windows hosts, which is exactly what Go's filepath package
// models. Known divergences (documented for T13):
//   - PathNormalize uses filepath.Clean, which drops trailing separators
//     that Node's path.normalize preserves.
//   - join/resolve remain two-argument (matching the pre-existing ABI);
//     Node's variadic forms are not covered yet.

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/DustinEwan/ts2go/runtime/tsgo"
)

// PathDirname implements __ts2goHost_pathDirname.
func PathDirname(path tsgo.Value) tsgo.Value {
	return strv(filepath.Dir(txt(path)))
}

// PathExtname implements __ts2goHost_pathExtname.
//
// Node's extname differs from filepath.Ext for hidden files: ".gitignore"
// has no extension in Node but ".gitignore" in Go's view, and ".." is not
// an extension in Node. nodeExtname reproduces the Node behavior.
func PathExtname(path tsgo.Value) tsgo.Value {
	return strv(nodeExtname(txt(path)))
}

// PathNormalize implements __ts2goHost_pathNormalize.
func PathNormalize(path tsgo.Value) tsgo.Value {
	return strv(filepath.Clean(txt(path)))
}

// PathRelative implements __ts2goHost_pathRelative. Relative arguments are
// resolved against the process working directory, matching Node.
func PathRelative(base, path tsgo.Value) tsgo.Value {
	b := resolveForRel(txt(base))
	p := resolveForRel(txt(path))
	rel, err := filepath.Rel(b, p)
	if err != nil {
		return strv("")
	}
	return strv(rel)
}

func resolveForRel(p string) string {
	if p == "" || filepath.IsAbs(p) {
		return p
	}
	wd, err := os.Getwd()
	if err != nil {
		return p
	}
	return filepath.Join(wd, p)
}

// PathSep implements __ts2goHost_pathSep (Node's path.sep).
func PathSep() tsgo.Value {
	return strv(string(filepath.Separator))
}

// PathDelimiter implements __ts2goHost_pathDelimiter (Node's path.delimiter).
func PathDelimiter() tsgo.Value {
	return strv(string(os.PathListSeparator))
}

// PathParse implements __ts2goHost_pathParse (Node's path.parse): split a
// path into { root, dir, base, ext, name }. Mirrors Node's POSIX semantics.
func PathParse(path tsgo.Value) tsgo.Value {
	p := txt(path)
	res := tsgo.NewObject()
	var root, dir, base string
	if p == "" {
		base = ""
	} else if filepath.IsAbs(p) {
		root = string(filepath.Separator)
		dir = filepath.Dir(p)
		base = filepath.Base(p)
		if dir == p {
			// p is the root itself (e.g. "/"); dir collapses to root.
			dir = root
		}
	} else {
		dir = filepath.Dir(p)
		base = filepath.Base(p)
		if dir == "." {
			dir = ""
		}
	}
	ext := nodeExtname(base)
	name := base
	if ext != "" && strings.HasSuffix(name, ext) {
		name = strings.TrimSuffix(name, ext)
	}
	tsgo.Set(res, tsgo.String("root"), strv(root))
	tsgo.Set(res, tsgo.String("dir"), strv(dir))
	tsgo.Set(res, tsgo.String("base"), strv(base))
	tsgo.Set(res, tsgo.String("ext"), strv(ext))
	tsgo.Set(res, tsgo.String("name"), strv(name))
	return res
}

// nodeExtname mirrors Node's path.extname: the extension is the suffix from
// the last dot of the final segment, except that a leading dot (hidden file)
// yields no extension and all-dot segments only yield "." for three or more
// dots. Verified against Node's implementation for the edge cases ".gitignore",
// "..", "...", "a.", "a.js/", ".a.b", "..a".
func nodeExtname(p string) string {
	seg := strings.TrimRight(p, "/\\")
	if i := strings.LastIndexAny(seg, "/\\"); i >= 0 {
		seg = seg[i+1:]
	}
	if seg == "" {
		return ""
	}
	dot := strings.LastIndexByte(seg, '.')
	if dot < 0 {
		return ""
	}
	allDots := true
	for i := 0; i < len(seg); i++ {
		if seg[i] != '.' {
			allDots = false
			break
		}
	}
	if allDots {
		if len(seg) <= 2 {
			return ""
		}
		return "."
	}
	if dot == 0 {
		return ""
	}
	return seg[dot:]
}
