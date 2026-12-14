package subprocess

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// T6: the regex stub-synthesis pipeline is gone. These tests pin the behavior
// of the shared lowering passes the pisdk shim path (synthesizePiSDKBridge)
// still applies: default-export factory binding, local .js -> .ts specifiers,
// ui.custom generic erasure, and Error construction. The old pipeline's stub
// files, value stubs, and theme/TUI/tool-method/buffer rewriting are gone;
// the embedded lib/ts2goext/pisdk shim modules supply that surface instead.

func TestTs2goBridgeRewritesNamedAsyncDefaultExport(t *testing.T) {
	dir := t.TempDir()
	entry := "index.ts"
	source := `import type { ExtensionAPI, SlashCommandInfo } from "@earendil-works/pi-coding-agent";
export default async function myExtension(pi: ExtensionAPI): Promise<void> {
  let info: SlashCommandInfo | null = null;
  pi.registerCommand("ping", { description: "ping", handler: async (args, ctx) => { ctx.ui.notify(args, "info"); } });
}
`
	writeBridgeSource(t, dir, entry, source)
	if err := synthesizePiSDKBridge(dir, entry); err != nil {
		t.Fatalf("synthesizePiSDKBridge: %v", err)
	}

	staged := readBridgeFile(t, dir, entry)
	if strings.Contains(staged, "export default") {
		t.Fatalf("staged source still has a default export:\n%s", staged)
	}
	if !strings.Contains(staged, "const __pi_extension = async function myExtension(") {
		t.Fatalf("named async factory was not bound:\n%s", staged)
	}
	if !strings.HasSuffix(strings.TrimSpace(staged), "export function Event(): void { __pi_dispatchEvent(); }") {
		t.Fatalf("staged source does not end with Register/Command/Event exports")
	}

	cfg := readBridgeConfig(t, dir)
	if cfg["register"] != "Register" {
		t.Fatalf("register = %v, want Register", cfg["register"])
	}
	aliases, ok := cfg["moduleAliases"].(map[string]any)
	if !ok || aliases["@earendil-works/pi-coding-agent"] != piSDKShimDir+"/pi_coding_agent.ts" {
		t.Fatalf("moduleAliases = %v", cfg["moduleAliases"])
	}
	decls, ok := cfg["hostDeclarations"].(map[string]any)
	if !ok {
		t.Fatalf("hostDeclarations missing: %v", cfg)
	}
	for _, name := range []string{"registerCommandHandler", "registerToolHandler", "registerEventHandler", "notify", "sessionEntries", "agentUsage", "setSessionName"} {
		if _, ok := decls[name]; !ok {
			t.Errorf("hostDeclarations missing %q", name)
		}
	}
	for _, name := range []string{"registerCommandHandler", "registerToolHandler", "registerEventHandler"} {
		decl, ok := decls[name].(map[string]any)
		if !ok || decl["callbackOwner"] != "caller" {
			t.Errorf("hostDeclarations[%q] = %v, want caller-owned callback", name, decls[name])
		}
	}
}

// TestTs2goBridgeShimMethodCallsDeclaredHostFunction pins the host contract of
// the embedded shim modules: the staged _pisdk modules call the __ts2goHost_*
// functions and the build config declares every one of them, so the compiler
// can resolve the shim sources.
func TestTs2goBridgeShimMethodCallsDeclaredHostFunction(t *testing.T) {
	dir := t.TempDir()
	entry := "index.ts"
	writeBridgeSource(t, dir, entry, "export default function (pi: any): void {}\n")
	if err := synthesizePiSDKBridge(dir, entry); err != nil {
		t.Fatalf("synthesizePiSDKBridge: %v", err)
	}

	agent := readBridgeFile(t, dir, piSDKShimDir+"/pi_coding_agent.ts")
	if !strings.Contains(agent, "getEntries(): any[] { return JSON.parse(__ts2goHost_sessionEntries()); }") {
		t.Fatalf("session manager shim does not call host sessionEntries")
	}
	if !strings.Contains(agent, "setSessionName(name: string): void { __ts2goHost_setSessionName(name); }") {
		t.Fatalf("UI shim does not call host setSessionName")
	}
	staged := readBridgeFile(t, dir, entry)
	if !strings.Contains(staged, "declare const performance: { now(): number };") {
		t.Fatalf("staged source does not declare ambient performance")
	}
	cfg := readBridgeConfig(t, dir)
	decls, ok := cfg["hostDeclarations"].(map[string]any)
	if !ok {
		t.Fatalf("hostDeclarations missing: %v", cfg)
	}
	for _, name := range []string{"sessionEntries", "setSessionName", "getSessionName", "confirm", "customTui", "hasUI", "agentElapsedMs", "agentUsage", "execJSON", "fetchText", "pathResolve"} {
		decl, ok := decls[name].(map[string]any)
		if !ok || !strings.HasPrefix(decl["ts"].(string), "declare function __ts2goHost_"+name+"(") {
			t.Errorf("hostDeclarations[%q] = %v", name, decls[name])
		}
	}
}

// TestTs2goBridgeHostMethodBridges covers the T32 bucket-A surface: the host
// methods extensions call must (a) exist on the staged pisdk shim classes and
// (b) be extracted into hostDeclarations so the compiler resolves them.
func TestTs2goBridgeHostMethodBridges(t *testing.T) {
	dir := t.TempDir()
	entry := "index.ts"
	writeBridgeSource(t, dir, entry, "export default function (pi: any): void {}\n")
	if err := synthesizePiSDKBridge(dir, entry); err != nil {
		t.Fatalf("synthesizePiSDKBridge: %v", err)
	}

	agent := readBridgeFile(t, dir, piSDKShimDir+"/pi_coding_agent.ts")
	for _, want := range []string{
		"setStatus(key: string, text?: string): void",
		"setEditorText(text: string): void",
		"setTitle(title: string): void",
		"setHiddenThinkingLabel(label: string): void",
		"setWorkingVisible(visible: boolean): void",
		"setWorkingMessage(message: string): void",
		"setWorkingIndicator(options: any): void",
		"setTheme(theme: string): boolean",
		"isIdle(): boolean",
		"shutdown(): void",
		"getContextUsage(): any",
		"getBranch(): any[]",
		"getSessionFile(): string",
		"setThinkingLevel(level: string): void",
		"getThinkingLevel(): string",
		"setLabel(entryID: string, label: string): void",
		"getFlag(name: string): any",
		"getAllTools(): any[]",
		"getActiveTools(): any[]",
		"getCommands(): any[]",
		"appendEntry<T = any>(customType: string, data?: T): void",
		"setActiveTools(tools: string[]): void",
		"setModel(model: any): boolean",
		"complete(model: any, request: any, options?: any): any",
		"hasConfiguredAuth(model: any): boolean",
		// The three members efcda150b's shim deletion silently dropped. They are
		// pinned here because nothing else in the non-short suite fails when the
		// TS declarations regress: pi-dist ships no .d.ts, so TypeScript cannot
		// catch it and the extension only fails at runtime.
		"setEditorComponent(factory: any): void",
		"addAutocompleteProvider(provider: any): void",
		"sendMessage(message: any, options?: any): void",
		// The surface and theme members the shim's deliberate unsupported stubs
		// have since been wired to real impls (lib/ts2goext pi_bridge_surface.go
		// and pi_bridge_theme.go); pinned so a regression back to the stub fails
		// the build-stage gate.
		"setFooter(factory: any): void",
		"setHeader(factory: any): void",
		"editor(title: string, initial?: string): any",
		"input(title: string, placeholder?: string): any",
		"registerShortcut(key: any, options: any): void",
	} {
		if !strings.Contains(agent, want) {
			t.Errorf("staged shim missing method %q", want)
		}
	}

	cfg := readBridgeConfig(t, dir)
	decls, ok := cfg["hostDeclarations"].(map[string]any)
	if !ok {
		t.Fatalf("hostDeclarations missing: %v", cfg)
	}
	for _, name := range []string{
		"setStatus", "clearStatus", "setEditorText", "setTitle", "setHiddenThinkingLabel",
		"setWorkingVisible", "setWorkingMessage", "setWorkingIndicator", "setTheme",
		"isIdle", "shutdown", "getContextUsage", "sessionBranch", "sessionFile",
		"setThinkingLevel", "getThinkingLevel", "setLabel", "getFlag", "getAllTools",
		"getActiveTools", "getCommands", "appendEntry", "setActiveTools", "setModel",
		"modelComplete", "hasConfiguredAuth", "unsupported",
		"setEditorComponent", "addAutocompleteProvider", "sendMessage",
		"setFooterRenderer", "setHeaderRenderer", "themeCall", "editor", "input", "registerShortcut", "registerShortcutHandler",
	} {
		decl, ok := decls[name].(map[string]any)
		if !ok || !strings.HasPrefix(decl["ts"].(string), "declare function __ts2goHost_"+name+"(") {
			t.Errorf("hostDeclarations[%q] = %v", name, decls[name])
		}
	}
}

func TestTs2goBridgeErasesUICustomTypeArguments(t *testing.T) {
	dir := t.TempDir()
	source := `export default function (pi: any): void {
  pi.registerCommand("pick", { description: "pick", handler: (args, ctx) => {
    ctx.ui.custom<void>(() => ({ render: () => {}, handleInput: () => {} }));
    ctx.ui.custom<string>(() => ({ render: () => {} }), { overlay: true });
  } });
}
`
	writeBridgeSource(t, dir, "index.ts", source)
	if err := synthesizePiSDKBridge(dir, "index.ts"); err != nil {
		t.Fatalf("synthesizePiSDKBridge: %v", err)
	}
	staged := readBridgeFile(t, dir, "index.ts")
	if strings.Contains(staged, "ui.custom<") {
		t.Errorf("staged source still has generic ui.custom calls:\n%s", staged)
	}
	if strings.Count(staged, "ctx.ui.custom(") != 2 {
		t.Errorf("expected two erased ui.custom calls:\n%s", staged)
	}
}

func TestTs2goBridgeRewritesErrorConstruction(t *testing.T) {
	dir := t.TempDir()
	source := `export default function (pi: any): void {
  pi.registerCommand("fail", { description: "fail", handler: () => {
    throw new Error("boom");
    throw new Error(` + "`bad ${1}`" + `);
  } });
}
`
	writeBridgeSource(t, dir, "index.ts", source)
	if err := synthesizePiSDKBridge(dir, "index.ts"); err != nil {
		t.Fatalf("synthesizePiSDKBridge: %v", err)
	}
	staged := readBridgeFile(t, dir, "index.ts")
	if !strings.Contains(staged, "class __PiError { message: string; constructor(message: string) { this.message = message; } }") {
		t.Errorf("shim does not declare the plain local error class, and the class must keep the message a bridge reads back off a throw:\n%s", staged)
	}
	if !strings.Contains(staged, "new __PiError(\"boom\")") {
		t.Errorf("Error construction was not rewritten:\n%s", staged)
	}
	if strings.Contains(staged, "new Error(") {
		t.Errorf("staged source still constructs Error:\n%s", staged)
	}
}

func writeBridgeSource(t *testing.T, dir, name, source string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readBridgeFile(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func readBridgeConfig(t *testing.T, dir string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "ts2go.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestSynthesizePiSDKBridgeRewritesPublishedRelativeModules(t *testing.T) {
	dir := t.TempDir()
	entry := "src/index.ts"
	if err := os.MkdirAll(filepath.Join(dir, "src", "settings"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"src/index.ts": `import type { Helper } from "./helper.js";
import { helper } from "./helper.js";
import type { Settings } from "./settings/types.js";
export default function (pi: Pi): void { pi.registerCommand("ping", { description: "ping", handler: () => helper() }); }
`,
		"src/helper.ts":         `export function helper(): number { return 1; }`,
		"src/settings/types.ts": `export type Settings = { value: number };`,
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := synthesizePiSDKBridge(dir, entry); err != nil {
		t.Fatalf("synthesizePiSDKBridge: %v", err)
	}
	staged, err := os.ReadFile(filepath.Join(dir, "src", "index.ts"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"./helper.ts"`, `"./settings/types.ts"`} {
		if !strings.Contains(string(staged), want) {
			t.Errorf("staged source missing %q:\n%s", want, staged)
		}
	}
	config := readBridgeConfig(t, dir)
	include, ok := config["include"].([]any)
	if !ok {
		t.Fatalf("include = %#v, want staged sources", config["include"])
	}
	joined := strings.Join(makeStrings(include), ",")
	for _, want := range []string{"src/index.ts", "src/helper.ts", "src/settings/types.ts"} {
		if !strings.Contains(joined, want) {
			t.Errorf("include %q omits %q", joined, want)
		}
	}
	if config["entry"] != "src/index.ts" {
		t.Fatalf("entry = %v, want src/index.ts", config["entry"])
	}
	options, ok := config["compilerOptions"].(map[string]any)
	if !ok || options["allowImportingTsExtensions"] != true {
		t.Fatalf("compilerOptions = %#v, want allowImportingTsExtensions", config["compilerOptions"])
	}
}

func makeStrings(values []any) []string {
	out := make([]string, len(values))
	for i, value := range values {
		out[i], _ = value.(string)
	}
	return out
}

func TestRewritePiDefaultExportKeepsTSLocalSpecifier(t *testing.T) {
	dir := t.TempDir()
	entry := "index.ts"
	dep := filepath.Join(dir, "impl.ts")
	source := `import impl from "./impl.js";
export default impl;
`
	if err := os.WriteFile(filepath.Join(dir, entry), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dep, []byte("export default function (pi: Pi): void {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := synthesizePiSDKBridge(dir, entry); err != nil {
		t.Fatalf("synthesizePiSDKBridge: %v", err)
	}
	staged := readBridgeFile(t, dir, entry)
	if !strings.Contains(staged, `__pi_extension as impl } from "./impl.ts"`) {
		t.Fatalf("staged local import lost .ts extension:\n%s", staged)
	}
}

func TestTs2goBridgeDefaultReExportFromLocalFactory(t *testing.T) {
	dir := t.TempDir()
	entry := "index.ts"
	if err := os.WriteFile(filepath.Join(dir, "index.ts"), []byte("export * from \"./src/helpers.ts\";\nexport { default } from \"./src/extension.ts\";\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "src", "extension.ts"), []byte("export default function factory(pi: ExtensionAPI): void {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := synthesizePiSDKBridge(dir, entry); err != nil {
		t.Fatalf("synthesizePiSDKBridge: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dir, entry))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "import { __pi_extension } from \"./src/extension.ts\";") {
		t.Fatalf("entry did not bind re-exported factory: %s", string(got))
	}
	dep, err := os.ReadFile(filepath.Join(dir, "src", "extension.ts"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(dep), "export const __pi_extension =") {
		t.Fatalf("dependency factory was not rewritten: %s", string(dep))
	}
}
