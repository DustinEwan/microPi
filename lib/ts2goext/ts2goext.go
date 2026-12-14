// Package ts2goext is the generic host bridge for ts2go-generated Pi
// extensions. Generated Go libraries lower every `__ts2goHost_*` declaration
// to a call on the configured host import; passing that import to Build lets
// one generated artifact run as an ordinary Pi subprocess extension, with the
// same SDK socket, events, commands and source provenance as any other
// installed extension.
package ts2goext

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/DustinEwan/ts2go/runtime/tsgo"
	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// TS2GO_HOST_ABI_VERSION is the fingerprint of the "micropi/v1" ABI. ts2go
// generated code asserts this matches its own compile-time fingerprint.
const TS2GO_HOST_ABI_VERSION uint64 = 2142995123319513864

type state struct {
	mu               sync.Mutex
	ext              *sdk.Extension
	commandArgs      string
	commandName      string
	eventName        string
	toolName         string
	toolArgs         string
	toolResult       string
	prompt           string
	agentStart       time.Time
	usage            map[string]any
	events           map[string]bool
	commandCalls     map[string]tsgo.Value
	eventCalls       map[string]tsgo.Value
	shortcutCalls    map[string]tsgo.Value
	toolCalls        map[string]tsgo.Value
	messageCalls     map[string]tsgo.Value
	entryCalls       map[string]tsgo.Value
	renderArgs       string
	renderOptions    string
	renderWidth      int
	renderResult     string
}

var current sync.Map // context.Context -> *state

func stateOf(ctx context.Context) *state {
	if s, ok := current.Load(ctx); ok {
		return s.(*state)
	}
	return &state{}
}

func withState(ctx context.Context, s *state) context.Context { //nolint:revive // caller-owned context
	current.Store(ctx, s)
	return ctx
}

func txt(v tsgo.Value) string  { return v.GoString() }
func num(v tsgo.Value) float64 { return v.ToNumber() }

func strval(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int:
		return strconv.Itoa(x)
	case bool:
		return strconv.FormatBool(x)
	case nil:
		return ""
	default:
		data, _ := json.Marshal(x)
		return string(data)
	}
}

func boolv(b bool) tsgo.Value  { return tsgo.Bool(b) }
func strv(s string) tsgo.Value { return tsgo.String(s) }

// SetExtension binds the SDK extension used by the host calls. Generated main
// programs call it before sdk.Extension.Run.
func SetExtension(ext *sdk.Extension) {
	withState(context.Background(), &state{ext: ext, usage: map[string]any{}})
}

// Install registers every micropi/v1 host call on e. It must be called before
// generated registration functions run so host.RegisterCommand can install
// handlers on the same extension.
func Install(e *sdk.Extension) {
	SetExtension(e)
}

// Notify implements __ts2goHost_notify.
func Notify(message, kind tsgo.Value) tsgo.Value {
	// Contexts are delivered to event and command handlers below; the bridge
	// keeps the current SDK context in a global while a call is active.
	if c, ok := currentContext(); ok {
		c.Notify(txt(message), txt(kind))
	}
	return tsgo.Undefined
}

// RegisterCommand implements __ts2goHost_registerCommand.
func RegisterCommand(name, description tsgo.Value) tsgo.Value {
	ext := stateOf(context.Background()).ext
	if ext == nil {
		return tsgo.Undefined
	}
	e := ext
	cmdName, desc := txt(name), txt(description)
	e.Command(cmdName, desc, func(ctx sdk.Context, args string) error {
		s := stateOf(context.Background())
		if s == nil {
			s = &state{usage: map[string]any{}}
			withState(context.Background(), s)
		}
		s.commandArgs = args
		s.commandName = cmdName
		setActive(ctx)
		defer clearActive()
		dispatch(ctx, cmdName)
		return nil
	})
	return tsgo.Undefined
}

// RegisterShortcut implements __ts2goHost_registerShortcut. The handler is
// stored separately by RegisterShortcutHandler (functions cannot cross the
// JSON boundary), mirroring how registerCommand splits declaration from
// handler. KeyID is Pi's key string ("ctrl+shift+p"), so no marshalling is
// needed beyond the strings.
func RegisterShortcut(key, description tsgo.Value) tsgo.Value {
	ext := stateOf(context.Background()).ext
	if ext == nil {
		return tsgo.Undefined
	}
	e := ext
	shortcutKey, desc := txt(key), txt(description)
	e.Shortcut(shortcutKey, desc, func(ctx sdk.Context) error {
		s := stateOf(context.Background())
		if s == nil {
			return nil
		}
		setActive(ctx)
		defer clearActive()
		handler := callbackStore(s, "shortcut")[shortcutKey]
		if handler.IsUndefined() {
			return nil
		}
		var (
			throwMsg string
			threw    bool
		)
		tsgo.TryCatch(func() {
			tsgo.Call(handler)
		}, func(v tsgo.Value) {
			threw, throwMsg = true, jsErrorMessage(v)
		})
		if threw {
			return errors.New(throwMsg)
		}
		return nil
	})
	return tsgo.Undefined
}

// RegisterShortcutHandler implements __ts2goHost_registerShortcutHandler:
// stores the JS handler RegisterShortcut's shortcut fires.
func RegisterShortcutHandler(key, handler tsgo.Value) tsgo.Value {
	callbackStore(stateOf(context.Background()), "shortcut")[txt(key)] = handler
	return tsgo.Undefined
}

// OnEvent implements __ts2goHost_onEvent. Generated registration functions
// call it for the events they need; GeneratedMain installs the matching SDK
// handlers, which call the exports named by the generated library.
func OnEvent(name tsgo.Value) tsgo.Value {
	s := stateOf(context.Background())
	s.mu.Lock()
	if s.events == nil {
		s.events = map[string]bool{}
	}
	s.events[txt(name)] = true
	s.mu.Unlock()
	return tsgo.Undefined
}

// Events reports the event names a generated library requested.
func Events() []string {
	s := stateOf(context.Background())
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.events))
	for name := range s.events {
		out = append(out, name)
	}
	return out
}

var (
	activeMu      sync.RWMutex
	activeSet     bool
	activeContext sdk.Context
	commandRunner func(ctx sdk.Context, name string) error
	eventRunner   func(ctx sdk.Context, name string, data map[string]any) error
)

func setActive(c sdk.Context) {
	activeMu.Lock()
	activeContext = c
	activeSet = true
	activeMu.Unlock()
}
func clearActive() {
	activeMu.Lock()
	activeContext = sdk.Context{}
	activeSet = false
	activeMu.Unlock()
}
func currentContext() (sdk.Context, bool) {
	activeMu.RLock()
	defer activeMu.RUnlock()
	return activeContext, activeSet
}
func dispatch(ctx sdk.Context, name string) error {
	if commandRunner != nil {
		return commandRunner(ctx, name)
	}
	return nil
}

// SetRunners installs generated-library dispatch hooks. main.go generated by
// the builder supplies functions that call the generated exports.
func SetRunners(command func(ctx sdk.Context, name string) error, event func(ctx sdk.Context, name string, data map[string]any) error) {
	commandRunner, eventRunner = command, event
}

// Getenv implements __ts2goHost_getenv for Pi compat auth checks.
func Getenv(name tsgo.Value) tsgo.Value { return strv(os.Getenv(txt(name))) }

// ModelFind implements __ts2goHost_modelFind: find in ctx.modelRegistry's catalog.
func ModelFind(provider, modelID tsgo.Value) tsgo.Value {
	c, ok := currentContext()
	if !ok {
		return strv("")
	}
	models, err := c.ModelRegistry().GetAll()
	if err != nil {
		return strv("")
	}
	wantProvider, wantModel := txt(provider), txt(modelID)
	for _, model := range models {
		modelProvider, _ := model["provider"].(string)
		if modelProvider == "" {
			if nested, ok := model["provider"].(map[string]any); ok {
				modelProvider, _ = nested["id"].(string)
			}
		}
		id, _ := model["modelId"].(string)
		if id == "" {
			id, _ = model["id"].(string)
		}
		if modelProvider == wantProvider && id == wantModel {
			data, err := json.Marshal(model)
			if err != nil {
				return strv("")
			}
			return strv(string(data))
		}
	}
	return strv("")
}

// ModelStream implements __ts2goHost_modelStream: streamSimple(...).result().
func ModelStream(model, request, options tsgo.Value) tsgo.Value {
	c, ok := currentContext()
	if !ok {
		return strv("{}")
	}
	var modelValue, requestValue, optionsValue map[string]any
	_ = json.Unmarshal([]byte(tsgo.UTF16ToGo(model)), &modelValue)
	_ = json.Unmarshal([]byte(tsgo.UTF16ToGo(request)), &requestValue)
	_ = json.Unmarshal([]byte(tsgo.UTF16ToGo(options)), &optionsValue)
	merged := make(map[string]any, len(requestValue)+len(optionsValue)+1)
	for key, value := range requestValue {
		merged[key] = value
	}
	for key, value := range optionsValue {
		merged[key] = value
	}
	result := c.ModelRegistry().StreamSimple(modelValue, requestValue, optionsValue).Result()
	data, err := json.Marshal(result)
	if err != nil || len(data) == 0 {
		return strv("{}")
	}
	return strv(string(data))
}

// RunEvent dispatches one SDK event to the generated library.
func RunEvent(ctx sdk.Context, name string, data map[string]any) error {
	s := stateOf(context.Background())
	if s == nil {
		s = &state{usage: map[string]any{}}
		withState(context.Background(), s)
	}
	if name == "agent_start" {
		s.agentStart = time.Now()
	}
	if name == "agent_end" {
		s.usage = usageOf(data)
	}
	s.eventName = name
	s.prompt = promptOf(data)
	setActive(ctx)
	defer clearActive()
	if eventRunner != nil {
		return eventRunner(ctx, name, data)
	}
	return nil
}

func usageOf(data map[string]any) map[string]any {
	usage := map[string]any{"input": 0, "output": 0, "cacheRead": 0, "cacheWrite": 0, "totalTokens": 0}
	messages, _ := data["messages"].([]any)
	for _, message := range messages {
		m, ok := message.(map[string]any)
		if !ok || strval(m["role"]) != "assistant" {
			continue
		}
		u, _ := m["usage"].(map[string]any)
		for key := range usage {
			usage[key] = number(usage[key]) + number(u[key])
		}
	}
	return usage
}

func number(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case json.Number:
		n, _ := x.Float64()
		return n
	default:
		return 0
	}
}

func promptOf(data map[string]any) string {
	if prompt, ok := data["prompt"].(string); ok {
		return prompt
	}
	return ""
}

// SetWidget implements __ts2goHost_setWidget.
func SetWidget(key, lines tsgo.Value) tsgo.Value {
	if c, ok := currentContext(); ok {
		text := txt(lines)
		var content any = []string{}
		if text != "" {
			content = strings.Split(text, "\n")
		}
		_ = c.SetWidget(txt(key), content)
	}
	return tsgo.Undefined
}

// SetSessionName implements __ts2goHost_setSessionName.
func SetSessionName(name tsgo.Value) tsgo.Value {
	if c, ok := currentContext(); ok {
		_ = c.SetSessionName(txt(name))
	}
	return tsgo.Undefined
}

// GetSessionName implements __ts2goHost_getSessionName.
func GetSessionName() tsgo.Value {
	if c, ok := currentContext(); ok {
		if name, err := c.GetSessionName(); err == nil && name != nil {
			return strv(*name)
		}
	}
	return strv("")
}

// Editor implements __ts2goHost_editor: the dialog of ctx.ui.editor.
// An undefined prefill is Pi's editor(title) (no prefill member on the wire);
// a confirmed result is the dialog's text and a cancellation is undefined,
// as Pi's editor() resolves it.
func Editor(title, initial tsgo.Value) tsgo.Value {
	c, ok := currentContext()
	if !ok {
		tsgo.Throw(tsgo.Error(notInitializedError))
		return tsgo.Undefined
	}
	var (
		value     any
		confirmed bool
		err       error
	)
	if initial.IsUndefined() || initial.IsNull() {
		value, confirmed, err = c.EditorWithoutPrefill(txt(title))
	} else {
		value, confirmed, err = c.Editor(txt(title), txt(initial))
	}
	if err != nil {
		tsgo.Throw(tsgo.Error(err.Error()))
		return tsgo.Undefined
	}
	if !confirmed {
		return tsgo.Undefined
	}
	if s, ok := value.(string); ok {
		return strv(s)
	}
	return tsgo.Undefined
}

// Input implements __ts2goHost_input: the dialog of ctx.ui.input.
func Input(title, placeholder tsgo.Value) tsgo.Value {
	c, ok := currentContext()
	if !ok {
		tsgo.Throw(tsgo.Error(notInitializedError))
		return tsgo.Undefined
	}
	value, confirmed, err := c.Input(txt(title), txt(placeholder))
	if err != nil {
		tsgo.Throw(tsgo.Error(err.Error()))
		return tsgo.Undefined
	}
	if !confirmed {
		return tsgo.Undefined
	}
	if s, ok := value.(string); ok {
		return strv(s)
	}
	return tsgo.Undefined
}

// Confirm implements __ts2goHost_confirm.
func Confirm(title, message tsgo.Value) tsgo.Value {
	c, ok := currentContext()
	if !ok {
		return boolv(false)
	}
	answer, err := c.Confirm(txt(title), txt(message))
	if err != nil {
		return boolv(false)
	}
	if b, ok := answer.(bool); ok {
		return boolv(b)
	}
	return boolv(false)
}

// CustomTui implements __ts2goHost_customTui. It reports a usable UI as 0 and
// no UI as -1; a generated component can call it to guard custom rendering.
func CustomTui() tsgo.Value {
	if c, ok := currentContext(); ok && c.HasUI() {
		return tsgo.Number(0)
	}
	return tsgo.Number(-1)
}

// Cwd implements __ts2goHost_cwd.
func Cwd() tsgo.Value {
	if c, ok := currentContext(); ok {
		if dir, err := c.SessionManager().GetCwd(); err == nil {
			return strv(dir)
		}
	}
	dir, _ := os.Getwd()
	return strv(dir)
}

// SessionDir implements __ts2goHost_sessionDir.
func SessionDir() tsgo.Value {
	if c, ok := currentContext(); ok {
		if dir, err := c.SessionManager().GetSessionDir(); err == nil {
			return strv(dir)
		}
	}
	return strv("")
}

// SessionEntries implements __ts2goHost_sessionEntries.
func SessionEntries() tsgo.Value {
	if c, ok := currentContext(); ok {
		entries, err := c.GetEntries()
		if err == nil {
			data, _ := json.Marshal(entries)
			return strv(string(data))
		}
	}
	return strv("[]")
}

// Now implements __ts2goHost_now.
func Now() tsgo.Value { return tsgo.Number(float64(time.Now().UnixMilli())) }

// Exec implements __ts2goHost_exec.
func Exec(command, args tsgo.Value) tsgo.Value {
	c, ok := currentContext()
	if !ok {
		return strv("")
	}
	argv := []string{}
	if text := strings.TrimSpace(txt(args)); text != "" {
		argv = strings.Fields(text)
	}
	result, err := c.ExecWithOptions(txt(command), argv, sdk.ExecOptions{})
	if err != nil {
		return strv("")
	}
	return strv(result.Stdout)
}

// FetchText implements __ts2goHost_fetchText.
func FetchText(url tsgo.Value) tsgo.Value {
	response, err := http.Get(txt(url)) //nolint:gosec // extension-supplied URL is the call's purpose
	if err != nil {
		return strv("")
	}
	defer func() { _ = response.Body.Close() }()
	var builder strings.Builder
	buf := make([]byte, 32*1024)
	for {
		n, err := response.Body.Read(buf)
		if n > 0 {
			builder.Write(buf[:n])
		}
		if err != nil {
			break
		}
	}
	return strv(builder.String())
}

// ReadFile implements __ts2goHost_readFile.
func ReadFile(path tsgo.Value) tsgo.Value {
	data, err := os.ReadFile(txt(path))
	if err != nil {
		return strv("")
	}
	return strv(string(data))
}

// WriteFile implements __ts2goHost_writeFile.
func WriteFile(path, content tsgo.Value) tsgo.Value {
	_ = os.WriteFile(txt(path), []byte(txt(content)), 0o644)
	return tsgo.Undefined
}

// FileExists implements __ts2goHost_fileExists.
func FileExists(path tsgo.Value) tsgo.Value {
	_, err := os.Stat(txt(path))
	return boolv(err == nil)
}

// Basename implements __ts2goHost_basename.
func Basename(path tsgo.Value) tsgo.Value { return strv(filepath.Base(txt(path))) }

// Join implements __ts2goHost_join.
func Join(a, b tsgo.Value) tsgo.Value { return strv(filepath.Join(txt(a), txt(b))) }

// PromptCapture implements __ts2goHost_promptCapture.
func PromptCapture() tsgo.Value { return strv(stateOf(activeCtx()).prompt) }

// CurrentUserText implements __ts2goHost_currentUserText.
func CurrentUserText() tsgo.Value { return PromptCapture() }

func activeCtx() context.Context { return context.Background() }

// PromptMatch implements __ts2goHost_promptMatch.
func PromptMatch(text tsgo.Value) tsgo.Value {
	prompt := txt(text)
	if prompt == "" {
		prompt = stateOf(activeCtx()).prompt
	}
	index := strings.Index(prompt, "github.com/")
	if index < 0 {
		return strv("")
	}
	return strv(prompt[index:])
}

// CommandArgs implements __ts2goHost_commandArgs.
func CommandArgs() tsgo.Value {
	c, ok := currentContext()
	if ok {
		_ = c
		if s := stateOf(context.Background()); s != nil {
			return strv(s.commandArgs)
		}
	}
	return strv("")
}

// AgentElapsedMs implements __ts2goHost_agentElapsedMs.
func AgentElapsedMs() tsgo.Value {
	s := stateOf(activeCtx())
	if s.agentStart.IsZero() {
		return tsgo.Number(0)
	}
	return tsgo.Number(float64(time.Since(s.agentStart).Milliseconds()))
}

// AgentUsage implements __ts2goHost_agentUsage.
func AgentUsage() tsgo.Value {
	data, _ := json.Marshal(stateOf(activeCtx()).usage)
	return strv(string(data))
}

// HasUI implements __ts2goHost_hasUI.
func HasUI() tsgo.Value {
	c, ok := currentContext()
	return boolv(ok && c.HasUI())
}

// PerformanceNow implements __ts2goHost_performanceNow.
func PerformanceNow() tsgo.Value { return tsgo.Number(float64(time.Now().UnixNano()) / 1e6) }

// PathResolve implements __ts2goHost_pathResolve.
func PathResolve(base, path tsgo.Value) tsgo.Value {
	root := txt(base)
	if root == "" {
		if c, ok := currentContext(); ok {
			if dir, err := c.SessionManager().GetCwd(); err == nil {
				root = dir
			}
		}
	}
	if root == "" {
		dir, _ := os.Getwd()
		root = dir
	}
	p := txt(path)
	if !filepath.IsAbs(p) {
		p = filepath.Join(root, p)
	}
	return strv(filepath.Clean(p))
}

// PathIsAbsolute implements __ts2goHost_pathIsAbsolute.
func PathIsAbsolute(path tsgo.Value) tsgo.Value { return boolv(filepath.IsAbs(txt(path))) }

// Homedir implements __ts2goHost_homedir.
func Homedir() tsgo.Value {
	dir, _ := os.UserHomeDir()
	return strv(dir)
}

// DecodeBase64 implements __ts2goHost_decodeBase64.
func DecodeBase64(text tsgo.Value) tsgo.Value {
	data, err := base64.StdEncoding.DecodeString(txt(text))
	if err != nil {
		return strv("")
	}
	return strv(string(data))
}

// ObjectAssign implements __ts2goHost_objectAssign, used by the bridge's
// object-spread lowering. It copies own enumerable properties in JS order.
func ObjectAssign(target, source tsgo.Value) tsgo.Value {
	keys := tsgo.EnumerableKeys(source)
	array := keys.Array()
	if array == nil {
		return target
	}
	for i := range array.Len() {
		key := array.Get(i)
		tsgo.Set(target, key, tsgo.Get(source, key))
	}
	return target
}

// ProcessPlatform implements __ts2goHost_processPlatform.
func ProcessPlatform() tsgo.Value { return strv(runtime.GOOS) }

// ExecJSON implements __ts2goHost_execJSON. It returns the full SDK exec
// result as a JSON string, unlike Exec's stdout-only convenience form.
func ExecJSON(command, args tsgo.Value) tsgo.Value {
	c, ok := currentContext()
	if !ok {
		return strv(`{"code":1,"stdout":"","stderr":"extension context unavailable"}`)
	}
	argv := []string{}
	if text := strings.TrimSpace(txt(args)); text != "" {
		argv = strings.Fields(text)
	}
	result, err := c.ExecWithOptions(txt(command), argv, sdk.ExecOptions{})
	if err != nil {
		data, _ := json.Marshal(map[string]any{"code": 1, "stdout": "", "stderr": err.Error()})
		return strv(string(data))
	}
	data, _ := json.Marshal(map[string]any{"code": result.ExitCode, "stdout": result.Stdout, "stderr": result.Stderr})
	return strv(string(data))
}

// RegisterToolJSON implements __ts2goHost_registerToolJSON. name,
// description, and schema are strings; the schema is JSON. Handler dispatch
// is owned by the generated extension via SetToolRunner.
func RegisterToolJSON(name, description, schema tsgo.Value) tsgo.Value {
	e := stateOf(context.Background()).ext
	if e == nil {
		return tsgo.Undefined
	}
	var parsed sdk.Schema
	if err := json.Unmarshal([]byte(txt(schema)), &parsed); err != nil {
		parsed = sdk.Schema{"type": "object"}
	}
	toolName := txt(name)
	e.Tool(toolName, txt(description), parsed, func(ctx sdk.Context, params map[string]any) (any, error) {
		setActive(ctx)
		defer clearActive()
		s := stateOf(context.Background())
		s.mu.Lock()
		s.toolName = toolName
		s.mu.Unlock()
		data, _ := json.Marshal(params)
		result := DispatchTool(string(data))
		if result == "" {
			// Fallback to legacy sidecar toolRunner.
			if toolRunner != nil {
				return nil, toolRunner(ctx, toolName, string(data))
			}
			return map[string]any{}, nil
		}
		// Parse the result JSON and wrap appropriately.
		var raw any
		if err := json.Unmarshal([]byte(result), &raw); err != nil {
			// Not valid JSON — treat as plain string content.
			return map[string]any{"content": result}, nil
		}
		switch v := raw.(type) {
		case nil:
			return map[string]any{}, nil
		case string:
			return map[string]any{"content": v}, nil
		case float64:
			return map[string]any{"content": v}, nil
		case map[string]any:
			if _, hasContent := v["content"]; hasContent {
				return v, nil
			}
			return map[string]any{"content": v}, nil
		default:
			return map[string]any{"content": v}, nil
		}
	})
	return tsgo.Undefined
}

// SwitchSessionAndSend implements __ts2goHost_switchSessionAndSend. It
// switches sessions and sends one custom message through the new context.
func SwitchSessionAndSend(path, customType, content, display tsgo.Value) tsgo.Value {
	c, ok := currentContext()
	if !ok {
		return boolv(false)
	}
	if _, err := c.SwitchSession(txt(path), nil); err != nil {
		return boolv(false)
	}
	trigger := txt(display) == "true"
	if err := c.SendMessage(txt(customType), txt(content), trigger, sdk.SendMessageOptions{TriggerTurn: &trigger}); err != nil {
		return boolv(false)
	}
	return boolv(true)
}

var toolRunner func(ctx sdk.Context, name, params string) error

// SetToolRunner installs the generated tool dispatch hook.
func SetToolRunner(runner func(ctx sdk.Context, name, params string) error) { toolRunner = runner }

// ParseRef, GhMetadata, FetchGistSession, RewriteSessionCwd, and
// SendNoticeToSession are micropi/v1-specific helpers. The generic ABI keeps
// their signatures so generated code links, but leaves them inert; extensions
// that need them use the micropi-specific bridge.
func ParseRef(ref, _ tsgo.Value) tsgo.Value                { return ref }
func GhMetadata(_, _, _ tsgo.Value) tsgo.Value             { return strv("{}") }
func FetchGistSession(ref tsgo.Value) tsgo.Value           { return FetchText(ref) }
func RewriteSessionCwd(raw, _, _ tsgo.Value) tsgo.Value    { return raw }
func SendNoticeToSession(_, _, _, _ tsgo.Value) tsgo.Value { return tsgo.Undefined }

// Run starts the subprocess extension. Generated main programs call it with
// the name from their ts2go config after registering generated exports.
func Run(name string, register func() error) error {
	e := sdk.New(name)
	Install(e)
	if register != nil {
		if err := register(); err != nil {
			return fmt.Errorf("register generated extension: %w", err)
		}
	}
	for _, event := range Events() {
		eventName := event
		e.OnEvent(eventName, func(ctx sdk.Context, data map[string]any) (any, error) {
			return nil, RunEvent(ctx, eventName, data)
		})
	}
	return e.Run()
}
