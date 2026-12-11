package subprocess

import (
	"os"
	"testing"

	"github.com/MichaelKinsy/PiG/internal/testenv"
	"golang.org/x/mod/modfile"
)

// repoGoMod parses the repository's own go.mod, located by walking up from the
// test file.
func repoGoMod(t *testing.T) *modfile.File {
	t.Helper()
	root := findModuleRoot(t)
	data, err := os.ReadFile(root + "/go.mod")
	if err != nil {
		t.Fatalf("read repo go.mod: %v", err)
	}
	file, err := modfile.Parse("go.mod", data, nil)
	if err != nil {
		t.Fatalf("repo go.mod does not parse: %v", err)
	}
	return file
}

// TestTs2goModulePinMatchesRepoGoMod is the drift gate that keeps the root
// module and every generated extension module requiring exactly one ts2go
// version: the repo go.mod's require for github.com/DustinEwan/ts2go must
// equal ts2goRuntimeVersion, the version the generated go.mod template
// requires.
//
// The repo go.mod requires github.com/DustinEwan/ts2go at a published tag and
// must carry NO replace for it. A replace would break the generated extension
// modules, which resolve ts2go from the module cache/proxy. Should one ever
// reappear for local development, PIG_TS2GO_DEV_REPLACE=1 acknowledges it so
// the rest of the gate still runs; the default path must stay replace-free.
func TestTs2goModulePinMatchesRepoGoMod(t *testing.T) {
	file := repoGoMod(t)
	for _, r := range file.Replace {
		if r.Old.Path == "github.com/DustinEwan/ts2go" {
			if os.Getenv("PIG_TS2GO_DEV_REPLACE") != "1" {
				t.Fatalf("repo go.mod replaces github.com/DustinEwan/ts2go => %s; the generated extension modules resolve ts2go from the module cache/proxy and must require the tag with no replace (set PIG_TS2GO_DEV_REPLACE=1 only to acknowledge a temporary local dev replace)", r.New.Path)
			}
			t.Logf("ts2go dev replace %q => %q acknowledged via PIG_TS2GO_DEV_REPLACE=1; remove it before committing", r.Old.Path, r.New.Path)
		}
	}
	for _, req := range file.Require {
		if req.Mod.Path == "github.com/DustinEwan/ts2go" {
			if req.Mod.Version != ts2goRuntimeVersion {
				t.Fatalf("repo go.mod requires github.com/DustinEwan/ts2go %s but the generated module requires %s; the root module and the generated module must require one version (bump ts2goRuntimeVersion in ts2go_versions.go to match)", req.Mod.Version, ts2goRuntimeVersion)
			}
			return
		}
	}
	t.Fatal("repo go.mod does not require github.com/DustinEwan/ts2go; ts2goRuntimeVersion may be stale")
}

// TestTs2goSDKPinMatchesRootSDKRequire keeps the generated module's extension
// SDK require equal to the version the root go.mod requires. The root requires
// the SDK at a pseudo-version between releases, which is why internal/testenv
// exists: a test that writes or compares a go.mod requiring the SDK or root
// module must take the version from testenv.RootSDKRequirement, not from a
// literal or from pigversion.PigVersion, or the generated module stops
// `go build` with "updates to go.mod needed".
func TestTs2goSDKPinMatchesRootSDKRequire(t *testing.T) {
	root := findModuleRoot(t)
	want, err := testenv.RootSDKRequirement(root)
	if err != nil {
		t.Fatalf("read root SDK requirement: %v", err)
	}
	if want != ts2goSDKVersion {
		t.Fatalf("root go.mod requires the extension SDK at %s but the generated module requires %s; update ts2goSDKVersion in ts2go_versions.go to match", want, ts2goSDKVersion)
	}
}
