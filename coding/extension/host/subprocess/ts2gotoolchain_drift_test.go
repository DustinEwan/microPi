package subprocess

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The embedded toolchain zips are build artifacts that carry three things the
// ts2go source tree also carries: the TypeScript API bridge, the version pins,
// and the TypeScript runtime. µPi does not read any of them from the source
// tree at run time -- nodeToolchainEnv points TS2GO_TSAPI at the extracted
// archive (ts2gotoolchain.go:43-57), and tsapi.New resolves
// root/tools/tsapi/bridge.js from there (ts2go internal/frontend/tsapi/
// client.go:29-33). So a bridge fix merged into ts2go is inert in µPi until the
// zips are rebuilt, and nothing in the build says so.
//
// These tests compare the packed bytes against the ts2go checkout on disk. They
// deliberately do NOT re-run the packer and compare against its output: that
// would only prove the packer is self-consistent, which is the shape of gate
// that let the last artifact lag go unnoticed.
//
// compiler/ts2go and node/node are not byte-comparable -- the compiler depends
// on build flags, Go version and cross-compilation target, and the Node binary
// is a downloaded upstream artifact. Those get a presence-and-shape check only,
// and that limit is documented in TestToolchainZipCompilerAndNodeArePresent.

const toolchainSkipReason = `ts2go checkout not found, so the toolchain drift gate could not run.

Set TS2GO_SOURCE to the ts2go checkout (the same variable "make ts2go-modules" uses),
or place the checkout as a sibling of this repository.

A skipped gate is not a passing gate: drift between the embedded zips and the
ts2go sources is invisible in this configuration. CI must run this with
TS2GO_SOURCE set, otherwise a merged ts2go fix can ship inert in µPi and no
test will say so.`

// ts2goCheckout resolves the ts2go source tree the zips are packed from.
func ts2goCheckout(t *testing.T) string {
	t.Helper()
	if env := os.Getenv("TS2GO_SOURCE"); env != "" {
		if info, err := os.Stat(env); err != nil || !info.IsDir() {
			t.Fatalf("TS2GO_SOURCE=%s is not a directory: %v", env, err)
		}
		return env
	}
	// Default: a sibling of the repository root, matching Makefile's
	// "TS2GO_SOURCE ?= ../ts2go". Find the root by walking up from the
	// package directory rather than hard-coding a depth.
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		marker := filepath.Join(dir, "coding", "extension", "host", "subprocess", "ts2gotoolchain_internal.go")
		if _, err := os.Stat(marker); err == nil {
			// dir is the repository root here, so the checkout is its sibling.
			candidate := filepath.Join(dir, "..", "ts2go")
			if info, err := os.Stat(candidate); err == nil && info.IsDir() {
				return candidate
			}
			t.Skip(toolchainSkipReason)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Skip(toolchainSkipReason)
		}
		dir = parent
	}
}

// toolchainArchives pairs each embedded archive with the file name it is
// embedded under, so both platforms are checked rather than only the one this
// test happens to run on.
var toolchainArchives = []struct {
	archive  string
	file     string
	platform string
}{
	{"linux toolchain", "ts2go_toolchain.zip", "linux"},
	{"darwin/arm64 toolchain", "ts2go_toolchain_darwin_arm64.zip", "darwin/arm64"},
}

func openToolchainArchive(t *testing.T, file string) *zip.Reader {
	t.Helper()
	var source fs.FS = ts2goToolchainFS
	switch file {
	case "ts2go_toolchain_darwin_arm64.zip":
		source = ts2goToolchainDarwinArmFS
	case "ts2go_toolchain.zip":
		source = ts2goToolchainFS
	default:
		t.Fatalf("unknown toolchain archive %q", file)
	}
	data, err := fs.ReadFile(source, file)
	if err != nil {
		t.Fatalf("read embedded %s: %v", file, err)
	}
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("open embedded %s: %v", file, err)
	}
	return reader
}

func toolchainEntry(t *testing.T, reader *zip.Reader, name string) *zip.File {
	t.Helper()
	for _, file := range reader.File {
		if file.Name == name {
			return file
		}
	}
	t.Fatalf("%s is missing from the archive", name)
	return nil
}

func readToolchainEntry(t *testing.T, reader *zip.Reader, name string) []byte {
	t.Helper()
	file := toolchainEntry(t, reader, name)
	rc, err := file.Open()
	if err != nil {
		t.Fatalf("open %s: %v", name, err)
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return data
}

// TestToolchainZipBridgeMatchesTs2goSource is the gate for the defect class
// that made T32 inert: bridge.js changed in ts2go, the archive kept the old
// copy, and the fix shipped without taking effect.
func TestToolchainZipBridgeMatchesTs2goSource(t *testing.T) {
	checkout := ts2goCheckout(t)
	source, err := os.ReadFile(filepath.Join(checkout, "tools", "tsapi", "bridge.js"))
	if err != nil {
		t.Fatalf("read bridge.js from %s: %v", checkout, err)
	}
	for _, archive := range toolchainArchives {
		t.Run(archive.platform, func(t *testing.T) {
			reader := openToolchainArchive(t, archive.file)
			packed := readToolchainEntry(t, reader, "root/tools/tsapi/bridge.js")
			if bytes.Equal(packed, source) {
				return
			}
			t.Errorf(`%s ships a stale TypeScript API bridge.

  packed  root/tools/tsapi/bridge.js  %d bytes
  source  %s/tools/tsapi/bridge.js    %d bytes

The archive and the ts2go checkout disagree. µPi runs the bridge from the
archive, so every bridge change merged into ts2go is inert in µPi until this
archive is rebuilt. Regenerate it with ts2gopackgen using a pinned Node
matching versions.json, then rebuild µPi (the zips are go:embed-ed).`,
				archive.file, len(packed), checkout, len(source))
		})
	}
}

type toolchainVersions struct {
	TypeScript string `json:"typescript"`
	NodeOracle string `json:"nodeOracle"`
	Go         string `json:"go"`
	ECMAScript string `json:"ecmascriptTarget"`
	SchemaVer  int    `json:"schemaVersion"`
}

// TestToolchainZipVersionsMatchTs2goSource covers the pin file: a stale
// versions.json ships a TypeScript or Node the compiler was not tested against.
func TestToolchainZipVersionsMatchTs2goSource(t *testing.T) {
	checkout := ts2goCheckout(t)
	source, err := os.ReadFile(filepath.Join(checkout, "versions.json"))
	if err != nil {
		t.Fatalf("read versions.json from %s: %v", checkout, err)
	}
	for _, archive := range toolchainArchives {
		t.Run(archive.platform, func(t *testing.T) {
			reader := openToolchainArchive(t, archive.file)
			packed := readToolchainEntry(t, reader, "root/versions.json")
			if !bytes.Equal(packed, source) {
				t.Errorf(`%s ships a stale versions.json.

  packed  root/versions.json  %s
  source  %s/versions.json    %s

Regenerate the archive from the ts2go checkout.`,
					archive.file, strings.TrimSpace(string(packed)), checkout, strings.TrimSpace(string(source)))
			}
		})
	}
}

// TestToolchainZipPinnedNodeMatchesVersions checks the two places a Node pin
// can live inside one archive agree with each other and with the checkout. The
// Node binary itself is not executed here -- extracting and running 127MB to
// read "--version" is not a unit test -- so this asserts the pin, not the
// runtime.
func TestToolchainZipPinnedNodeMatchesVersions(t *testing.T) {
	checkout := ts2goCheckout(t)
	raw, err := os.ReadFile(filepath.Join(checkout, "versions.json"))
	if err != nil {
		t.Fatalf("read versions.json from %s: %v", checkout, err)
	}
	var want toolchainVersions
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatalf("parse %s/versions.json: %v", checkout, err)
	}
	if want.NodeOracle == "" {
		t.Fatalf("%s/versions.json has no nodeOracle pin", checkout)
	}
	for _, archive := range toolchainArchives {
		t.Run(archive.platform, func(t *testing.T) {
			reader := openToolchainArchive(t, archive.file)
			var packed toolchainVersions
			if err := json.Unmarshal(readToolchainEntry(t, reader, "root/versions.json"), &packed); err != nil {
				t.Fatalf("parse packed versions.json: %v", err)
			}
			if packed.NodeOracle != want.NodeOracle {
				t.Errorf("%s pins nodeOracle %q, checkout pins %q", archive.file, packed.NodeOracle, want.NodeOracle)
			}
			if packed.TypeScript != want.TypeScript {
				t.Errorf("%s pins typescript %q, checkout pins %q", archive.file, packed.TypeScript, want.TypeScript)
			}
		})
	}
}

// TestToolchainZipTypeScriptMatchesVersions checks the bundled TypeScript
// runtime is the version the pins claim, rather than whatever was installed
// when the archive was last packed.
func TestToolchainZipTypeScriptMatchesVersions(t *testing.T) {
	checkout := ts2goCheckout(t)
	raw, err := os.ReadFile(filepath.Join(checkout, "versions.json"))
	if err != nil {
		t.Fatalf("read versions.json from %s: %v", checkout, err)
	}
	var want toolchainVersions
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatalf("parse %s/versions.json: %v", checkout, err)
	}
	for _, archive := range toolchainArchives {
		t.Run(archive.platform, func(t *testing.T) {
			reader := openToolchainArchive(t, archive.file)
			var pkg struct {
				Version string `json:"version"`
			}
			data := readToolchainEntry(t, reader, "root/tools/tsapi/node_modules/typescript/package.json")
			if err := json.Unmarshal(data, &pkg); err != nil {
				t.Fatalf("parse packed typescript package.json: %v", err)
			}
			if pkg.Version != want.TypeScript {
				t.Errorf("%s bundles TypeScript %s but versions.json pins %s", archive.file, pkg.Version, want.TypeScript)
			}
		})
	}
}

// TestToolchainZipTypeScriptTreeMatchesCheckout byte-compares the whole
// bundled TypeScript runtime against the checkout. The compiler loads
// typescript.js from the archive, so a mismatch here changes what every
// snapshot is parsed with.
func TestToolchainZipTypeScriptTreeMatchesCheckout(t *testing.T) {
	checkout := ts2goCheckout(t)
	const prefix = "root/tools/tsapi/node_modules/typescript/"
	diskRoot := filepath.Join(checkout, "tools", "tsapi", "node_modules", "typescript")
	if _, err := os.Stat(filepath.Join(diskRoot, "package.json")); err != nil {
		t.Skipf("typescript is not installed under %s; run npm ci in the ts2go checkout so this gate can compare the bundled runtime", diskRoot)
	}
	for _, archive := range toolchainArchives {
		t.Run(archive.platform, func(t *testing.T) {
			reader := openToolchainArchive(t, archive.file)
			checked, mismatched := 0, 0
			for _, file := range reader.File {
				if !strings.HasPrefix(file.Name, prefix) || file.FileInfo().IsDir() {
					continue
				}
				rel := strings.TrimPrefix(file.Name, prefix)
				source, err := os.ReadFile(filepath.Join(diskRoot, filepath.FromSlash(rel)))
				if err != nil {
					if errors.Is(err, os.ErrNotExist) {
						t.Errorf("%s bundles %s, which is not in the ts2go checkout", archive.file, file.Name)
						mismatched++
						continue
					}
					t.Fatalf("%s: %v", file.Name, err)
				}
				packed := readToolchainEntry(t, reader, file.Name)
				checked++
				if !bytes.Equal(packed, source) {
					t.Errorf("%s: bundled %s differs from the ts2go checkout (%d vs %d bytes)", archive.file, rel, len(packed), len(source))
					mismatched++
				}
			}
			if checked == 0 {
				t.Fatalf("%s contains no TypeScript runtime under %s", archive.file, prefix)
			}
			if mismatched > 0 {
				t.Errorf("%s: %d of %d TypeScript files drifted from the checkout", archive.file, mismatched, checked)
			}
		})
	}
}

// TestToolchainZipCompilerAndNodeArePresent is the honest half of the gate.
// compiler/ts2go is built from the ts2go sources but cannot be byte-compared:
// it depends on GOOS/GOARCH, the Go toolchain version and the build flags, and
// ts2gopackgen normalises every zip timestamp to the epoch, so there is no
// mtime signal to fall back on either. node/node is a downloaded upstream
// binary with no local source at all.
//
// What this can catch is an archive that lost one of them, or carries a
// truncated copy -- both of which fail at extraction time in production rather
// than here.
func TestToolchainZipCompilerAndNodeArePresent(t *testing.T) {
	for _, archive := range toolchainArchives {
		t.Run(archive.platform, func(t *testing.T) {
			reader := openToolchainArchive(t, archive.file)
			suffix := ""
			if archive.platform == "windows" {
				suffix = ".exe"
			}
			for _, name := range []string{"compiler/ts2go" + suffix, "node/node" + suffix} {
				file := toolchainEntry(t, reader, name)
				if file.FileInfo().Size() < 1<<20 {
					t.Errorf("%s: %s is only %d bytes, which is too small to be a real binary", archive.file, name, file.FileInfo().Size())
				}
			}
		})
	}
}

// TestToolchainArchiveSelectsHostPlatform pins the host/arch selection, since a
// wrong pick here means shipping the other platform's compiler.
func TestToolchainArchiveSelectsHostPlatform(t *testing.T) {
	pack := toolchainArchiveFS()
	if runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" {
		if _, err := fs.ReadFile(pack, "ts2go_toolchain_darwin_arm64.zip"); err != nil {
			t.Fatalf("darwin/arm64 should select the darwin archive: %v", err)
		}
		return
	}
	if _, err := fs.ReadFile(pack, "ts2go_toolchain.zip"); err != nil {
		t.Fatalf("%s/%s should select the default archive: %v", runtime.GOOS, runtime.GOARCH, err)
	}
}
