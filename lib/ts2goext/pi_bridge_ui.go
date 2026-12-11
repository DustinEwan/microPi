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

	"github.com/DustinEwan/ts2go/runtime/tsgo"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// --- promise settling ---

// callJSSettled calls fn with args and returns its value. A promise result is
// settled by draining microtasks and timer turns; a rejection becomes an
// error. A synchronous throw becomes an error too.
func callJSSettled(fn tsgo.Value, args ...tsgo.Value) (tsgo.Value, error) {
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
		out.Items = jsToItems(v)
		return out, nil
	}
	if v.Kind() == tsgo.KindObject {
		out := &sdk.AutocompleteSuggestions{}
		if items := tsgo.Get(v, tsgo.String("items")); items.Kind() == tsgo.KindArray {
			out.Items = jsToItems(items)
		}
		if prefix := tsgo.Get(v, tsgo.String("prefix")); prefix.Kind() == tsgo.KindString {
			out.Prefix = txt(prefix)
		}
		return out, nil
	}
	return nil, nil
}

func jsToItems(v tsgo.Value) []sdk.AutocompleteItem {
	arr := v.Array()
	if arr == nil {
		return nil
	}
	items := make([]sdk.AutocompleteItem, 0, arr.Len())
	for i := 0; i < arr.Len(); i++ {
		var item sdk.AutocompleteItem
		if data, err := json.Marshal(jsToAny(arr.Get(i))); err == nil {
			_ = json.Unmarshal(data, &item)
		}
		items = append(items, item)
	}
	return items
}

// --- autocomplete provider ---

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
		var (
			source   tsgo.Value
			throwMsg string
			threw    bool
		)
		tsgo.TryCatch(func() {
			source = tsgo.Call(factory, autocompleteCurrentProxy(ctx, current))
		}, func(v tsgo.Value) {
			threw, throwMsg = true, jsErrorMessage(v)
		})
		if threw {
			return nil, errors.New(throwMsg)
		}
		if source.Kind() != tsgo.KindObject {
			return nil, errors.New("autocomplete provider factory returned no object")
		}
		out := &sdk.AutocompleteProvider{}
		if triggers := tsgo.Get(source, tsgo.String("triggerCharacters")); triggers.Kind() == tsgo.KindArray {
			out.TriggerCharacters = jsToStringSlice(triggers)
		}
		out.GetSuggestions = func(_ sdk.Context, lines []string, line, col int, force bool) (*sdk.AutocompleteSuggestions, error) {
			fn := tsgo.Get(source, tsgo.String("getSuggestions"))
			if fn.Kind() != tsgo.KindFunction {
				return nil, errors.New("autocomplete provider has no getSuggestions")
			}
			args := []tsgo.Value{stringArray(lines), tsgo.Number(float64(line)), tsgo.Number(float64(col)), tsgo.Bool(force)}
			result, err := callJSSettled(fn, args...)
			if err != nil {
				return nil, err
			}
			return parseSuggestions(result)
		}
		out.ApplyCompletion = func(_ sdk.Context, lines []string, line, col int, item sdk.AutocompleteItem, prefix string) (sdk.AutocompleteCompletion, error) {
			fn := tsgo.Get(source, tsgo.String("applyCompletion"))
			if fn.Kind() != tsgo.KindFunction {
				return sdk.AutocompleteCompletion{}, errors.New("autocomplete provider has no applyCompletion")
			}
			itemJSON, _ := json.Marshal(item)
			var itemValue tsgo.Value
			if json.Unmarshal(itemJSON, &itemValue) != nil {
				itemValue = tsgo.Undefined
			}
			result, err := callJSSettled(fn, stringArray(lines), tsgo.Number(float64(line)), tsgo.Number(float64(col)), itemValue, strv(prefix))
			if err != nil {
				return sdk.AutocompleteCompletion{}, err
			}
			var completion sdk.AutocompleteCompletion
			if data, merr := json.Marshal(jsToAny(result)); merr == nil {
				_ = json.Unmarshal(data, &completion)
			}
			return completion, nil
		}
		return out, nil
	})
	if err != nil {
		tsgo.Throw(tsgo.Error(err.Error()))
	}
	return tsgo.Undefined
}

// autocompleteCurrentProxy is the `current` the JavaScript factory receives:
// its members run the wrapped provider's callbacks, as Pi's wrapper chain
// delegates to the provider it wraps.
func autocompleteCurrentProxy(ctx sdk.Context, current *sdk.AutocompleteProvider) tsgo.Value {
	obj := tsgo.NewObject()
	tsgo.Set(obj, tsgo.String("getSuggestions"), tsgo.Native(func(args ...tsgo.Value) tsgo.Value {
		lines, line, col, force := suggestArgs(args)
		suggestions, err := current.GetSuggestions(ctx, lines, line, col, force)
		if err != nil {
			tsgo.Throw(tsgo.Error(err.Error()))
		}
		return suggestionsToJS(suggestions)
	}))
	tsgo.Set(obj, tsgo.String("applyCompletion"), tsgo.Native(func(args ...tsgo.Value) tsgo.Value {
		lines, line, col, item, prefix := completionArgs(args)
		completion, err := current.ApplyCompletion(ctx, lines, line, col, item, prefix)
		if err != nil {
			tsgo.Throw(tsgo.Error(err.Error()))
		}
		return completionToJS(completion)
	}))
	return obj
}
