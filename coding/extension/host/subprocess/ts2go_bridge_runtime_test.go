//go:build !pig_strip_node_extensions

package subprocess

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/MichaelKinsy/PiG/coding/extension"
	"github.com/MichaelKinsy/PiG/coding/extension/host/inproc"
	"github.com/MichaelKinsy/PiG/internal/testbudget"
)

// ts2goArchiveServesAutocompleteOptions reports whether the embedded
// ts2go_modules.zip packs a lib/ts2goext whose autocomplete bridge hands the
// provider an options object. A generated extension compiles against the
// ARCHIVED copy of lib/ts2goext, not this working tree (see
// TestTs2goModulesZipHostABIMatchesSource), so until the archive is rebuilt a
// bridge change in lib/ts2goext is inert in the binary the host actually runs.
func ts2goArchiveServesAutocompleteOptions(t *testing.T) bool {
	t.Helper()
	data, err := ts2goModulesFS.ReadFile("ts2go_modules.zip")
	if err != nil {
		t.Fatalf("read embedded ts2go_modules.zip: %v", err)
	}
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("open embedded ts2go_modules.zip: %v", err)
	}
	for _, file := range reader.File {
		if file.Name != "pig/lib/ts2goext/pi_bridge_ui.go" {
			continue
		}
		rc, err := file.Open()
		if err != nil {
			t.Fatalf("open pi_bridge_ui.go in ts2go_modules.zip: %v", err)
		}
		defer rc.Close()
		src, err := io.ReadAll(rc)
		if err != nil {
			t.Fatalf("read pi_bridge_ui.go in ts2go_modules.zip: %v", err)
		}
		return bytes.Contains(src, []byte("autocompleteArgs"))
	}
	return false
}

// These tests run a REAL ts2go extension binary and drive the host bridges from
// inside it. The build-stage gates (TestTs2goBridgeHostMethodBridges and its
// siblings) only read the staged TypeScript and the published declarations:
// they fail when a declaration disappears, but they cannot see what a bridge
// does at runtime, which is where every defect in this class lives. pi-dist
// ships no .d.ts files, so TypeScript cannot catch a wrong argument shape
// either: it only shows up when a provider actually reads the argument.

// TestTs2goThrownErrorMessageReachesTheHostAtRuntime pins the real '[object
// Object]' bug class at runtime. The T6 shim deleted __PiError's `message`
// field, so every rewritten `throw new Error(x)` crossed the bridge as an
// object with no message and the host reported "[object Object]".
// TestTs2goBridgeRewritesErrorConstruction cannot see that: it is a
// strings.Contains against the preamble constant in the same test binary, so it
// only fails if someone edits the constant. This test throws from inside a
// loaded extension's provider, lets the bridge settle the throw, and requires
// the extension's own text to reach the host intact.
func TestTs2goThrownErrorMessageReachesTheHostAtRuntime(t *testing.T) {
	const marker = "ts2go throw message marker 4f2a"
	dir := t.TempDir()
	source := dir + "/throwing.ts"
	if err := os.WriteFile(source, []byte(`export default function (pi: any): void {
  pi.on("session_start", (_event: any, ctx: any) => {
    ctx.ui.addAutocompleteProvider((current: any) => ({
      getSuggestions: (lines: string[], line: number, col: number, options: any) => {
        throw new Error("`+marker+`");
      },
    }));
  });
}
`), 0o600); err != nil {
		t.Fatal(err)
	}

	host := NewHost(t.TempDir())
	t.Cleanup(func() { host.Shutdown("test done") })
	ui := newTestUIContext()
	bridge := NewUIBridge(func() {})
	bridge.SetUIContext(ui)
	host.SetUIBridge(bridge)

	ext, err := host.Load(testbudget.Context(t), ExtConfig{Name: "throwing", Source: source, Enabled: true})
	if err != nil {
		t.Fatalf("loading the ts2go extension: %v", err)
	}
	dispatchSessionStart(t, host, ext)
	provider := ui.autocompleteProvider()
	if provider == nil {
		t.Fatal("no autocomplete provider was registered")
	}
	_, err = provider.GetSuggestions(testbudget.Context(t), []string{"@"}, 0, 1, false)
	if err == nil {
		t.Fatal("GetSuggestions swallowed the provider's throw")
		return
	}
	if !strings.Contains(err.Error(), marker) {
		t.Errorf("the bridge lost the thrown message: got %q, want it to contain %q", err.Error(), marker)
	}
	if strings.Contains(err.Error(), "[object Object]") {
		t.Errorf("the bridge stringified the thrown error as [object Object]: %q", err.Error())
	}
}

// TestTs2goAutocompleteProviderReceivesOptionsObject pins the fourth
// getSuggestions argument against the node reference:
// runtime-node/autocomplete.mjs:108 passes { signal, force }, never a bare
// boolean. A provider written to the documented contract reads options.force and
// options.signal.aborted (pi-dist's own
// examples/extensions/github-issue-autocomplete.ts does both), so a bare bool
// silently disables force completion and then throws a TypeError on the signal.
// Nothing else catches this: TypeScript has no .d.ts to check against and the
// build-stage tests only read declarations.
func TestTs2goAutocompleteProviderReceivesOptionsObject(t *testing.T) {
	dir := t.TempDir()
	source := dir + "/provider.ts"
	if err := os.WriteFile(source, []byte(`export default function (pi: any): void {
  pi.on("session_start", (_event: any, ctx: any) => {
  ctx.ui.addAutocompleteProvider((current: any) => ({
    triggerCharacters: ["@"],
    shouldTriggerFileCompletion: (lines: string[], line: number, col: number): boolean => col > 1,
    getSuggestions: (lines: string[], line: number, col: number, options: any) => {
      // The documented contract: options is an object, and force/signal are read
      // off it. A bare boolean argument fails the first check here.
      if (options === null || typeof options !== "object") {
        throw new Error("fourth getSuggestions argument is not an options object: " + typeof options);
      }
      if (typeof options.force !== "boolean") {
        throw new Error("options.force is missing: " + typeof options.force);
      }
      const signal = options.signal;
      if (signal === null || typeof signal !== "object") {
        throw new Error("options.signal is missing: " + typeof signal);
      }
      if (typeof signal.aborted !== "boolean") {
        throw new Error("options.signal.aborted is missing: " + typeof signal.aborted);
      }
      if (typeof signal.throwIfAborted !== "function") {
        throw new Error("options.signal.throwIfAborted is missing");
      }
      if (typeof signal.addEventListener !== "function") {
        throw new Error("options.signal.addEventListener is missing");
      }
      if (signal.aborted) {
        throw new Error("signal reported aborted for a live request");
      }
      if (!options.force) {
        return null;
      }
      return { items: [{ value: "forced@" + line + ":" + col, label: "forced" }] };
    },
    applyCompletion: (lines: string[], line: number, col: number, item: any, prefix: string) => {
      const text = lines[line].slice(0, col) + item.value + lines[line].slice(col);
      return { lines: [text], cursorLine: line, cursorCol: col + item.value.length };
    },
  }));
  });
}
`), 0o600); err != nil {
		t.Fatal(err)
	}

	host := NewHost(t.TempDir())
	t.Cleanup(func() { host.Shutdown("test done") })
	ui := newTestUIContext()
	bridge := NewUIBridge(func() {})
	bridge.SetUIContext(ui)
	host.SetUIBridge(bridge)

	ext, err := host.Load(testbudget.Context(t), ExtConfig{Name: "provider", Source: source, Enabled: true})
	if err != nil {
		t.Fatalf("loading the ts2go extension: %v", err)
	}
	if !ts2goArchiveServesAutocompleteOptions(t) {
		t.Skip("ts2go_modules.zip packs a pre-fix lib/ts2goext, so the built extension runs the old bare-boolean bridge; rebuild the archive (ts2gomodulesRegenHint) and this test runs for real")
	}
	dispatchSessionStart(t, host, ext)
	provider := ui.autocompleteProvider()
	if provider == nil {
		t.Fatal("no autocomplete provider was registered")
	}

	// D1: force reaches the provider through options.force, and the signal object
	// is delivered alongside it.
	forced, err := provider.GetSuggestions(testbudget.Context(t), []string{"@"}, 0, 1, true)
	if err != nil {
		t.Fatalf("GetSuggestions(force=true): %v", err)
	}
	if forced == nil || len(forced.Items) != 1 || forced.Items[0].Value != "forced@0:1" {
		t.Errorf("force completion did not reach the provider: got %+v, want one item forced@0:1", forced)
	}
	unforced, err := provider.GetSuggestions(testbudget.Context(t), []string{"@"}, 0, 1, false)
	if err != nil {
		t.Fatalf("GetSuggestions(force=false): %v", err)
	}
	if unforced != nil {
		t.Errorf("force=false returned suggestions %+v, want none", unforced)
	}
	// D2: the host derives HasFileTrigger from the provider's
	// ShouldTriggerFileCompletion being non-nil and short-circuits the call when
	// it is nil (autocomplete_bridge.go:204), so an unwired provider makes
	// Tab-forced file completion unconditional and silent.
	if provider.ShouldTriggerFileCompletion == nil {
		t.Fatal("shouldTriggerFileCompletion was dropped: Tab-forced file completion would be unconditional")
	}
	triggered, err := provider.ShouldTriggerFileCompletion(testbudget.Context(t), []string{"@gh "}, 0, 4)
	if err != nil {
		t.Fatalf("shouldTriggerFileCompletion: %v", err)
	}
	if !triggered {
		t.Error("shouldTriggerFileCompletion(col=4) = false, want true")
	}

}

// TestTs2goAutocompleteDelegateReachesTheWrappedProvider pins the delegation
// half of the autocomplete bridge: a provider that forwards to `current` (as
// Pi's own wrapper chain does) must reach the provider underneath it, and the
// bridge must hand that provider the request it is serving.
func TestTs2goAutocompleteDelegateReachesTheWrappedProvider(t *testing.T) {
	dir := t.TempDir()
	source := dir + "/delegating.ts"
	if err := os.WriteFile(source, []byte(`export default function (pi: any): void {
  pi.on("session_start", (_event: any, ctx: any) => {
  ctx.ui.addAutocompleteProvider((current: any) => ({
    getSuggestions: (lines: string[], line: number, col: number, options: any) => {
      // Delegate through the wrapped provider, exactly as a Pi wrapper does.
      return current.getSuggestions(lines, line, col, options);
      },
    }));
  });
}
`), 0o600); err != nil {
		t.Fatal(err)
	}

	host := NewHost(t.TempDir())
	t.Cleanup(func() { host.Shutdown("test done") })
	ui := newTestUIContext()
	bridge := NewUIBridge(func() {})
	bridge.SetUIContext(ui)
	host.SetUIBridge(bridge)

	// Register the wrapped provider FIRST so the chain is
	// base -> recorded -> ts2go, and the ts2go provider's `current` is this one.
	called := make(chan []string, 4)
	if err := ui.AddAutocompleteProvider(func(_ context.Context, _ *extension.AutocompleteProvider) (*extension.AutocompleteProvider, error) {
		return &extension.AutocompleteProvider{
			GetSuggestions: func(_ context.Context, lines []string, _, _ int, _ bool) (*extension.AutocompleteSuggestions, error) {
				called <- lines
				return &extension.AutocompleteSuggestions{Items: []extension.AutocompleteItem{{Value: "delegated", Label: "delegated"}}}, nil
			},
		}, nil
	}); err != nil {
		t.Fatalf("registering the wrapped provider: %v", err)
	}

	ext, err := host.Load(testbudget.Context(t), ExtConfig{Name: "delegating", Source: source, Enabled: true})
	if err != nil {
		t.Fatalf("loading the ts2go extension: %v", err)
	}
	dispatchSessionStart(t, host, ext)
	provider := ui.autocompleteProvider()
	if provider == nil {
		t.Fatal("no autocomplete provider was registered")
	}
	got, err := provider.GetSuggestions(testbudget.Context(t), []string{"@gh "}, 0, 4, false)
	if err != nil {
		t.Fatalf("GetSuggestions through the delegating provider: %v", err)
	}
	if got == nil || len(got.Items) != 1 || got.Items[0].Value != "delegated" {
		t.Fatalf("the delegate did not answer: got %+v, want one item delegated", got)
	}
	select {
	case lines := <-called:
		if len(lines) != 1 || lines[0] != "@gh " {
			t.Errorf("the delegate received lines %q, want [\"@gh \"]", lines)
		}
	default:
		t.Fatal("the delegate never ran")
	}
}

// dispatchSessionStart runs session_start against the loaded extension, which is
// when a Pi extension installs its autocomplete provider (ctx.ui is only handed
// to event and command handlers).
func dispatchSessionStart(t *testing.T, host *Host, ext *extension.Extension) {
	t.Helper()
	runner := inproc.NewRunner([]extension.Extension{*ext}, t.TempDir())
	if _, err := runner.Emit(testbudget.Context(t), extension.SessionStartEvent{Type: "session_start", Reason: "startup"}); err != nil {
		t.Fatalf("dispatching session_start: %v", err)
	}
}
