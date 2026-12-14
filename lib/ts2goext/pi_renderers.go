package ts2goext

// Message and entry renderer bridges. Pi extensions register renderers with
// pi.registerMessageRenderer(type, renderer) and
// pi.registerEntryRenderer(type, renderer); the SDK serves them through
// Extension.MessageRenderer / Extension.EntryRenderer, whose handlers run
// whenever the host renders a custom message or session entry.
//
// The JS callback cannot cross the host boundary with object arguments, so
// the stub registers a zero-argument callback (the same caller-owned shape
// the tool handler uses) and the payload travels through side channels:
// DispatchRenderer stores the message/entry and options as JSON and the
// render width, invokes the callback, then reads back the JSON result. The
// stub parses the payload, calls the user renderer, and stores JSON.stringify
// of the returned lines.
//
// Theme is served through __ts2goHost_themeCall (pi_bridge_theme.go): the
// proxy members render through the connection's cached palette via
// sdk.Context.UITheme, so a styled renderer is styled. Render dispatch binds
// the active context for the duration of the renderer call so the bridge can
// read it; a member the bridge cannot serve still throws a named error instead
// of rendering silently unstyled.

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/DustinEwan/ts2go/runtime/tsgo"
	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// RegisterMessageRenderer implements __ts2goHost_registerMessageRenderer.
func RegisterMessageRenderer(customType, handler tsgo.Value) tsgo.Value {
	s := stateOf(context.Background())
	callbackStore(s, "messageRenderer")[txt(customType)] = handler
	if s.ext != nil {
		ext := s.ext
		kind := txt(customType)
		ext.MessageRenderer(kind, func(ctx sdk.Context, message map[string]any, options sdk.MessageRenderOptions, width int) ([]string, error) {
			return dispatchRenderer(ctx, s, "messageRenderer", kind, message, map[string]any{"expanded": options.Expanded, "outputPad": options.OutputPad}, width)
		})
	}
	return tsgo.Undefined
}

// RegisterEntryRenderer implements __ts2goHost_registerEntryRenderer.
func RegisterEntryRenderer(customType, handler tsgo.Value) tsgo.Value {
	s := stateOf(context.Background())
	callbackStore(s, "entryRenderer")[txt(customType)] = handler
	if s.ext != nil {
		ext := s.ext
		kind := txt(customType)
		ext.EntryRenderer(kind, func(ctx sdk.Context, entry map[string]any, options sdk.EntryRenderOptions, width int) ([]string, error) {
			return dispatchRenderer(ctx, s, "entryRenderer", kind, entry, map[string]any{"expanded": options.Expanded}, width)
		})
	}
	return tsgo.Undefined
}

// dispatchRenderer stores the render payload, invokes the stored JS callback
// and parses its JSON result into terminal lines.
func dispatchRenderer(ctx sdk.Context, s *state, kind, customType string, payload any, options map[string]any, width int) ([]string, error) {
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	optionsJSON, err := json.Marshal(options)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	callback := callbackStoreLocked(s, kind)[customType]
	s.renderArgs = string(payloadJSON)
	s.renderOptions = string(optionsJSON)
	s.renderWidth = width
	s.renderResult = ""
	s.mu.Unlock()
	if callback.IsUndefined() {
		return nil, nil
	}
	// Theme members inside the renderer body reach sdk.Context.UITheme through
	// the bridge's active-context global (ThemeCall in pi_bridge_theme.go), and
	// this dispatch path does not set it, so bind it to this renderer's context
	// for the duration of the call and restore it after. A JS throw settles into
	// an error here instead of unwinding through the host's render loop.
	prevCtx, prevSet := currentContext()
	setActive(ctx)
	var threw bool
	var throwMsg string
	tsgo.TryCatch(func() {
		tsgo.Call(callback)
	}, func(v tsgo.Value) {
		threw, throwMsg = true, jsErrorMessage(v)
	})
	if prevSet {
		setActive(prevCtx)
	} else {
		clearActive()
	}
	if threw {
		return nil, errors.New(throwMsg)
	}
	tsgo.RunMicrotasks()
	tsgo.DrainTimerTurns(-1)
	s.mu.Lock()
	result := s.renderResult
	s.renderArgs, s.renderOptions, s.renderWidth, s.renderResult = "", "", 0, ""
	s.mu.Unlock()
	if result == "" {
		return nil, nil
	}
	var lines []string
	if err := json.Unmarshal([]byte(result), &lines); err != nil {
		return nil, err
	}
	return lines, nil
}

// RenderArgs implements __ts2goHost_renderArgs.
func RenderArgs() tsgo.Value {
	s := stateOf(context.Background())
	s.mu.Lock()
	defer s.mu.Unlock()
	return strv(s.renderArgs)
}

// RenderOptions implements __ts2goHost_renderOptions.
func RenderOptions() tsgo.Value {
	s := stateOf(context.Background())
	s.mu.Lock()
	defer s.mu.Unlock()
	return strv(s.renderOptions)
}

// RenderWidth implements __ts2goHost_renderWidth.
func RenderWidth() tsgo.Value {
	s := stateOf(context.Background())
	s.mu.Lock()
	defer s.mu.Unlock()
	return tsgo.Number(float64(s.renderWidth))
}

// SetRenderResult implements __ts2goHost_setRenderResult.
func SetRenderResult(result tsgo.Value) tsgo.Value {
	s := stateOf(context.Background())
	s.mu.Lock()
	defer s.mu.Unlock()
	s.renderResult = txt(result)
	return tsgo.Undefined
}