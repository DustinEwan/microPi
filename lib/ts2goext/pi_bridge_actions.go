// Host bridges for the Pi extension API members the node sidecar serves and
// the ts2go shim had to leave unsupported. They follow the bridge pattern of
// pi_host_methods.go: the shim prelude declares a __ts2goHost_* function, the
// compiler lowers it to a ts2goext bridge, and the bridge calls the same
// extensions/sdk method the Node runtime reaches over the connection.
//
// Action methods throw the runtime's not-initialized error while the factory
// runs, matching createExtensionRuntime (runtime.mjs:2725) so a load-time call
// fails visibly instead of doing nothing.
package ts2goext

import (
	"context"
	"encoding/json"

	"github.com/DustinEwan/ts2go/runtime/tsgo"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// setModelError is the short message the Node runtime's setModel throws while
// the factory runs (runtime.mjs:2868); the other action methods throw the
// longer notInitializedError.
const setModelError = "Extension runtime not initialized"

// notInitializedError is what createExtensionRuntime's action methods throw
// while the factory still runs (runtime.mjs:2725): a load-time call must fail
// visibly instead of quietly doing nothing.
const notInitializedError = "Extension runtime not initialized. Action methods cannot be called during extension loading."

// SendMessage implements __ts2goHost_sendMessage: inject a custom message the
// way Pi's pi.sendMessage does. message carries customType, content, display
// and details; options carries triggerTurn and deliverAs.
//
// Content is decoded as json.RawMessage because Pi's message content is a
// string OR an array of text/image content blocks
// (sdk.CustomMessage.Content, extensions/sdk/context.go), so a block-content
// message is delivered the way it is written instead of failing to decode.
func SendMessage(message, options tsgo.Value) tsgo.Value {
	c, ok := currentContext()
	if !ok {
		tsgo.Throw(tsgo.Error(notInitializedError))
		return tsgo.Undefined
	}
	// A missing message must not decode into a zero struct and silently inject an
	// empty message: the shim stringifies an absent argument with JSON.stringify,
	// which yields "null", and "null" unmarshals into a zero struct without
	// error. The bridge rejects it instead.
	raw := txt(message)
	if raw == "" || raw == "null" || raw == "undefined" {
		tsgo.Throw(tsgo.Error("sendMessage: a message object with customType and content is required"))
		return tsgo.Undefined
	}
	var msg struct {
		CustomType string          `json:"customType"`
		Content    json.RawMessage `json:"content"`
		Display    *bool           `json:"display"`
		Details    json.RawMessage `json:"details"`
	}
	if err := json.Unmarshal([]byte(raw), &msg); err != nil {
		tsgo.Throw(tsgo.Error("sendMessage: " + err.Error()))
		return tsgo.Undefined
	}
	if len(msg.Content) == 0 {
		tsgo.Throw(tsgo.Error("sendMessage: content is required"))
		return tsgo.Undefined
	}
	var content any
	if err := json.Unmarshal(msg.Content, &content); err != nil {
		tsgo.Throw(tsgo.Error("sendMessage: content: " + err.Error()))
		return tsgo.Undefined
	}
	display := false
	if msg.Display != nil {
		display = *msg.Display
	}
	var details any
	if len(msg.Details) > 0 && string(msg.Details) != "null" {
		if err := json.Unmarshal(msg.Details, &details); err != nil {
			tsgo.Throw(tsgo.Error("sendMessage: details: " + err.Error()))
			return tsgo.Undefined
		}
	}
	var o struct {
		TriggerTurn *bool  `json:"triggerTurn"`
		DeliverAs   string `json:"deliverAs"`
	}
	if !options.IsUndefined() && txt(options) != "" {
		if err := json.Unmarshal([]byte(txt(options)), &o); err != nil {
			tsgo.Throw(tsgo.Error("sendMessage: " + err.Error()))
			return tsgo.Undefined
		}
	}
	opts := sdk.SendMessageOptions{TriggerTurn: o.TriggerTurn, DeliverAs: o.DeliverAs}
	if err := c.SendCustomMessage(sdk.CustomMessage{
		CustomType: msg.CustomType,
		Content:    content,
		Display:    display,
		Details:    details,
	}, opts); err != nil {
		tsgo.Throw(tsgo.Error(err.Error()))
	}
	return tsgo.Undefined
}

// NewSession implements __ts2goHost_newSession: start a replacement session
// the way Pi's ctx.newSession does. The bridge blocks until the host has built
// the replacement, so the awaiting handler resumes only once the session
// actually changed.
func NewSession() tsgo.Value {
	c, ok := currentContext()
	if !ok {
		tsgo.Throw(tsgo.Error(notInitializedError))
		return tsgo.Undefined
	}
	if _, err := c.NewSession(nil); err != nil {
		tsgo.Throw(tsgo.Error(err.Error()))
	}
	return tsgo.Undefined
}

// RegisterMarkdownTransformer implements __ts2goHost_registerMarkdownTransformer:
// install the extension's display-only Markdown transform. The JS transformer
// runs on every transform; the bridge passes its result straight back, so a
// transformer that throws fails the transform the way a Go transformer that
// panics keeps its input only when the host decides to.
func RegisterMarkdownTransformer(handler tsgo.Value) tsgo.Value {
	e := stateOf(context.Background()).ext
	if e == nil {
		tsgo.Throw(tsgo.Error(notInitializedError))
		return tsgo.Undefined
	}
	if handler.Kind() != tsgo.KindFunction {
		tsgo.Throw(tsgo.Error("registerMarkdownTransformer requires a function"))
		return tsgo.Undefined
	}
	e.MarkdownTransformer(func(markdown string, transformCtx sdk.MarkdownTransformContext) string {
		var ctxMap map[string]any
		if data, err := json.Marshal(transformCtx); err == nil {
			_ = json.Unmarshal(data, &ctxMap)
		}
		return txt(tsgo.Call(handler, strv(markdown), jsonResult(ctxMap)))
	})
	return tsgo.Undefined
}
