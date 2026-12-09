package ts2goext

// Unit tests for the corpus-driven node builtin batch: util.isDeepStrictEqual,
// util.stripVTControlCharacters, path.parse, and fs/promises stat/lstat.

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/DustinEwan/ts2go/runtime/tsgo"
)

func TestUtilIsDeepStrictEqual(t *testing.T) {
	cases := []struct {
		name string
		a, b tsgo.Value
		want bool
	}{
		{"equal numbers", tsgo.Number(1), tsgo.Number(1), true},
		{"unequal numbers", tsgo.Number(1), tsgo.Number(2), false},
		{"equal strings", tsgo.String("a"), tsgo.String("a"), true},
		{"unequal strings", tsgo.String("a"), tsgo.String("b"), false},
		{"type mismatch", tsgo.Number(1), tsgo.String("1"), false},
		{"both undefined", tsgo.Undefined, tsgo.Undefined, true},
		{"nan equals nan", tsgo.Number(math.NaN()), tsgo.Number(math.NaN()), true},
	}
	for _, c := range cases {
		got := UtilIsDeepStrictEqual(c.a, c.b)
		if got.Kind() != tsgo.KindBoolean {
			t.Fatalf("%s: expected boolean, got kind %v", c.name, got.Kind())
		}
		if (got.ToNumber() == 1) != c.want {
			t.Fatalf("%s: got %v want %v", c.name, got.ToNumber() == 1, c.want)
		}
	}

	// Nested objects and arrays.
	objA := tsgo.NewObject()
	tsgo.Set(objA, tsgo.String("x"), tsgo.Number(1))
	inner := tsgo.NewObject()
	tsgo.Set(inner, tsgo.String("y"), tsgo.Number(2))
	tsgo.Set(objA, tsgo.String("nested"), inner)
	arrA := tsgo.NewArray(tsgo.Number(1), tsgo.String("a"))

	objB := tsgo.NewObject()
	tsgo.Set(objB, tsgo.String("x"), tsgo.Number(1))
	innerB := tsgo.NewObject()
	tsgo.Set(innerB, tsgo.String("y"), tsgo.Number(2))
	tsgo.Set(objB, tsgo.String("nested"), innerB)
	arrB := tsgo.NewArray(tsgo.Number(1), tsgo.String("a"))

	if !deepStrictEqual(objA, objB, 0) {
		t.Fatal("nested objects should be deep-equal")
	}
	if !deepStrictEqual(arrA, arrB, 0) {
		t.Fatal("equal arrays should be deep-equal")
	}
	arrC := tsgo.NewArray(tsgo.Number(1), tsgo.String("b"))
	if deepStrictEqual(arrA, arrC, 0) {
		t.Fatal("different arrays should not be deep-equal")
	}
	// Key-set mismatch.
	objC := tsgo.NewObject()
	tsgo.Set(objC, tsgo.String("x"), tsgo.Number(1))
	if deepStrictEqual(objA, objC, 0) {
		t.Fatal("objects with different key sets should not be deep-equal")
	}
}

func TestUtilStripVTControlCharacters(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"plain", "plain"},
		{"\x1b[31mred\x1b[0m", "red"},
		{"\x1b[1;32mgreen\x1b[0m", "green"},
		{"no escapes here", "no escapes here"},
		{"\x1b]0;title\x07osc", "osc"},
	}
	for _, c := range cases {
		got := txt(UtilStripVTControlCharacters(tsgo.String(c.in)))
		if got != c.want {
			t.Fatalf("stripVT(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestPathParse(t *testing.T) {
	res := PathParse(tsgo.String("/a/b/c.txt"))
	if got := txt(tsgo.Get(res, tsgo.String("base"))); got != "c.txt" {
		t.Fatalf("base = %q", got)
	}
	if got := txt(tsgo.Get(res, tsgo.String("ext"))); got != ".txt" {
		t.Fatalf("ext = %q", got)
	}
	if got := txt(tsgo.Get(res, tsgo.String("name"))); got != "c" {
		t.Fatalf("name = %q", got)
	}
	if got := txt(tsgo.Get(res, tsgo.String("root"))); got != "/" {
		t.Fatalf("root = %q", got)
	}

	// Relative path with no directory.
	res2 := PathParse(tsgo.String("file.ts"))
	if got := txt(tsgo.Get(res2, tsgo.String("dir"))); got != "" {
		t.Fatalf("rel dir = %q, want empty", got)
	}
	if got := txt(tsgo.Get(res2, tsgo.String("base"))); got != "file.ts" {
		t.Fatalf("rel base = %q", got)
	}
	if got := txt(tsgo.Get(res2, tsgo.String("name"))); got != "file" {
		t.Fatalf("rel name = %q", got)
	}
}

func TestStatLstat(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(file, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	st := Stat(tsgo.String(file))
	isFile := tsgo.Get(st, tsgo.String("isFile"))
	if isFile.Kind() != tsgo.KindFunction {
		t.Fatalf("isFile should be a function, got kind %v", isFile.Kind())
	}
	if !callNative(isFile) {
		t.Fatal("isFile() should be true for a regular file")
	}
	size := tsgo.Get(st, tsgo.String("size"))
	if size.ToNumber() != 5 {
		t.Fatalf("size = %v, want 5", size.ToNumber())
	}

	// Directory stat.
	dirSt := Stat(tsgo.String(dir))
	if !callNative(tsgo.Get(dirSt, tsgo.String("isDirectory"))) {
		t.Fatal("isDirectory() should be true for a directory")
	}

	// Missing path returns undefined.
	if !Stat(tsgo.String(filepath.Join(dir, "nope"))).IsUndefined() {
		t.Fatal("Stat of missing path should be undefined")
	}
}

// callNative invokes a tsgo native function value with no arguments.
func callNative(fn tsgo.Value) bool {
	if fn.Kind() != tsgo.KindFunction {
		return false
	}
	res := tsgo.Call(fn)
	return res.Kind() == tsgo.KindBoolean && res.ToNumber() == 1
}
