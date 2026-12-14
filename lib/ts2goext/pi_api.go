package ts2goext

import (
	"context"

	"github.com/DustinEwan/ts2go/runtime/tsgo"
)

// callbackStore returns the callback map for kind, creating it on first use.
// Callers must NOT hold s.mu; a caller that already holds it uses
// callbackStoreLocked instead — Go's mutexes are not reentrant, and the
// render dispatch that called this under s.mu self-deadlocked, freezing every
// ts2go message/entry renderer until the host's inactivity lease abandoned
// the request (measured: handler_stalled, renderer body never ran).
func callbackStore(s *state, kind string) map[string]tsgo.Value {
	s.mu.Lock()
	defer s.mu.Unlock()
	return callbackStoreLocked(s, kind)
}

// callbackStoreLocked is callbackStore's lazy-init core for callers that
// already hold s.mu.
func callbackStoreLocked(s *state, kind string) map[string]tsgo.Value {
	switch kind {
	case "command":
		if s.commandCalls == nil {
			s.commandCalls = make(map[string]tsgo.Value)
		}
		return s.commandCalls
	case "event":
		if s.eventCalls == nil {
			s.eventCalls = make(map[string]tsgo.Value)
		}
		return s.eventCalls
	case "shortcut":
		if s.shortcutCalls == nil {
			s.shortcutCalls = make(map[string]tsgo.Value)
		}
		return s.shortcutCalls
	case "messageRenderer":
		if s.messageCalls == nil {
			s.messageCalls = make(map[string]tsgo.Value)
		}
		return s.messageCalls
	case "entryRenderer":
		if s.entryCalls == nil {
			s.entryCalls = make(map[string]tsgo.Value)
		}
		return s.entryCalls
	default:
		if s.toolCalls == nil {
			s.toolCalls = make(map[string]tsgo.Value)
		}
		return s.toolCalls
	}
}

// RegisterCommandHandler stores the callback a Pi-style extension registered
// for a command. The generated Command export dispatches it by current name.
func RegisterCommandHandler(name, handler tsgo.Value) tsgo.Value {
	callbackStore(stateOf(context.Background()), "command")[txt(name)] = handler
	return tsgo.Undefined
}

// RegisterEventHandler stores the callback a Pi-style extension registered
// for an event. The generated Event export dispatches it by current name.
func RegisterEventHandler(name, handler tsgo.Value) tsgo.Value {
	callbackStore(stateOf(context.Background()), "event")[txt(name)] = handler
	return tsgo.Undefined
}

// RegisterToolHandler stores a Pi-style tool handler. Tool calls are registered
// on the SDK extension at declaration time; the callback is kept for future
// direct invocation by the generated library.
func RegisterToolHandler(name, handler tsgo.Value) tsgo.Value {
	callbackStore(stateOf(context.Background()), "tool")[txt(name)] = handler
	return tsgo.Undefined
}

// SendUserMessage implements __ts2goHost_sendUserMessage.
func SendUserMessage(content, deliverAs tsgo.Value) tsgo.Value {
	c, ok := currentContext()
	if !ok {
		return tsgo.Undefined
	}
	_ = c.SendUserMessage(txt(content), txt(deliverAs))
	return tsgo.Undefined
}

// CommandName and EventName report the dispatch name of the active call.
func CommandName() tsgo.Value { return strv(stateOf(context.Background()).commandName) }
func EventName() tsgo.Value   { return strv(stateOf(context.Background()).eventName) }

// DispatchCommand and DispatchEvent invoke the callback registered by the
// Pi-style shim for the active command or event.
func DispatchCommand() tsgo.Value {
	s := stateOf(context.Background())
	callback := callbackStore(s, "command")[s.commandName]
	if callback.IsUndefined() {
		return tsgo.Undefined
	}
	return tsgo.Call(callback)
}

func DispatchEvent() tsgo.Value {
	s := stateOf(context.Background())
	callback := callbackStore(s, "event")[s.eventName]
	if callback.IsUndefined() {
		return tsgo.Undefined
	}
	return tsgo.Call(callback)
}

// DispatchTool invokes the callback registered by the Pi-style shim for the
// active tool. The callback signature is () => void; arguments are communicated
// via the side channel __ts2goHost_toolArgs() and the result via
// __ts2goHost_setToolResult(). Returns the result as a JSON string.
func DispatchTool(argsJSON string) string {
	s := stateOf(context.Background())
	s.toolArgs = argsJSON
	s.toolResult = ""
	callback := callbackStore(s, "tool")[s.toolName]
	if callback.IsUndefined() {
		return ""
	}
	tsgo.Call(callback)
	tsgo.RunMicrotasks()
	tsgo.DrainTimerTurns(-1)
	return s.toolResult
}

// ToolArgs implements __ts2goHost_toolArgs. It returns the JSON args stored
// by DispatchTool before the tool callback was invoked.
func ToolArgs() tsgo.Value {
	s := stateOf(context.Background())
	s.mu.Lock()
	defer s.mu.Unlock()
	return strv(s.toolArgs)
}

// SetToolResult implements __ts2goHost_setToolResult. It stores the result
// string that DispatchTool reads after the tool callback returns.
func SetToolResult(result tsgo.Value) tsgo.Value {
	s := stateOf(context.Background())
	s.mu.Lock()
	defer s.mu.Unlock()
	s.toolResult = txt(result)
	return tsgo.Undefined
}
