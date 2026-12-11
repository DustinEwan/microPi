package subprocess

import (
	"archive/zip"
	"bytes"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The embedded ts2go_modules.zip is a build artifact: it carries the Go host
// ABI (lib/ts2goext), the Pi SDK (extensions/sdk) and the ts2go runtime that a
// generated extension compiles against. Generated extensions resolve
// github.com/MichaelKinsy/PiG/lib/ts2goext from the extracted archive, not from
// this working tree, so a bridge added to lib/ts2goext is inert in µPi until
// the archive is rebuilt -- and the failure surfaces three layers away as a
// ts2go compile error, not as a stale artifact.
//
// The only existing gate is the Makefile target ts2go-modules-drift, which runs
// under `make` and has no Go test behind it, so it does not run in this
// workflow. These tests compare the packed bytes against the sources on disk.
// They deliberately do NOT re-run ts2gomodgen and compare against its output:
// that would only prove the packer is self-consistent, which is the shape of
// gate that let the last artifact lag go unnoticed.
//
// Every source compared here is in-repo (lib/ts2goext, extensions/sdk, and the
// vendored lib/ts2go runtime), so unlike the toolchain drift gate this one
// needs no external checkout and runs in every environment.

// ts2goModulesRegenHint is the command that rebuilds the archive. It uses the
// vendored lib/ts2go as the ts2go source so the regen is hermetic and never
// reads the external ts2go checkout.
const ts2goModulesRegenHint = "regenerate it with: go run ./coding/extension/host/subprocess/internal/ts2gomodgen -ts2go lib/ts2go -out coding/extension/host/subprocess/ts2go_modules.zip -lib lib/ts2go"

func openTs2goModulesZip(t *testing.T) *zip.Reader {
	t.Helper()
	data, err := ts2goModulesFS.ReadFile("ts2go_modules.zip")
	if err != nil {
		t.Fatalf("read embedded ts2go_modules.zip: %v", err)
	}
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("open embedded ts2go_modules.zip: %v", err)
	}
	return reader
}

// readTs2goModulesEntry returns the bytes of a named archive entry, or
// (nil, false) when the entry is absent.
func readTs2goModulesEntry(t *testing.T, reader *zip.Reader, name string) ([]byte, bool) {
	t.Helper()
	for _, file := range reader.File {
		if file.Name != name {
			continue
		}
		rc, err := file.Open()
		if err != nil {
			t.Fatalf("open %s: %v", name, err)
		}
		defer rc.Close()
		data, err := io.ReadAll(rc)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		return data, true
	}
	return nil, false
}

// ts2goModulesRepoRoot walks up from the package directory to the repository
// root, the directory that holds lib/ts2goext and extensions/sdk.
func ts2goModulesRepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if info, err := os.Stat(filepath.Join(dir, "lib", "ts2goext", "ts2goext.go")); err == nil && !info.IsDir() {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not locate the repository root (no lib/ts2goext/ts2goext.go above the package)")
		}
		dir = parent
	}
}

// checkTs2goModulesTree mirrors ts2gomodgen.addTree: it walks diskDir with the
// same include filter and the same .git/node_modules directory skips, and
// asserts every selected file is packed under zipPrefix with identical bytes.
// A file that is on disk but missing or stale in the archive is the drift this
// gate exists to catch. A tree that is not present skips loudly rather than
// passing vacuously.
func checkTs2goModulesTree(t *testing.T, reader *zip.Reader, zipPrefix, diskDir string, include func(string) bool) {
	t.Helper()
	if info, err := os.Stat(diskDir); err != nil || !info.IsDir() {
		t.Skipf("source tree %s is not present, so the ts2go_modules drift gate could not compare it: %v", diskDir, err)
	}
	checked := 0
	err := filepath.WalkDir(diskDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(diskDir, path)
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
		disk, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("read %s: %v", path, err)
			return nil
		}
		packed, ok := readTs2goModulesEntry(t, reader, zipPrefix+rel)
		if !ok {
			t.Errorf("ts2go_modules.zip does not pack %s%s, which is present on disk; the archive is stale. %s", zipPrefix, rel, ts2goModulesRegenHint)
			return nil
		}
		checked++
		if !bytes.Equal(packed, disk) {
			t.Errorf("ts2go_modules.zip ships a stale %s%s (%d packed vs %d on-disk bytes). %s", zipPrefix, rel, len(packed), len(disk), ts2goModulesRegenHint)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", diskDir, err)
	}
	if checked == 0 {
		t.Fatalf("no files under %s matched the include filter; the gate would pass vacuously", diskDir)
	}
	t.Logf("compared %d files under %s against the archive", checked, diskDir)
}

// TestTs2goModulesZipHostABIMatchesSource is the gate for the defect class that
// made T14 inert: a bridge added to lib/ts2goext, the archive kept the old
// copy, and the new function shipped without taking effect.
func TestTs2goModulesZipHostABIMatchesSource(t *testing.T) {
	reader := openTs2goModulesZip(t)
	root := ts2goModulesRepoRoot(t)
	checkTs2goModulesTree(t, reader, "pig/lib/ts2goext/", filepath.Join(root, "lib", "ts2goext"), func(rel string) bool {
		return !strings.Contains(rel, "/") && strings.HasSuffix(rel, ".go") && !strings.HasSuffix(rel, "_test.go")
	})
}

// TestTs2goModulesZipSDKMatchesSource covers the Pi SDK: a generated extension
// compiles against the archived sdk, so a stale copy changes what every
// extension sees. The sdk tree is packed whole (ts2gomodgen's include filter is
// unconditional), so this compares every file, including the .gz copies.
func TestTs2goModulesZipSDKMatchesSource(t *testing.T) {
	reader := openTs2goModulesZip(t)
	root := ts2goModulesRepoRoot(t)
	checkTs2goModulesTree(t, reader, "sdk/", filepath.Join(root, "extensions", "sdk"), func(string) bool { return true })
}

// TestTs2goModulesZipRuntimeMatchesSource covers the ts2go runtime, packed from
// the vendored lib/ts2go tree.
func TestTs2goModulesZipRuntimeMatchesSource(t *testing.T) {
	reader := openTs2goModulesZip(t)
	root := ts2goModulesRepoRoot(t)
	checkTs2goModulesTree(t, reader, "ts2go/runtime/tsgo/", filepath.Join(root, "lib", "ts2go", "runtime", "tsgo"), func(rel string) bool {
		return !strings.HasSuffix(rel, "_test.go") && !strings.HasPrefix(rel, ".") && !strings.HasPrefix(rel, "_")
	})
}
