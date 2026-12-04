// Package host implements the ts2go host-call bridge for µPi's compiled-in
// TypeScript-derived extensions. Generated Go calls these functions with
// tsgo.Value arguments; the bridge maps them onto coding/extension.API.
package host

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	osexec "os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/MichaelKinsy/PiG/ai"
	"github.com/MichaelKinsy/PiG/coding/extension"
	"github.com/MichaelKinsy/PiG/tui"
	"github.com/dusti/ts2go/runtime/tsgo"
)

// TS2GO_HOST_ABI_VERSION is the fingerprint of the ABI string in ts2go.json.
// Generated code asserts equality with its own fingerprint at compile time.
const TS2GO_HOST_ABI_VERSION uint64 = 2142995123319513864

var extensionAPI extension.API // set by Factory before generated registrations run

func ctxOf(v tsgo.Value) context.Context { return activeContext }

type env struct {
	api         extension.API
	commandArgs string
	prompt      string
	start       time.Time
	usage       ai.Usage
	mu          sync.Mutex
}

var current sync.Map // context.Context -> *env

func withEnv(ctx context.Context, e *env) context.Context { //nolint:revive // caller-owned context
	current.Store(ctx, e)
	return ctx
}

func envOf(ctx context.Context) *env {
	if e, ok := current.Load(ctx); ok {
		return e.(*env)
	}
	return &env{}
}

func str(v tsgo.Value) string  { return v.GoString() }
func num(v tsgo.Value) float64 { return v.ToNumber() }

func object(pairs map[string]any) tsgo.Value {
	o := tsgo.NewObject()
	for k, v := range pairs {
		tsgo.Set(o, tsgo.String(k), toValue(v))
	}
	return o
}

func toValue(v any) tsgo.Value {
	switch x := v.(type) {
	case string:
		return tsgo.String(x)
	case float64:
		return tsgo.Number(x)
	case int:
		return tsgo.Number(float64(x))
	case bool:
		return tsgo.Bool(x)
	case tsgo.Value:
		return x
	case nil:
		return tsgo.Undefined
	default:
		data, _ := json.Marshal(x)
		return tsgo.String(string(data))
	}
}

// Notify implements __ts2goHost_notify.
func Notify(message, kind tsgo.Value) tsgo.Value {
	ui, err := extension.FromContext(ctxOf(message)).UI()
	if err == nil {
		ui.Notify(str(message), str(kind))
	}
	return tsgo.Undefined
}

// NotifyError is retained for generated code that names the error variant.
func NotifyError(message tsgo.Value) tsgo.Value { return Notify(message, tsgo.String("error")) }

// RegisterCommand implements the low-level command registration call used by
// generated entrypoints. Values carry name and description; the actual Go
// handler dispatches by name from Factory.
func RegisterCommand(name, description tsgo.Value) tsgo.Value {
	if extensionAPI != nil {
		installCommand(extensionAPI, str(name), str(description))
	}
	return tsgo.Undefined
}

func installCommand(api extension.API, name, description string) {
	api.RegisterCommand(name, extension.CommandOptions{
		Description: description,
		Handler: func(ctx context.Context, args string) error {
			e := envOf(ctx)
			e.commandArgs = args
			e.mu.Lock()
			ctx = withEnv(ctx, e)
			e.mu.Unlock()
			return dispatchCommand(ctx, name)
		},
	})
}

// OnEvent registers a no-op marker for events; actual handlers are installed
// by Factory, which dispatches to the generated functions.
func OnEvent(name tsgo.Value) tsgo.Value { return tsgo.Undefined }

func dispatchCommand(ctx context.Context, name string) error {
	if factoryDispatch != nil {
		Dispatch(ctx, name)
	}
	return nil
}

// SetWidget installs a text widget from newline-separated lines.
func SetWidget(key, lines tsgo.Value) tsgo.Value {
	c := extension.FromContext(ctxOf(key))
	ui, err := c.UI()
	if err != nil {
		return tsgo.Undefined
	}
	text := str(lines)
	var content []string
	if text != "" {
		content = strings.Split(text, "\n")
	}
	ui.SetWidget(str(key), content, nil)
	return tsgo.Undefined
}

func SetSessionName(name tsgo.Value) tsgo.Value {
	if extensionAPI != nil {
		extensionAPI.SetSessionName(str(name))
	}
	return tsgo.Undefined
}

func GetSessionName() tsgo.Value {
	if extensionAPI == nil {
		return tsgo.String("")
	}
	return tsgo.String(extensionAPI.GetSessionName())
}

func Confirm(title, message tsgo.Value) tsgo.Value {
	ui, err := extension.FromContext(activeContext).UI()
	if err != nil {
		return tsgo.Bool(false)
	}
	ok, err := ui.Confirm(context.Background(), str(title), str(message), extension.ExtensionUIDialogOptions{})
	if err != nil {
		return tsgo.Bool(false)
	}
	return tsgo.Bool(ok)
}

type textComponent struct{}

func (textComponent) Render(int) []string { return []string{""} }
func (textComponent) Invalidate()         {}
func (textComponent) Dispose()            {}

func CustomTui() tsgo.Value {
	c := extension.FromContext(ctxOf(tsgo.Undefined))
	ui, err := c.UI()
	if err != nil {
		return tsgo.Number(-1)
	}
	var redraws int
	_, err = ui.Custom(context.Background(), extension.CustomFactory(func(host tui.TUI, _ *tui.Theme, _ extension.KeybindingsManager, done func(any)) (extension.DisposableComponent, error) {
		redraws = host.FullRedraws()
		done(nil)
		return textComponent{}, nil
	}), nil)
	if err != nil {
		return tsgo.Number(-1)
	}
	return tsgo.Number(float64(redraws))
}

func Cwd() tsgo.Value {
	cwd, err := extension.FromContext(ctxOf(tsgo.Undefined)).CWD()
	if err != nil {
		return tsgo.String("")
	}
	return tsgo.String(cwd)
}

func SessionDir() tsgo.Value {
	sm, err := extension.FromContext(ctxOf(tsgo.Undefined)).SessionManager()
	if err != nil {
		return tsgo.String("")
	}
	return tsgo.String(sm.GetSessionDir())
}

func SessionEntries() tsgo.Value {
	sm, err := extension.FromContext(ctxOf(tsgo.Undefined)).SessionManager()
	if err != nil {
		return tsgo.String("[]")
	}
	data, _ := json.Marshal(sm.GetEntries())
	return tsgo.String(string(data))
}

func Now() tsgo.Value { return tsgo.Number(float64(time.Now().UnixMilli())) }

func Exec(command, args tsgo.Value) tsgo.Value {
	var argv []string
	if text := str(args); text != "" {
		_ = json.Unmarshal([]byte(text), &argv)
	}
	out, err := osexec.Command(str(command), argv...).Output()
	if err != nil {
		return tsgo.String("")
	}
	return tsgo.String(string(out))
}

func FetchText(url tsgo.Value) tsgo.Value {
	resp, err := http.Get(str(url))
	if err != nil {
		return tsgo.String("")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return tsgo.String("")
	}
	var b strings.Builder
	buf := make([]byte, 32*1024)
	for {
		n, readErr := resp.Body.Read(buf)
		b.Write(buf[:n])
		if readErr != nil {
			break
		}
	}
	return tsgo.String(b.String())
}

func ReadFile(path tsgo.Value) tsgo.Value {
	data, err := os.ReadFile(str(path))
	if err != nil {
		return tsgo.String("")
	}
	return tsgo.String(string(data))
}

func WriteFile(path, content tsgo.Value) tsgo.Value {
	_ = os.WriteFile(str(path), []byte(str(content)), 0o644)
	return tsgo.Undefined
}

func FileExists(path tsgo.Value) tsgo.Value {
	_, err := os.Stat(str(path))
	return tsgo.Bool(err == nil)
}

func Basename(path tsgo.Value) tsgo.Value { return tsgo.String(filepath.Base(str(path))) }
func Join(a, b tsgo.Value) tsgo.Value     { return tsgo.String(filepath.Join(str(a), str(b))) }

func PromptCapture() tsgo.Value {
	return tsgo.String(envOf(activeContext).prompt)
}

func CurrentUserText() tsgo.Value {
	sm, err := extension.FromContext(ctxOf(tsgo.Undefined)).SessionManager()
	if err != nil {
		return tsgo.String("")
	}
	for _, entry := range sm.GetEntries() {
		if m, ok := entry.(interface{ MessageRole() string }); ok && m.MessageRole() == "user" {
			data, _ := json.Marshal(entry)
			return tsgo.String(string(data))
		}
	}
	return tsgo.String("")
}

func PromptMatch(text tsgo.Value) tsgo.Value {
	value := str(text)
	patterns := []struct{ kind, prefix string }{
		{"pr", "You are given one or more GitHub PR URLs:"},
		{"issue", "Analyze GitHub issue(s):"},
		{"advisory", "Update a GitHub security advisory for publication:"},
	}
	for _, p := range patterns {
		if i := strings.Index(value, p.prefix); i >= 0 {
			rest := strings.TrimSpace(strings.SplitN(value[i+len(p.prefix):], "\n", 2)[0])
			if rest != "" {
				return tsgo.String(fmt.Sprintf(`{"kind":%q,"target":%q}`, p.kind, rest))
			}
		}
	}
	return tsgo.String("")
}

func GhMetadata(kind, target, cwd tsgo.Value) tsgo.Value {
	args := []string{"pr", "view", str(target), "--json", "title,author"}
	if str(kind) == "issue" {
		args = []string{"issue", "view", str(target), "--json", "title,author"}
	}
	out := Exec(tsgo.String("gh"), tsgo.String(mustJSON(args)))
	if !out.IsNull() && str(out) != "" {
		return out
	}
	return tsgo.String("")
}

func mustJSON(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}

func ParseRef(ref, cwd tsgo.Value) tsgo.Value {
	value := strings.TrimSpace(str(ref))
	if strings.HasSuffix(value, ".jsonl") || strings.HasSuffix(value, ".html") {
		if !filepath.IsAbs(value) {
			value = filepath.Join(str(cwd), value)
		}
		return tsgo.String(mustJSON(map[string]string{"type": "file", "path": value}))
	}
	if strings.HasPrefix(value, "https://gist.github.com/") {
		parts := strings.Split(value, "/")
		for _, p := range parts {
			if len(p) >= 20 && isHex(p) {
				return tsgo.String(mustJSON(map[string]string{"type": "gist", "id": p}))
			}
		}
	}
	if strings.HasPrefix(value, "https://pi.dev/session/#") {
		id := strings.TrimPrefix(value, "https://pi.dev/session/#")
		if len(id) >= 20 && isHex(id) {
			return tsgo.String(mustJSON(map[string]string{"type": "gist", "id": id}))
		}
	}
	if len(value) >= 20 && isHex(value) {
		return tsgo.String(mustJSON(map[string]string{"type": "gist", "id": value}))
	}
	return tsgo.String("")
}

func isHex(s string) bool {
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func FetchGistSession(ref tsgo.Value) tsgo.Value {
	var parsed struct {
		Type string `json:"type"`
		ID   string `json:"id"`
		Path string `json:"path"`
	}
	_ = json.Unmarshal([]byte(str(ref)), &parsed)
	var raw string
	switch parsed.Type {
	case "gist":
		body := FetchText(tsgo.String("https://api.github.com/gists/" + parsed.ID))
		raw = str(body)
	case "file":
		raw = str(ReadFile(tsgo.String(parsed.Path)))
	default:
		return tsgo.String("")
	}
	if raw == "" {
		return tsgo.String("")
	}
	if strings.Contains(raw, "<script id=\"session-data\"") {
		raw = extractSessionData(raw)
	}
	lines := strings.Split(raw, "\n")
	if len(lines) == 0 {
		return tsgo.String("")
	}
	var header struct {
		ID   string `json:"id"`
		Cwd  string `json:"cwd"`
		Type string `json:"type"`
	}
	_ = json.Unmarshal([]byte(lines[0]), &header)
	if header.ID == "" {
		header.ID = parsed.ID
	}
	name := parsed.ID + ".jsonl"
	notice := ""
	if header.Cwd != "" && !pathsLookCompatible(header.Cwd, cwdString()) {
		notice = "Session was recorded in a different working directory; paths may need adjustment."
	}
	return tsgo.String(mustJSON(map[string]string{
		"id": header.ID, "cwd": header.Cwd, "jsonl": raw, "name": name, "notice": notice,
	}))
}

func extractSessionData(html string) string {
	key := `<script id="session-data" type="application/json">`
	i := strings.Index(html, key)
	if i < 0 {
		return html
	}
	start := i + len(key)
	end := strings.Index(html[start:], "</script>")
	if end < 0 {
		return html
	}
	return html[start : start+end]
}

func cwdString() string { cwd, _ := os.Getwd(); return cwd }

func pathsLookCompatible(a, b string) bool {
	return filepath.ToSlash(strings.TrimRight(a, "/\\")) == filepath.ToSlash(strings.TrimRight(b, "/\\"))
}

func RewriteSessionCwd(raw, source, target tsgo.Value) tsgo.Value {
	out := strings.ReplaceAll(str(raw), str(source), str(target))
	out = strings.ReplaceAll(out, strings.ReplaceAll(str(source), "/", "\\"), strings.ReplaceAll(str(target), "/", "\\"))
	return tsgo.String(out)
}

func SendNoticeToSession(path, notice, sourceCwd, targetCwd tsgo.Value) tsgo.Value {
	_ = notice
	_ = sourceCwd
	_ = targetCwd
	cc := extension.CommandContextFromContext(context.Background())
	if cc != nil {
		_, _ = cc.SwitchSession(str(path), &extension.SwitchSessionOptions{})
	}
	return tsgo.Undefined
}

func AgentElapsedMs() tsgo.Value {
	return tsgo.Number(float64(time.Since(envOf(activeContext).start).Milliseconds()))
}

func AgentUsage() tsgo.Value {
	e := envOf(activeContext)
	return tsgo.String(mustJSON(map[string]int{
		"input": e.usage.Input, "output": e.usage.Output, "cacheRead": e.usage.CacheRead,
		"cacheWrite": e.usage.CacheWrite, "totalTokens": e.usage.TotalTokens,
	}))
}

func registerCommand(name, description tsgo.Value) tsgo.Value {
	return RegisterCommand(name, description)
}
func exec(command, args tsgo.Value) tsgo.Value     { return Exec(command, args) }
func notify(message, kind tsgo.Value) tsgo.Value   { return Notify(message, kind) }
func onEvent(name tsgo.Value) tsgo.Value           { return OnEvent(name) }
func setWidget(key, lines tsgo.Value) tsgo.Value   { return SetWidget(key, lines) }
func setSessionName(name tsgo.Value) tsgo.Value    { return SetSessionName(name) }
func getSessionName() tsgo.Value                   { return GetSessionName() }
func customTui() tsgo.Value                        { return CustomTui() }
func confirm(title, message tsgo.Value) tsgo.Value { return Confirm(title, message) }
func CommandArgs() tsgo.Value {
	e := envOf(activeContext)
	return tsgo.String(e.commandArgs)
}
func cwd() tsgo.Value                                    { return Cwd() }
func sessionDir() tsgo.Value                             { return SessionDir() }
func sessionEntries() tsgo.Value                         { return SessionEntries() }
func now() tsgo.Value                                    { return Now() }
func fetchText(url tsgo.Value) tsgo.Value                { return FetchText(url) }
func readFile(path tsgo.Value) tsgo.Value                { return ReadFile(path) }
func writeFile(path, content tsgo.Value) tsgo.Value      { return WriteFile(path, content) }
func fileExists(path tsgo.Value) tsgo.Value              { return FileExists(path) }
func basename(path tsgo.Value) tsgo.Value                { return Basename(path) }
func join(a, b tsgo.Value) tsgo.Value                    { return Join(a, b) }
func promptMatch(text tsgo.Value) tsgo.Value             { return PromptMatch(text) }
func promptCapture() tsgo.Value                          { return PromptCapture() }
func currentUserText() tsgo.Value                        { return CurrentUserText() }
func ghMetadata(kind, target, dir tsgo.Value) tsgo.Value { return GhMetadata(kind, target, dir) }
func parseRef(ref, dir tsgo.Value) tsgo.Value            { return ParseRef(ref, dir) }
func fetchGistSession(ref tsgo.Value) tsgo.Value         { return FetchGistSession(ref) }
func rewriteSessionCwd(raw, source, target tsgo.Value) tsgo.Value {
	return RewriteSessionCwd(raw, source, target)
}
func sendNoticeToSession(path, notice, source, target tsgo.Value) tsgo.Value {
	return SendNoticeToSession(path, notice, source, target)
}
func agentElapsedMs() tsgo.Value                { return AgentElapsedMs() }
func agentUsage() tsgo.Value                    { return AgentUsage() }
func notifyError(message tsgo.Value) tsgo.Value { return NotifyError(message) }

var factoryDispatch func(context.Context, string)
var activeContext context.Context = context.Background()

func SetFactory(fn func(context.Context, string)) { factoryDispatch = fn }

func Dispatch(ctx context.Context, name string) {
	activeContext = ctx
	if factoryDispatch != nil {
		factoryDispatch(ctx, name)
	}
}

func SetAPI(api extension.API) { extensionAPI = api }

func SetPrompt(ctx context.Context, prompt string) {
	envOf(ctx).prompt = prompt
}

func MarkAgentStart() {
	e := envOf(activeContext)
	e.start = time.Now()
}

func SetAgentState(ctx context.Context, start time.Time, usage ai.Usage) {
	e := envOf(ctx)
	e.start = start
	e.usage = usage
}
