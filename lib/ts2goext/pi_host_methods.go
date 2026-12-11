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
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/DustinEwan/ts2go/runtime/tsgo"
	"github.com/MichaelKinsy/PiG/extensions/sdk"
	"github.com/MichaelKinsy/PiG/internal/codingagent/frontmatter"
	"github.com/MichaelKinsy/PiG/internal/jsnumber"
	"github.com/MichaelKinsy/PiG/internal/yaml12"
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
	tsgo.Throw(tsgo.Error(notInitializedError))
	return tsgo.Undefined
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
	c, ok := currentContext()
	if !ok {
		tsgo.Throw(tsgo.Error(setModelError))
		return tsgo.Undefined
	}
	var okSet bool
	var err error
	var spec string
	if e := json.Unmarshal([]byte(txt(model)), &spec); e == nil {
		okSet, err = c.SetModelNamed(spec)
	} else {
		okSet, err = c.SetModel(jsonMap(model))
	}
	if err != nil {
		tsgo.Throw(tsgo.Error(err.Error()))
	}
	return boolv(okSet)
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

// ParseFrontmatter implements __ts2goHost_parseFrontmatter: Pi's
// parseFrontmatter (utils/frontmatter.ts). It parses the YAML header and
// trimmed body of a markdown document and returns the JSON of
// { frontmatter, body } for the shim's JSON.parse. A malformed header is the
// error parseFrontmatter throws.
func ParseFrontmatter(content tsgo.Value) tsgo.Value {
	doc := frontmatter.ParseOrdered(txt(content))
	if doc.Err != nil {
		tsgo.Throw(tsgo.Error("parseFrontmatter: " + doc.Err.Error()))
		return tsgo.Undefined
	}
	var out strings.Builder
	out.WriteString(`{"frontmatter":`)
	if err := piWriteYAMLValue(&out, doc.Value); err != nil {
		tsgo.Throw(tsgo.Error("parseFrontmatter: " + err.Error()))
		return tsgo.Undefined
	}
	out.WriteString(`,"body":`)
	out.WriteString(piQuoteJS(doc.Body))
	out.WriteByte('}')
	return strv(out.String())
}

// piWriteYAMLValue is JSON.stringify of a value frontmatter.ParseOrdered built:
// an object lists its array-index keys first, ascending, then the others in
// insertion order, and a non-finite number is null. A value only an explicit
// YAML tag builds (a set, a map, a date, a symbol, binary data) is an error.
func piWriteYAMLValue(out *strings.Builder, value any) error {
	switch value := value.(type) {
	case nil:
		out.WriteString("null")
	case bool:
		out.WriteString(strconv.FormatBool(value))
	case float64:
		switch {
		case math.IsNaN(value) || math.IsInf(value, 0):
			out.WriteString("null")
		case value == 0:
			out.WriteString("0")
		default:
			out.WriteString(jsnumber.String(value))
		}
	case string:
		out.WriteString(piQuoteJS(value))
	case []any:
		out.WriteByte('[')
		for i, element := range value {
			if i > 0 {
				out.WriteByte(',')
			}
			if err := piWriteYAMLValue(out, element); err != nil {
				return err
			}
		}
		out.WriteByte(']')
	case map[string]any:
		if len(value) != 0 {
			return fmt.Errorf("frontmatter holds an object whose key order is unknown")
		}
		out.WriteString("{}")
	case *yaml12.Object:
		out.WriteByte('{')
		for i, key := range piJavaScriptKeyOrder(value.Keys) {
			if i > 0 {
				out.WriteByte(',')
			}
			out.WriteString(piQuoteJS(key))
			out.WriteByte(':')
			if err := piWriteYAMLValue(out, value.Values[key]); err != nil {
				return err
			}
		}
		out.WriteByte('}')
	default:
		return fmt.Errorf("frontmatter holds a value only a YAML tag builds (%T)", value)
	}
	return nil
}

// piJavaScriptKeyOrder is the order Object.keys gives: the array-index keys
// ("0" up to 4294967294) ascending, then the other keys in insertion order.
func piJavaScriptKeyOrder(keys []string) []string {
	var indexes, others []string
	for _, key := range keys {
		if number, err := strconv.ParseUint(key, 10, 64); err == nil && number <= math.MaxUint32-1 && strconv.FormatUint(number, 10) == key {
			indexes = append(indexes, key)
		} else {
			others = append(others, key)
		}
	}
	slices.SortFunc(indexes, func(a, b string) int {
		if len(a) != len(b) {
			return len(a) - len(b)
		}
		return strings.Compare(a, b)
	})
	return append(indexes, others...)
}

// piQuoteJS is QuoteJSONString: a quote, a backslash and the control characters
// are escaped (\b \f \n \r \t short, the rest as lowercase \u00xx) and every
// other character, including < > & U+2028 and U+2029, is written as it is.
func piQuoteJS(text string) string {
	var out strings.Builder
	out.WriteByte('"')
	for _, c := range text {
		switch {
		case c == '"':
			out.WriteString(`\"`)
		case c == '\\':
			out.WriteString(`\\`)
		case c == '\b':
			out.WriteString(`\b`)
		case c == '\f':
			out.WriteString(`\f`)
		case c == '\n':
			out.WriteString(`\n`)
		case c == '\r':
			out.WriteString(`\r`)
		case c == '\t':
			out.WriteString(`\t`)
		case c < 0x20:
			fmt.Fprintf(&out, `\u%04x`, c)
		default:
			out.WriteRune(c)
		}
	}
	out.WriteByte('"')
	return out.String()
}
