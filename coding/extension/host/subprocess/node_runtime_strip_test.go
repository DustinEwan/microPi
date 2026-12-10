//go:build !pig_strip_node_extensions

package subprocess

import (
	"testing"

	"github.com/MichaelKinsy/PiG/internal/pigstrip"
)

// D92: with node-extensions stripped at runtime, the Node preflight reports
// the strip the way a pig_strip_node_extensions Binary does; unstripped it
// proceeds as before. The packed-Node cell publication this test once also
// covered is removed: TS/JS extension sources compile through ts2go, so no
// build path materializes the embedded Node runtime anymore.
func TestStripNodeExtensionsRuntimeReportsStrip(t *testing.T) {
	want := "The TypeScript and JavaScript extension runtime is stripped from this Piglet (strip.features: node-extensions)"

	undo := pigstrip.Strip(pigstrip.ListFeatures, pigstrip.NodeExtensions)
	_, strippedErr := ensureNodeRuntime(t.Context())
	undo()
	if strippedErr == nil || strippedErr.Error() != want {
		t.Fatalf("stripped Node preflight error = %v, want %q", strippedErr, want)
	}

	// Unstripped: the embedded runtime materializes and the preflight passes.
	if _, err := ensureNodeRuntime(t.Context()); err != nil {
		t.Fatalf("stock Node preflight: %v", err)
	}
}
