// Host bridges for the Pi UI members the ts2go shim had to leave unsupported:
// ctx.ui.setEditorComponent and ctx.ui.addAutocompleteProvider. Both wrap a
// JavaScript factory into the extensions/sdk factory type the host UI drives,
// so the host's editor session and autocomplete chain call into the generated
// extension the same way they call a Go extension's factories.
//
// JavaScript methods may return promises. The bridge settles them before it
// answers the host: microtasks and timer turns drain until the promise
// settles, as DispatchTool already does for a tool callback that awaits I/O.
package ts2goext

import (
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/DustinEwan/ts2go/runtime/tsgo"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// --- promise settling ---

// callJSSettled calls fn with args and returns its value. A promise result is
// settled by draining microtasks and timer turns; a rejection becomes an
// error. A synchronous throw becomes an error too.
func callJSSettled(fn tsgo.Value, args ...tsgo.Value) (tsgo.Value, error) {
	return callJSSettledObserved(fn, nil, args...)
}

// callJSSettledObserved is callJSSettled with a callback run at every drain
// turn while a JavaScript callback is still pending. observe runs on the
// goroutine that owns this runtime, which is the only place a Go caller can act
// on a pending callback: tsgo has no lock discipline for concurrent entry, so a
// watcher goroutine mutating JavaScript state would be a data race. The
// autocomplete bridge uses it to notice that its request was cancelled and to
// flip the provider's AbortSignal.
func callJSSettledObserved(fn tsgo.Value, observe func(), args ...tsgo.Value) (tsgo.Value, error) {
	var (
		result   tsgo.Value
		throwMsg string
		threw    bool
	)
	tsgo.TryCatch(func() {
		result = tsgo.Call(fn, args...)
	}, func(v tsgo.Value) {
		threw = true
		throwMsg = jsErrorMessage(v)
	})
	if threw {
		return tsgo.Undefined, errors.New(throwMsg)
	}
	if result.Kind() != tsgo.KindObject {
		return result, nil
	}
	thenVal := tsgo.Get(result, tsgo.String("then"))
	if thenVal.Kind() != tsgo.KindFunction {
		return result, nil
	}
	var (
		settled bool
		ok      bool
		value   tsgo.Value
		message string
	)
	onFulfilled := tsgo.Native(func(args ...tsgo.Value) tsgo.Value {
		settled, ok, value = true, true, tsgo.Arg(args, 0)
		return tsgo.Undefined
	})
	onRejected := tsgo.Native(func(args ...tsgo.Value) tsgo.Value {
		settled, ok, message = true, false, jsErrorMessage(tsgo.Arg(args, 0))
		return tsgo.Undefined
	})
	tsgo.CallValueOn(thenVal, result, onFulfilled, onRejected)
	for !settled {
		if observe != nil {
			observe()
		}
		tsgo.RunMicrotasks()
		if settled {
			break
		}
		if tsgo.DrainTimerTurns(-1) == 0 {
			// Nothing left on this runtime thread can settle the promise.
			break
		}
		tsgo.RunMicrotasks()
	}
	if !settled {
		return tsgo.Undefined, errors.New("javascript callback did not settle")
	}
	if !ok {
		return tsgo.Undefined, errors.New(message)
	}
	return value, nil
}

func jsErrorMessage(v tsgo.Value) string {
	if v.Kind() == tsgo.KindObject {
		if msg := tsgo.Get(v, tsgo.String("message")); msg.Kind() == tsgo.KindString {
			return txt(msg)
		}
	}
	return txt(v)
}

// --- editor component ---

// SetEditorComponent implements __ts2goHost_setEditorComponent: install the
// JavaScript factory's editor in place of the host's, as Pi's
// ctx.ui.setEditorComponent does.
func SetEditorComponent(factory tsgo.Value) tsgo.Value {
	c, ok := currentContext()
	if !ok {
		tsgo.Throw(tsgo.Error(notInitializedError))
		return tsgo.Undefined
	}
	if factory.Kind() != tsgo.KindFunction {
		tsgo.Throw(tsgo.Error("setEditorComponent requires a function"))
		return tsgo.Undefined
	}
	if err := c.SetEditorComponent(func(base *sdk.Editor) sdk.EditorComponent {
		return &jsEditorComponent{obj: tsgo.Call(factory, wrapEditorBase(base)), base: base}
	}); err != nil {
		tsgo.Throw(tsgo.Error(err.Error()))
	}
	return tsgo.Undefined
}

// wrapEditorBase is the JavaScript base editor the factory receives: each
// member runs the matching host editor operation, as Pi's CustomEditor base
// does.
func wrapEditorBase(base *sdk.Editor) tsgo.Value {
	obj := tsgo.NewObject()
	tsgo.Set(obj, tsgo.String("render"), tsgo.Native(func(args ...tsgo.Value) tsgo.Value {
		width := int(num(tsgo.Arg(args, 0)))
		lines, err := base.Render(width)
		if err != nil {
			tsgo.Throw(tsgo.Error(err.Error()))
		}
		return stringArray(lines)
	}))
	tsgo.Set(obj, tsgo.String("handleInput"), tsgo.Native(func(args ...tsgo.Value) tsgo.Value {
		if err := base.HandleInput(txt(tsgo.Arg(args, 0))); err != nil {
			tsgo.Throw(tsgo.Error(err.Error()))
		}
		return tsgo.Undefined
	}))
	tsgo.Set(obj, tsgo.String("handleMouse"), tsgo.Native(func(args ...tsgo.Value) tsgo.Value {
		var event sdk.EditorMouseEvent
		if data, err := json.Marshal(jsToAny(tsgo.Arg(args, 0))); err == nil {
			_ = json.Unmarshal(data, &event)
		}
		if err := base.HandleMouse(event); err != nil {
			tsgo.Throw(tsgo.Error(err.Error()))
		}
		return tsgo.Undefined
	}))
	tsgo.Set(obj, tsgo.String("getText"), tsgo.Native(func(args ...tsgo.Value) tsgo.Value {
		text, err := base.GetText()
		if err != nil {
			tsgo.Throw(tsgo.Error(err.Error()))
		}
		return strv(text)
	}))
	tsgo.Set(obj, tsgo.String("setText"), tsgo.Native(func(args ...tsgo.Value) tsgo.Value {
		if err := base.SetText(txt(tsgo.Arg(args, 0))); err != nil {
			tsgo.Throw(tsgo.Error(err.Error()))
		}
		return tsgo.Undefined
	}))
	tsgo.Set(obj, tsgo.String("insertTextAtCursor"), tsgo.Native(func(args ...tsgo.Value) tsgo.Value {
		if err := base.InsertTextAtCursor(txt(tsgo.Arg(args, 0))); err != nil {
			tsgo.Throw(tsgo.Error(err.Error()))
		}
		return tsgo.Undefined
	}))
	tsgo.Set(obj, tsgo.String("addToHistory"), tsgo.Native(func(args ...tsgo.Value) tsgo.Value {
		if err := base.AddToHistory(txt(tsgo.Arg(args, 0))); err != nil {
			tsgo.Throw(tsgo.Error(err.Error()))
		}
		return tsgo.Undefined
	}))
	tsgo.Set(obj, tsgo.String("invalidate"), tsgo.Native(func(args ...tsgo.Value) tsgo.Value {
		if err := base.Invalidate(); err != nil {
			tsgo.Throw(tsgo.Error(err.Error()))
		}
		return tsgo.Undefined
	}))
	return obj
}

// jsEditorComponent adapts a JavaScript editor object to [sdk.EditorComponent].
// A member the object does not define falls back to the host editor, as Pi's
// CustomEditor delegates the members it does not override.
type jsEditorComponent struct {
	obj  tsgo.Value
	base *sdk.Editor
}

func (c *jsEditorComponent) member(name string) (tsgo.Value, bool) {
	fn := tsgo.Get(c.obj, tsgo.String(name))
	return fn, fn.Kind() == tsgo.KindFunction
}

func (c *jsEditorComponent) callMember(name string, args ...tsgo.Value) (tsgo.Value, bool) {
	fn, ok := c.member(name)
	if !ok {
		return tsgo.Undefined, false
	}
	var (
		result   tsgo.Value
		throwMsg string
		threw    bool
	)
	tsgo.TryCatch(func() {
		result = tsgo.Call(fn, args...)
	}, func(v tsgo.Value) {
		threw, throwMsg = true, jsErrorMessage(v)
	})
	if threw {
		tsgo.Throw(tsgo.Error(throwMsg))
	}
	return result, true
}

func (c *jsEditorComponent) HandleInput(data string) error {
	if _, ok := c.callMember("handleInput", strv(data)); ok {
		return nil
	}
	return c.base.HandleInput(data)
}

func (c *jsEditorComponent) HandleMouse(event sdk.EditorMouseEvent) error {
	data, err := json.Marshal(event)
	if err != nil {
		return err
	}
	var eventValue tsgo.Value
	if json.Unmarshal(data, &eventValue) != nil {
		eventValue = tsgo.Undefined
	}
	if _, ok := c.callMember("handleMouse", eventValue); ok {
		return nil
	}
	return c.base.HandleMouse(event)
}

func (c *jsEditorComponent) Render(width int) ([]string, error) {
	result, ok := c.callMember("render", tsgo.Number(float64(width)))
	if !ok {
		return c.base.Render(width)
	}
	return jsToStringSlice(result), nil
}

func (c *jsEditorComponent) SetText(text string) error {
	if _, ok := c.callMember("setText", strv(text)); ok {
		return nil
	}
	return c.base.SetText(text)
}

func (c *jsEditorComponent) InsertTextAtCursor(text string) error {
	if _, ok := c.callMember("insertTextAtCursor", strv(text)); ok {
		return nil
	}
	return c.base.InsertTextAtCursor(text)
}

func (c *jsEditorComponent) AddToHistory(entry string) error {
	if _, ok := c.callMember("addToHistory", strv(entry)); ok {
		return nil
	}
	return c.base.AddToHistory(entry)
}

// SetAutocompleteProvider makes the component an [sdk.EditorAutocompleteSink]:
// the host-rebuilt chain reaches the JavaScript object's setter, as Pi's
// setupAutocompleteProvider does. The provider is presented as a JavaScript
// object whose members call the host through the same bridge the factory's
// `current` uses.
func (c *jsEditorComponent) SetAutocompleteProvider(ctx sdk.Context, provider *sdk.AutocompleteProvider) error {
	setter, ok := c.member("setAutocompleteProvider")
	if !ok {
		return nil
	}
	proxy := tsgo.NewObject()
	tsgo.Set(proxy, tsgo.String("triggerCharacters"), stringArray(provider.TriggerCharacters))
	tsgo.Set(proxy, tsgo.String("getSuggestions"), tsgo.Native(func(args ...tsgo.Value) tsgo.Value {
		lines, line, col, force := suggestArgs(args)
		suggestions, err := provider.GetSuggestions(ctx, lines, line, col, force)
		if err != nil {
			tsgo.Throw(tsgo.Error(err.Error()))
		}
		return suggestionsToJS(suggestions)
	}))
	tsgo.Set(proxy, tsgo.String("applyCompletion"), tsgo.Native(func(args ...tsgo.Value) tsgo.Value {
		lines, line, col, item, prefix := completionArgs(args)
		completion, err := provider.ApplyCompletion(ctx, lines, line, col, item, prefix)
		if err != nil {
			tsgo.Throw(tsgo.Error(err.Error()))
		}
		return completionToJS(completion)
	}))
	var (
		throwMsg string
		threw    bool
	)
	// The setter's JS calls pi.ctx.ui.notify, which lowers to ts2goext.Notify and
	// reads the bridge's active-context global. The host-rebuilt chain arrives on
	// the autocomplete.sync request path, which does not set that global, so bind
	// it to this editor's context for the duration of the setter call (and restore).
	prevCtx, prevSet := currentContext()
	setActive(ctx)
	tsgo.TryCatch(func() {
		tsgo.CallValueOn(setter, c.obj, proxy)
	}, func(v tsgo.Value) {
		threw, throwMsg = true, jsErrorMessage(v)
	})
	if prevSet {
		setActive(prevCtx)
	} else {
		clearActive()
	}
	if threw {
		return errors.New(throwMsg)
	}
	return nil
}

// --- value helpers ---

func stringArray(values []string) tsgo.Value {
	out := make([]tsgo.Value, len(values))
	for i, v := range values {
		out[i] = strv(v)
	}
	return tsgo.ArrayFromValues(out)
}

func jsToStringSlice(v tsgo.Value) []string {
	arr := v.Array()
	if arr == nil {
		return nil
	}
	out := make([]string, 0, arr.Len())
	for i := 0; i < arr.Len(); i++ {
		out = append(out, txt(arr.Get(i)))
	}
	return out
}

// jsToAny converts a JavaScript value into a Go value through JSON, for the
// few bridges that hand a JavaScript object to a Go struct.
func jsToAny(v tsgo.Value) any {
	switch v.Kind() {
	case tsgo.KindNull, tsgo.KindUndefined:
		return nil
	case tsgo.KindString:
		return txt(v)
	case tsgo.KindNumber:
		return num(v)
	case tsgo.KindBoolean:
		return v.ToBoolean()
	case tsgo.KindArray:
		arr := v.Array()
		out := make([]any, 0, arr.Len())
		for i := 0; i < arr.Len(); i++ {
			out = append(out, jsToAny(arr.Get(i)))
		}
		return out
	case tsgo.KindObject:
		obj := v.Object()
		out := map[string]any{}
		if obj != nil {
			for _, key := range obj.Keys() {
				out[txt(key)] = jsToAny(tsgo.Get(v, key))
			}
		}
		return out
	default:
		return nil
	}
}

func suggestArgs(args []tsgo.Value) (lines []string, line, col int, force bool) {
	lines = jsToStringSlice(tsgo.Arg(args, 0))
	line = int(num(tsgo.Arg(args, 1)))
	col = int(num(tsgo.Arg(args, 2)))
	options := tsgo.Arg(args, 3)
	if options.Kind() == tsgo.KindObject {
		force = tsgo.Get(options, tsgo.String("force")).ToBoolean()
	} else {
		force = options.ToBoolean()
	}
	return lines, line, col, force
}

func completionArgs(args []tsgo.Value) (lines []string, line, col int, item sdk.AutocompleteItem, prefix string) {
	lines = jsToStringSlice(tsgo.Arg(args, 0))
	line = int(num(tsgo.Arg(args, 1)))
	col = int(num(tsgo.Arg(args, 2)))
	var data []byte
	if v := jsToAny(tsgo.Arg(args, 3)); v != nil {
		data, _ = json.Marshal(v)
	}
	if len(data) > 0 {
		_ = json.Unmarshal(data, &item)
	}
	prefix = txt(tsgo.Arg(args, 4))
	return lines, line, col, item, prefix
}

func suggestionsToJS(suggestions *sdk.AutocompleteSuggestions) tsgo.Value {
	if suggestions == nil {
		return tsgo.Value{}
	}
	items := make([]tsgo.Value, 0, len(suggestions.Items))
	for _, item := range suggestions.Items {
		obj := tsgo.NewObject()
		if item.Value != "" {
			tsgo.Set(obj, tsgo.String("value"), strv(item.Value))
		}
		if item.Label != "" {
			tsgo.Set(obj, tsgo.String("label"), strv(item.Label))
		}
		if item.Description != "" {
			tsgo.Set(obj, tsgo.String("description"), strv(item.Description))
		}
		items = append(items, obj)
	}
	out := tsgo.NewObject()
	tsgo.Set(out, tsgo.String("items"), tsgo.ArrayFromValues(items))
	if suggestions.Prefix != "" {
		tsgo.Set(out, tsgo.String("prefix"), strv(suggestions.Prefix))
	}
	return out
}

func completionToJS(completion sdk.AutocompleteCompletion) tsgo.Value {
	out := tsgo.NewObject()
	tsgo.Set(out, tsgo.String("lines"), stringArray(completion.Lines))
	tsgo.Set(out, tsgo.String("cursorLine"), tsgo.Number(float64(completion.CursorLine)))
	tsgo.Set(out, tsgo.String("cursorCol"), tsgo.Number(float64(completion.CursorCol)))
	return out
}

// parseSuggestions converts a JavaScript getSuggestions result: an array of
// items, a {items, prefix} object, or null for no suggestions.
func parseSuggestions(v tsgo.Value) (*sdk.AutocompleteSuggestions, error) {
	if v.IsNull() || v.IsUndefined() {
		return nil, nil
	}
	if v.Kind() == tsgo.KindArray {
		out := &sdk.AutocompleteSuggestions{}
		items, err := jsToItems(v)
		if err != nil {
			return nil, err
		}
		out.Items = items
		return out, nil
	}
	if v.Kind() == tsgo.KindObject {
		out := &sdk.AutocompleteSuggestions{}
		if items := tsgo.Get(v, tsgo.String("items")); !items.IsUndefined() {
			if items.Kind() != tsgo.KindArray {
				return nil, fmt.Errorf("js autocomplete suggestions: items must be an array, got %s", jsKindName(items))
			}
			parsed, err := jsToItems(items)
			if err != nil {
				return nil, err
			}
			out.Items = parsed
		}
		if prefix := tsgo.Get(v, tsgo.String("prefix")); !prefix.IsUndefined() {
			if prefix.Kind() != tsgo.KindString {
				return nil, fmt.Errorf("js autocomplete suggestions: prefix must be a string, got %s", jsKindName(prefix))
			}
			out.Prefix = txt(prefix)
		}
		return out, nil
	}
	return nil, fmt.Errorf("js autocomplete suggestions: expected an array, a {items, prefix} object or null, got %s", jsKindName(v))
}

// jsKindName names a JavaScript value's type for error messages.
func jsKindName(v tsgo.Value) string {
	switch v.Kind() {
	case tsgo.KindUndefined:
		return "undefined"
	case tsgo.KindNull:
		return "null"
	case tsgo.KindBoolean:
		return "boolean"
	case tsgo.KindNumber:
		return "number"
	case tsgo.KindString:
		return "string"
	case tsgo.KindArray:
		return "array"
	case tsgo.KindFunction:
		return "function"
	default:
		return "object"
	}
}

// jsToItems converts a JavaScript suggestion array. An item that cannot cross
// the boundary is an error, not a zero-value item: silently shipping blank
// suggestions is the failure class this bridge exists to remove.
func jsToItems(v tsgo.Value) ([]sdk.AutocompleteItem, error) {
	arr := v.Array()
	if arr == nil {
		return nil, nil
	}
	items := make([]sdk.AutocompleteItem, 0, arr.Len())
	for i := 0; i < arr.Len(); i++ {
		var item sdk.AutocompleteItem
		data, err := json.Marshal(jsToAny(arr.Get(i)))
		if err != nil {
			return nil, fmt.Errorf("js autocomplete suggestion %d: %w", i, err)
		}
		if err := json.Unmarshal(data, &item); err != nil {
			return nil, fmt.Errorf("js autocomplete suggestion %d: %w", i, err)
		}
		items = append(items, item)
	}
	return items, nil
}

// --- autocomplete provider ---

// autocompleteRequests is the context of the autocomplete request the bridge is
// serving right now. A factory captures `current` once, when the host rebuilds
// the chain, but the host calls the provider it returns once per query, and
// sdk.Context carries that query's requestID, parent and cancellation
// (extensions/sdk/context.go). Delegating through the registration-time context
// would run the provider's host calls under a stale requestID, so the bridge
// publishes the in-flight context here and `current` reads it at call time.
type autocompleteRequests struct {
	mu  sync.Mutex
	ctx sdk.Context
}

func newAutocompleteRequests(ctx sdk.Context) *autocompleteRequests {
	return &autocompleteRequests{ctx: ctx}
}

// begin publishes ctx as the in-flight request context and returns the function
// that restores the previous one.
func (r *autocompleteRequests) begin(ctx sdk.Context) func() {
	r.mu.Lock()
	prev := r.ctx
	r.ctx = ctx
	r.mu.Unlock()
	return func() {
		r.mu.Lock()
		r.ctx = prev
		r.mu.Unlock()
	}
}

// get returns the context of the request in flight, or the context the factory
// saw when no request is in flight.
func (r *autocompleteRequests) get() sdk.Context {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.ctx
}

// abortSignal is the `signal` member of the options object the node reference
// hands a provider as the fourth getSuggestions argument
// (coding/extension/host/subprocess/runtime-node/autocomplete.mjs:108). Node
// passes a real AbortSignal; the tsgo runtime has neither AbortSignal nor
// property accessors, so the bridge builds the same members over a Go-owned
// object:
//
//	{ aborted, reason, throwIfAborted(), addEventListener, removeEventListener }
//
// The host really does cancel a query: it builds a cancellable context per
// autocomplete request and cancels it when a newer query supersedes this one
// (coding/extension/host/subprocess/autocomplete_bridge.go). Cancellation is
// observed only where the bridge already owns the goroutine that runs
// JavaScript, that is around the call and at each drain turn inside it, because
// tsgo has no lock discipline for concurrent entry and a watcher goroutine
// mutating this object would be a data race. A provider parked inside a single
// long host call therefore sees `aborted` flip when that call returns.
type abortSignal struct {
	obj         tsgo.Value
	listeners   []tsgo.Value
	aborted     bool
	done        <-chan struct{}
	listenerErr error
}

// abortListenerKey tags a listener function so removeEventListener can identify
// it. tsgo exposes no function identity to Go, and the runtime has no property
// accessors, so the tag is the only faithful way to remove one listener and not
// another.
const abortListenerKey = "__ts2goAbortListener"

// newAbortSignal builds the signal object. done is the request's cancellation
// channel; a nil done (a context that is never cancelled) yields a signal whose
// aborted stays false, as an AbortController that is never aborted does.
func newAbortSignal(done <-chan struct{}) *abortSignal {
	s := &abortSignal{obj: tsgo.NewObject(), done: done}
	set := func(key string, value tsgo.Value) { tsgo.Set(s.obj, tsgo.String(key), value) }
	get := func(key string) tsgo.Value { return tsgo.Get(s.obj, tsgo.String(key)) }
	set("aborted", tsgo.Bool(false))
	set("reason", tsgo.Undefined)
	set("throwIfAborted", tsgo.Native(func(args ...tsgo.Value) tsgo.Value {
		if s.aborted {
			tsgo.Throw(get("reason"))
		}
		return tsgo.Undefined
	}))
	set("addEventListener", tsgo.Native(func(args ...tsgo.Value) tsgo.Value {
		listener := tsgo.Arg(args, 1)
		if listener.Kind() != tsgo.KindFunction {
			return tsgo.Undefined
		}
		tsgo.Set(listener, tsgo.String(abortListenerKey), tsgo.Number(float64(len(s.listeners))))
		s.listeners = append(s.listeners, listener)
		return tsgo.Undefined
	}))
	set("removeEventListener", tsgo.Native(func(args ...tsgo.Value) tsgo.Value {
		listener := tsgo.Arg(args, 1)
		tag := tsgo.Get(listener, tsgo.String(abortListenerKey))
		if tag.Kind() != tsgo.KindNumber {
			return tsgo.Undefined
		}
		index := int(num(tag))
		kept := make([]tsgo.Value, 0, len(s.listeners))
		for i, existing := range s.listeners {
			if i != index {
				kept = append(kept, existing)
			}
		}
		s.listeners = kept
		return tsgo.Undefined
	}))
	return s
}

// observe returns the drain-turn callback that notices cancellation of the
// request this signal belongs to. It records the first listener error it sees
// for the bridge to report.
func (s *abortSignal) observe() func() {
	return func() {
		if s.aborted || s.listenerErr != nil || s.done == nil {
			return
		}
		select {
		case <-s.done:
			s.listenerErr = s.fire()
		default:
		}
	}
}

// fire marks the signal aborted and runs its abort listeners, as
// AbortController.abort does. A listener that throws is reported to the caller
// of the JavaScript callback that was running rather than dropped.
func (s *abortSignal) fire() error {
	if s.aborted {
		return nil
	}
	s.aborted = true
	reason := tsgo.Error("This operation was aborted")
	tsgo.Set(s.obj, tsgo.String("aborted"), tsgo.Bool(true))
	tsgo.Set(s.obj, tsgo.String("reason"), reason)
	event := tsgo.NewObject()
	tsgo.Set(event, tsgo.String("type"), tsgo.String("abort"))
	tsgo.Set(event, tsgo.String("target"), s.obj)
	for _, listener := range s.listeners {
		var throwMsg string
		threw := false
		tsgo.TryCatch(func() {
			tsgo.Call(listener, event)
		}, func(v tsgo.Value) {
			threw, throwMsg = true, jsErrorMessage(v)
		})
		if threw {
			return fmt.Errorf("autocomplete abort listener threw: %s", throwMsg)
		}
	}
	return nil
}

// autocompleteArgs builds the four arguments the node reference passes to
// provider.getSuggestions (runtime-node/autocomplete.mjs:108). The fourth is an
// OPTIONS OBJECT carrying `signal` and `force`, never a bare boolean: a provider
// written to the documented contract reads options.force and options.signal,
// and pi-dist has no .d.ts files, so TypeScript cannot catch a divergence here
// and it would surface only at runtime.
func autocompleteArgs(lines []string, line, col int, signal *abortSignal, force bool) []tsgo.Value {
	options := tsgo.NewObject()
	tsgo.Set(options, tsgo.String("signal"), signal.obj)
	tsgo.Set(options, tsgo.String("force"), tsgo.Bool(force))
	return []tsgo.Value{stringArray(lines), tsgo.Number(float64(line)), tsgo.Number(float64(col)), options}
}

// AddAutocompleteProvider implements __ts2goHost_addAutocompleteProvider:
// register the JavaScript factory in the host's provider chain, as Pi's
// ctx.ui.addAutocompleteProvider does. The factory runs when the host rebuilds
// the chain, not on each query.
func AddAutocompleteProvider(factory tsgo.Value) tsgo.Value {
	c, ok := currentContext()
	if !ok {
		tsgo.Throw(tsgo.Error(notInitializedError))
		return tsgo.Undefined
	}
	if factory.Kind() != tsgo.KindFunction {
		tsgo.Throw(tsgo.Error("addAutocompleteProvider requires a function"))
		return tsgo.Undefined
	}
	err := c.AddAutocompleteProvider(func(ctx sdk.Context, current *sdk.AutocompleteProvider) (*sdk.AutocompleteProvider, error) {
		requests := newAutocompleteRequests(ctx)
		var (
			source   tsgo.Value
			throwMsg string
			threw    bool
		)
		tsgo.TryCatch(func() {
			source = tsgo.Call(factory, autocompleteCurrentProxy(requests, current))
		}, func(v tsgo.Value) {
			threw, throwMsg = true, jsErrorMessage(v)
		})
		if threw {
			return nil, errors.New(throwMsg)
		}
		if source.Kind() != tsgo.KindObject {
			return nil, errors.New("autocomplete provider factory returned no object")
		}
		return jsToAutocompleteProvider(requests, source), nil
	})
	if err != nil {
		tsgo.Throw(tsgo.Error(err.Error()))
	}
	return tsgo.Undefined
}

// jsToAutocompleteProvider converts the JavaScript provider object a factory
// returned into the [sdk.AutocompleteProvider] the host drives. `requests`
// carries each query's context into the callbacks the provider runs under.
func jsToAutocompleteProvider(requests *autocompleteRequests, source tsgo.Value) *sdk.AutocompleteProvider {
	out := &sdk.AutocompleteProvider{}
	if triggers := tsgo.Get(source, tsgo.String("triggerCharacters")); triggers.Kind() == tsgo.KindArray {
		out.TriggerCharacters = jsToStringSlice(triggers)
	}
	out.GetSuggestions = func(ctx sdk.Context, lines []string, line, col int, force bool) (*sdk.AutocompleteSuggestions, error) {
		fn := tsgo.Get(source, tsgo.String("getSuggestions"))
		if fn.Kind() != tsgo.KindFunction {
			return nil, errors.New("autocomplete provider has no getSuggestions")
		}
		restore := requests.begin(ctx)
		defer restore()
		signal := newAbortSignal(ctx.Done())
		result, err := callJSSettledObserved(fn, signal.observe(), autocompleteArgs(lines, line, col, signal, force)...)
		if err != nil {
			return nil, err
		}
		if signal.listenerErr != nil {
			return nil, signal.listenerErr
		}
		return parseSuggestions(result)
	}
	out.ApplyCompletion = func(ctx sdk.Context, lines []string, line, col int, item sdk.AutocompleteItem, prefix string) (sdk.AutocompleteCompletion, error) {
		fn := tsgo.Get(source, tsgo.String("applyCompletion"))
		if fn.Kind() != tsgo.KindFunction {
			return sdk.AutocompleteCompletion{}, errors.New("autocomplete provider has no applyCompletion")
		}
		restore := requests.begin(ctx)
		defer restore()
		itemJSON, _ := json.Marshal(item)
		var itemValue tsgo.Value
		if json.Unmarshal(itemJSON, &itemValue) != nil {
			itemValue = tsgo.Undefined
		}
		result, err := callJSSettled(fn, stringArray(lines), tsgo.Number(float64(line)), tsgo.Number(float64(col)), itemValue, strv(prefix))
		if err != nil {
			return sdk.AutocompleteCompletion{}, err
		}
		data, merr := json.Marshal(jsToAny(result))
		if merr != nil {
			return sdk.AutocompleteCompletion{}, fmt.Errorf("js autocomplete completion: %w", merr)
		}
		var completion sdk.AutocompleteCompletion
		if err := json.Unmarshal(data, &completion); err != nil {
			return sdk.AutocompleteCompletion{}, fmt.Errorf("js autocomplete completion: %w", err)
		}
		return completion, nil
	}
	// shouldTriggerFileCompletion is the fourth member of
	// sdk.AutocompleteProvider (extensions/sdk/autocomplete.go). The host derives
	// HasFileTrigger from it being non-nil and short-circuits the call when it is
	// nil, so a provider that drops it would make Tab-forced file completion
	// unconditional and silent. It is therefore wired only when the JavaScript
	// provider actually defines it.
	if trigger := tsgo.Get(source, tsgo.String("shouldTriggerFileCompletion")); trigger.Kind() == tsgo.KindFunction {
		out.ShouldTriggerFileCompletion = func(ctx sdk.Context, lines []string, line, col int) (bool, error) {
			restore := requests.begin(ctx)
			defer restore()
			result, err := callJSSettled(trigger, stringArray(lines), tsgo.Number(float64(line)), tsgo.Number(float64(col)))
			if err != nil {
				return false, err
			}
			// Pi's `current.shouldTriggerFileCompletion?.(...) ?? true` reads a
			// missing answer as "trigger it".
			if result.IsUndefined() || result.IsNull() {
				return true, nil
			}
			return result.ToBoolean(), nil
		}
	}
	return out
}

// autocompleteCurrentProxy is the `current` the JavaScript factory receives:
// its members run the wrapped provider's callbacks, as Pi's wrapper chain
// delegates to the provider it wraps. The factory holds this object for the
// lifetime of the registration while the host calls it once per query, so the
// members read the context that is in flight rather than the one the factory
// ran under.
func autocompleteCurrentProxy(requests *autocompleteRequests, current *sdk.AutocompleteProvider) tsgo.Value {
	obj := tsgo.NewObject()
	tsgo.Set(obj, tsgo.String("getSuggestions"), tsgo.Native(func(args ...tsgo.Value) tsgo.Value {
		lines, line, col, force := suggestArgs(args)
		suggestions, err := current.GetSuggestions(requests.get(), lines, line, col, force)
		if err != nil {
			tsgo.Throw(tsgo.Error(err.Error()))
		}
		return suggestionsToJS(suggestions)
	}))
	tsgo.Set(obj, tsgo.String("applyCompletion"), tsgo.Native(func(args ...tsgo.Value) tsgo.Value {
		lines, line, col, item, prefix := completionArgs(args)
		completion, err := current.ApplyCompletion(requests.get(), lines, line, col, item, prefix)
		if err != nil {
			tsgo.Throw(tsgo.Error(err.Error()))
		}
		return completionToJS(completion)
	}))
	// The node runtime exposes shouldTriggerFileCompletion on `current` only when
	// the provider it wraps has one (runtime-node/autocomplete.mjs:62-64), so a
	// delegating provider cannot invent a file trigger the host does not have.
	if current != nil && current.ShouldTriggerFileCompletion != nil {
		tsgo.Set(obj, tsgo.String("shouldTriggerFileCompletion"), tsgo.Native(func(args ...tsgo.Value) tsgo.Value {
			lines := jsToStringSlice(tsgo.Arg(args, 0))
			line := int(num(tsgo.Arg(args, 1)))
			col := int(num(tsgo.Arg(args, 2)))
			triggered, err := current.ShouldTriggerFileCompletion(requests.get(), lines, line, col)
			if err != nil {
				tsgo.Throw(tsgo.Error(err.Error()))
			}
			return tsgo.Bool(triggered)
		}))
	}
	return obj
}
