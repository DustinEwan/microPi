//go:build !pig_strip_node_extensions

package subprocess

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/MichaelKinsy/PiG/coding/extension"
	"github.com/MichaelKinsy/PiG/internal/testbudget"
)

// TestTs2goShimPathBuildsASpawningExtension is a build-stage gate for the Spawn
// bridge: it runs the full ts2go build (TS -> generated Go -> linked binary) on
// an extension that imports node:child_process, so a generated reference to
// __ts2goHost_spawn that the host package cannot satisfy fails the build here.
// The compiler-only corpus tests never run the generated-code go build, which is
// how a missing host-side Spawn implementation once slipped through.
//
// TS2GO_PI_SDK_SHIM selects the pisdk shim surface; on this branch the shim is
// not yet wired (it lands with the sibling T3 merge), so the env var is a no-op
// and the ordinary synthesis path builds the fixture. Either way the fixture
// resolves node:child_process to __ts2goHost_spawn, which lib/ts2goext must
// provide for the binary to link.
func TestTs2goShimPathBuildsASpawningExtension(t *testing.T) {
	t.Setenv("TS2GO_PI_SDK_SHIM", "1")
	dir := t.TempDir()
	source := filepath.Join(dir, "spawning-editor.mjs")
	script := `import { spawn } from "node:child_process";
export default function (pi) {
  pi.on("session_start", () => {
    spawn("echo", ["hello"]);
  });
}`
	if err := os.WriteFile(source, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}

	host := NewHost(t.TempDir())
	bridge := NewUIBridge(func() {})
	bridge.SetUIContext(&testUIContext{UIContext: extension.NoopUIContext})
	host.SetUIBridge(bridge)
	t.Cleanup(func() { host.Shutdown("test done") })

	ext, err := host.Load(testbudget.Context(t), ExtConfig{Name: "spawning", Source: source, Enabled: true})
	if err != nil {
		t.Fatalf("ts2go build of a node:child_process extension failed: %v", err)
	}
	if ext == nil {
		t.Fatal("loaded extension is nil")
	}
}
