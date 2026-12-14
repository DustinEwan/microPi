package ts2goext

import (
	"testing"

	"github.com/DustinEwan/ts2go/runtime/tsgo"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// TestAutocompleteOptionsMatchTheNodeContract pins the fourth getSuggestions
// argument against the node reference: runtime-node/autocomplete.mjs:108 passes
// { signal, force }. A bare boolean was the shipped defect: a provider written
// to the documented contract reads options.force (silently disabled force
// completion) and options.signal.aborted (TypeError). pi-dist ships no .d.ts
// files, so TypeScript cannot catch this and no compiler-stage test can.
func TestAutocompleteOptionsMatchTheNodeContract(t *testing.T) {
	sawForce := make(chan bool, 1)
	sawSignal := make(chan tsgo.Value, 1)
	provider := tsgo.NewObject()
	tsgo.Set(provider, tsgo.String("getSuggestions"), tsgo.Native(func(args ...tsgo.Value) tsgo.Value {
		options := tsgo.Arg(args, 3)
		if options.Kind() != tsgo.KindObject {
			t.Errorf("fourth getSuggestions argument is a %s, want the options object", jsKindName(options))
			return tsgo.Undefined
		}
		force := tsgo.Get(options, tsgo.String("force"))
		if force.Kind() != tsgo.KindBoolean {
			t.Errorf("options.force is a %s, want a boolean", jsKindName(force))
		} else {
			sawForce <- force.ToBoolean()
		}
		sawSignal <- tsgo.Get(options, tsgo.String("signal"))
		return tsgo.Undefined
	}))

	out := jsToAutocompleteProvider(newAutocompleteRequests(sdk.Context{}), provider)
	if out.GetSuggestions == nil {
		t.Fatal("no GetSuggestions callback was wired")
	}
	if _, err := out.GetSuggestions(sdk.Context{}, []string{"@"}, 0, 1, true); err != nil {
		t.Fatalf("GetSuggestions: %v", err)
	}
	if got := <-sawForce; !got {
		t.Error("options.force did not reach the provider as true")
	}
	signal := <-sawSignal
	if signal.Kind() != tsgo.KindObject {
		t.Fatalf("options.signal is a %s, want an object", jsKindName(signal))
	}
	for _, member := range []string{"aborted", "throwIfAborted", "addEventListener", "removeEventListener"} {
		value := tsgo.Get(signal, tsgo.String(member))
		if value.IsUndefined() {
			t.Errorf("options.signal is missing %s, which the node AbortSignal has", member)
		}
	}
	if aborted := tsgo.Get(signal, tsgo.String("aborted")); !aborted.ToBoolean() == false {
		t.Errorf("a live request's signal reports aborted=%v, want false", aborted.ToBoolean())
	}
}

// TestAutocompleteSignalCarriesCancellation pins that the signal is not a
// decorative object: when the request's context is cancelled, aborted flips,
// reason becomes an error and the listeners run, as AbortController.abort does.
func TestAutocompleteSignalCarriesCancellation(t *testing.T) {
	done := make(chan struct{})
	signal := newAbortSignal(done)
	called := false
	tsgo.Call(tsgo.Get(signal.obj, tsgo.String("addEventListener")),
		tsgo.String("abort"), tsgo.Native(func(args ...tsgo.Value) tsgo.Value {
			called = true
			return tsgo.Undefined
		}))
	signal.observe()()
	if signal.aborted || called {
		t.Fatal("a live request's signal fired")
	}

	close(done)
	signal.observe()()
	if !signal.aborted {
		t.Fatal("cancelling the request did not set signal.aborted")
	}
	if !called {
		t.Error("the abort listener did not run")
	}
	if reason := tsgo.Get(signal.obj, tsgo.String("reason")); reason.Kind() != tsgo.KindObject {
		t.Errorf("signal.reason is a %s, want an error object", jsKindName(reason))
	}
	guard := tsgo.Get(signal.obj, tsgo.String("throwIfAborted"))
	if guard.Kind() != tsgo.KindFunction {
		t.Fatalf("throwIfAborted is a %s", jsKindName(guard))
	}
	var threw bool
	tsgo.TryCatch(func() { tsgo.Call(guard) }, func(tsgo.Value) { threw = true })
	if !threw {
		t.Error("throwIfAborted did not throw on an aborted signal")
	}
}

// TestAutocompleteShouldTriggerFileCompletionIsWired pins the fourth member of
// sdk.AutocompleteProvider: the host derives HasFileTrigger from it being
// non-nil and short-circuits the call when it is nil
// (coding/extension/host/subprocess/autocomplete_bridge.go:204), so dropping it
// makes Tab-forced file completion unconditional and silent.
func TestAutocompleteShouldTriggerFileCompletionIsWired(t *testing.T) {
	withTrigger := tsgo.NewObject()
	tsgo.Set(withTrigger, tsgo.String("shouldTriggerFileCompletion"), tsgo.Native(func(args ...tsgo.Value) tsgo.Value {
		return tsgo.Bool(tsgo.Arg(args, 2).ToNumber() > 1)
	}))
	without := tsgo.NewObject()

	wired := jsToAutocompleteProvider(newAutocompleteRequests(sdk.Context{}), withTrigger)
	if wired.ShouldTriggerFileCompletion == nil {
		t.Fatal("shouldTriggerFileCompletion was dropped")
	}
	triggered, err := wired.ShouldTriggerFileCompletion(sdk.Context{}, []string{"@gh "}, 0, 4)
	if err != nil {
		t.Fatalf("shouldTriggerFileCompletion: %v", err)
	}
	if !triggered {
		t.Error("shouldTriggerFileCompletion(col=4) = false, want true")
	}
	// A provider that does not define it must stay nil, or every provider would
	// claim a file trigger.
	if bare := jsToAutocompleteProvider(newAutocompleteRequests(sdk.Context{}), without); bare.ShouldTriggerFileCompletion != nil {
		t.Error("a provider without shouldTriggerFileCompletion claimed one")
	}
}

// TestAutocompleteSuggestionsErrorsAreLoud pins that a malformed provider answer
// is an error rather than a silently emptied editor: an unexpected shape used to
// return (nil, nil) and per-item decode failures used to inject zero values.
func TestAutocompleteSuggestionsErrorsAreLoud(t *testing.T) {
	if _, err := parseSuggestions(tsgo.Number(7)); err == nil {
		t.Error("a number answer returned no error")
	}
	bad := tsgo.NewObject()
	tsgo.Set(bad, tsgo.String("items"), tsgo.Number(1))
	if _, err := parseSuggestions(bad); err == nil {
		t.Error("a non-array items field returned no error")
	}
	// An item that is not an object cannot decode into AutocompleteItem.
	scalar := tsgo.NewObject()
	tsgo.Set(scalar, tsgo.String("items"), stringArray([]string{"not-an-item"}))
	if _, err := parseSuggestions(scalar); err == nil {
		t.Error("an item that does not decode returned no error")
	}
}
