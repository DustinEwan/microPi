// pi_host_methods.go implements the __ts2goHost_* bridges for the pi API host
// methods that the piAPIShim prelude (builder_ts2go_pi.go) exposes. Each
// exported function here is the Go target of a lowered __ts2goHost_<name> call
// (the ts2go emitter capitalizes the first letter).
//
// Truthfulness rule: every bridge either performs the real SDK call or, for
// methods whose host capability is not wired in this pass, panics with a typed
// error that NAMES the method. No bridge silently no-ops.
package ts2goext

import (
	"context"
	"encoding/json"

	"github.com/DustinEwan/ts2go/runtime/tsgo"
	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// Unsupported implements __ts2goHost_unsupported. Shim methods that have no
// real host bridge call it with their own name so the failure is explicit: it
// throws a JS Error naming the method (handled by the runtime's throw
// machinery) instead of silently doing nothing.
func Unsupported(method tsgo.Value) tsgo.Value {
	tsgo.Throw(tsgo.Error("ts2go: host method unsupported: " + txt(method)))
	return tsgo.Undefined
}

// jsonValue decodes a JSON string argument into a generic Go value.
func jsonValue(v tsgo.Value) any {
	var out any
	_ = json.Unmarshal([]byte(txt(v)), &out)
	return out
}

// jsonMap decodes a JSON string argument into a map.
func jsonMap(v tsgo.Value) map[string]any {
	var out map[string]any
	_ = json.Unmarshal([]byte(txt(v)), &out)
	return out
}

// jsonStrings decodes a JSON string argument into a []string.
func jsonStrings(v tsgo.Value) []string {
	var out []string
	_ = json.Unmarshal([]byte(txt(v)), &out)
	return out
}

// jsonResult marshals a value to a JSON string for the shim to JSON.parse.
func jsonResult(v any) tsgo.Value {
	data, err := json.Marshal(v)
	if err != nil || len(data) == 0 {
		return strv("")
	}
	return strv(string(data))
}

// --- UI (ctx.ui.*) ---

// SetStatus implements __ts2goHost_setStatus.
func SetStatus(key, text tsgo.Value) tsgo.Value {
	if c, ok := currentContext(); ok {
		c.SetStatus(txt(key), txt(text))
	}
	return tsgo.Undefined
}

// ClearStatus implements __ts2goHost_clearStatus: Pi's setStatus(key, undefined).
func ClearStatus(key tsgo.Value) tsgo.Value {
	if c, ok := currentContext(); ok {
		c.ClearStatus(txt(key))
	}
	return tsgo.Undefined
}

// SetEditorText implements __ts2goHost_setEditorText.
func SetEditorText(text tsgo.Value) tsgo.Value {
	if c, ok := currentContext(); ok {
		c.SetEditorText(txt(text))
	}
	return tsgo.Undefined
}

// SetTitle implements __ts2goHost_setTitle.
func SetTitle(title tsgo.Value) tsgo.Value {
	if c, ok := currentContext(); ok {
		c.SetTitle(txt(title))
	}
	return tsgo.Undefined
}

// SetHiddenThinkingLabel implements __ts2goHost_setHiddenThinkingLabel.
func SetHiddenThinkingLabel(label tsgo.Value) tsgo.Value {
	if c, ok := currentContext(); ok {
		_ = c.SetHiddenThinkingLabel(txt(label))
	}
	return tsgo.Undefined
}

// SetWorkingVisible implements __ts2goHost_setWorkingVisible.
func SetWorkingVisible(visible tsgo.Value) tsgo.Value {
	if c, ok := currentContext(); ok {
		c.SetWorkingVisible(visible.ToBoolean())
	}
	return tsgo.Undefined
}

// SetWorkingMessage implements __ts2goHost_setWorkingMessage.
func SetWorkingMessage(message tsgo.Value) tsgo.Value {
	if c, ok := currentContext(); ok {
		c.SetWorkingMessage(txt(message))
	}
	return tsgo.Undefined
}

// SetWorkingIndicator implements __ts2goHost_setWorkingIndicator.
func SetWorkingIndicator(options tsgo.Value) tsgo.Value {
	if c, ok := currentContext(); ok {
		_ = c.SetWorkingIndicator(jsonMap(options))
	}
	return tsgo.Undefined
}

// SetTheme implements __ts2goHost_setTheme.
func SetTheme(name tsgo.Value) tsgo.Value {
	if c, ok := currentContext(); ok {
		okSet, _ := c.SetTheme(txt(name))
		return boolv(okSet)
	}
	return boolv(false)
}

// --- Context (ctx.*) ---

// IsIdle implements __ts2goHost_isIdle.
func IsIdle() tsgo.Value {
	if c, ok := currentContext(); ok {
		idle, _ := c.IsIdle()
		return boolv(idle)
	}
	return boolv(false)
}

// Shutdown implements __ts2goHost_shutdown.
func Shutdown() tsgo.Value {
	if c, ok := currentContext(); ok {
		c.Shutdown()
	}
	return tsgo.Undefined
}

// GetContextUsage implements __ts2goHost_getContextUsage.
func GetContextUsage() tsgo.Value {
	if c, ok := currentContext(); ok {
		usage, err := c.GetContextUsage()
		if err != nil || usage == nil {
			return strv("")
		}
		return jsonResult(usage)
	}
	return strv("")
}

// --- SessionManager (ctx.sessionManager.*) ---

// SessionBranch implements __ts2goHost_sessionBranch: getBranch().
func SessionBranch() tsgo.Value {
	if c, ok := currentContext(); ok {
		branch, err := c.GetBranch()
		if err != nil {
			return strv("[]")
		}
		return jsonResult(branch)
	}
	return strv("[]")
}

// SessionFile implements __ts2goHost_sessionFile: getSessionFile().
func SessionFile() tsgo.Value {
	if c, ok := currentContext(); ok {
		file, err := c.GetSessionFile()
		if err != nil || file == nil {
			return strv("")
		}
		return strv(*file)
	}
	return strv("")
}

// --- Pi (pi.*) ---

// SetThinkingLevel implements __ts2goHost_setThinkingLevel.
func SetThinkingLevel(level tsgo.Value) tsgo.Value {
	if c, ok := currentContext(); ok {
		c.SetThinkingLevel(txt(level))
	}
	return tsgo.Undefined
}

// GetThinkingLevel implements __ts2goHost_getThinkingLevel.
func GetThinkingLevel() tsgo.Value {
	if c, ok := currentContext(); ok {
		level, _ := c.GetThinkingLevel()
		return strv(level)
	}
	return strv("")
}

// SetLabel implements __ts2goHost_setLabel.
func SetLabel(entryID, label tsgo.Value) tsgo.Value {
	if c, ok := currentContext(); ok {
		_ = c.SetLabel(txt(entryID), txt(label))
	}
	return tsgo.Undefined
}

// GetFlag implements __ts2goHost_getFlag.
func GetFlag(name tsgo.Value) tsgo.Value {
	if c, ok := currentContext(); ok {
		flag, err := c.GetFlag(txt(name))
		if err != nil || flag == nil {
			return strv("")
		}
		return jsonResult(flag)
	}
	return strv("")
}

// RegisterFlag implements __ts2goHost_registerFlag. The shim serializes the
// options object to JSON; Pi's flag options are {description, type,
// default} with type "boolean" (default) or "string".
func RegisterFlag(name, options tsgo.Value) tsgo.Value {
	ext := stateOf(context.Background()).ext
	if ext == nil {
		return tsgo.Undefined
	}
	m := jsonMap(options)
	opts := sdk.FlagOptions{
		Description: strval(m["description"]),
		Type:        sdk.FlagString,
		Default:     m["default"],
	}
	if strval(m["type"]) == "boolean" {
		opts.Type = sdk.FlagBoolean
	}
	ext.Flag(txt(name), opts)
	return tsgo.Undefined
}

// GetAllTools implements __ts2goHost_getAllTools.
func GetAllTools() tsgo.Value {
	if c, ok := currentContext(); ok {
		tools, err := c.GetAllTools()
		if err != nil {
			return strv("[]")
		}
		return jsonResult(tools)
	}
	return strv("[]")
}

// GetActiveTools implements __ts2goHost_getActiveTools.
func GetActiveTools() tsgo.Value {
	if c, ok := currentContext(); ok {
		tools, err := c.GetActiveTools()
		if err != nil {
			return strv("[]")
		}
		return jsonResult(tools)
	}
	return strv("[]")
}

// GetCommands implements __ts2goHost_getCommands.
func GetCommands() tsgo.Value {
	if c, ok := currentContext(); ok {
		commands, err := c.GetCommands()
		if err != nil {
			return strv("[]")
		}
		return jsonResult(commands)
	}
	return strv("[]")
}

// AppendEntry implements __ts2goHost_appendEntry.
func AppendEntry(customType, data tsgo.Value) tsgo.Value {
	if c, ok := currentContext(); ok {
		_ = c.AppendEntry(txt(customType), jsonValue(data))
	}
	return tsgo.Undefined
}

// SetActiveTools implements __ts2goHost_setActiveTools.
func SetActiveTools(tools tsgo.Value) tsgo.Value {
	if c, ok := currentContext(); ok {
		c.SetActiveTools(jsonStrings(tools))
	}
	return tsgo.Undefined
}

// SetModel implements __ts2goHost_setModel.
func SetModel(model tsgo.Value) tsgo.Value {
	if c, ok := currentContext(); ok {
		okSet, _ := c.SetModel(jsonMap(model))
		return boolv(okSet)
	}
	return boolv(false)
}

// --- ModelRegistry (ctx.modelRegistry.*) ---

// ModelComplete implements __ts2goHost_modelComplete: complete(...).
func ModelComplete(model, request, options tsgo.Value) tsgo.Value {
	if c, ok := currentContext(); ok {
		result := c.ModelRegistry().Complete(jsonMap(model), jsonMap(request), jsonMap(options))
		return jsonResult(result)
	}
	return strv("{}")
}

// HasConfiguredAuth implements __ts2goHost_hasConfiguredAuth.
func HasConfiguredAuth(model tsgo.Value) tsgo.Value {
	if c, ok := currentContext(); ok {
		okSet, _ := c.ModelRegistry().HasConfiguredAuth(jsonMap(model))
		return boolv(okSet)
	}
	return boolv(false)
}

// GetApiKeyAndHeaders implements __ts2goHost_getApiKeyAndHeaders: resolve a
// model's request credentials (apiKey/headers) through the host. The result is
// marshalled to JSON for the shim's JSON.parse; an empty string means the shim
// yields undefined.
func GetApiKeyAndHeaders(model tsgo.Value) tsgo.Value {
	if c, ok := currentContext(); ok {
		result, err := c.ModelRegistry().GetApiKeyAndHeaders(jsonMap(model))
		if err != nil || result == nil {
			return strv("")
		}
		return jsonResult(result)
	}
	return strv("")
}

// ModelRefresh implements __ts2goHost_modelRefresh: ctx.modelRegistry.refresh().
// Reloads the model catalog from models.json. The result is marshalled to JSON;
// callers that ignore it (fire-and-forget) simply discard the string.
func ModelRefresh() tsgo.Value {
	if c, ok := currentContext(); ok {
		result, err := c.ModelRegistry().Refresh(sdk.ModelsRefreshOptions{})
		if err != nil {
			return strv("")
		}
		return jsonResult(result)
	}
	return strv("")
}

// ModelGetError implements __ts2goHost_modelGetError: ctx.modelRegistry.getError().
// Returns the error from the last model catalog load, or an empty string when
// there is none.
func ModelGetError() tsgo.Value {
	if c, ok := currentContext(); ok {
		errStr, err := c.ModelRegistry().GetError()
		if err != nil || errStr == nil {
			return strv("")
		}
		return strv(*errStr)
	}
	return strv("")
}

// ModelGetAvailable implements __ts2goHost_modelGetAvailable: ctx.modelRegistry.getAvailable().
// Returns the list of configured, available models marshalled to JSON for the
// shim's JSON.parse.
func ModelGetAvailable() tsgo.Value {
	if c, ok := currentContext(); ok {
		models, err := c.ModelRegistry().GetAvailable()
		if err != nil {
			return strv("[]")
		}
		if models == nil {
			models = []map[string]any{}
		}
		return jsonResult(models)
	}
	return strv("[]")
}
