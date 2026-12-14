// pi SDK shim: @earendil-works/pi-coding-agent.
//
// T12: the registration classes are ported from the regex pipeline's ambient
// bridge (piAPIShim in builder_ts2go_pi.go) so both paths drive the identical
// __ts2goHost_* ABI with identical semantics. Published types are any-typed
// aliases so existing extensions compile; the real declarations land with T13
// per docs/ts2go-pisdk-shim.md and test/parity/sdk-exports.toml.

declare function __ts2goHost_notify(message: string, kind: string): void;
declare function __ts2goHost_setSessionName(name: string): void;
declare function __ts2goHost_getSessionName(): string;
declare function __ts2goHost_agentElapsedMs(): number;
declare function __ts2goHost_agentUsage(): string;
declare function __ts2goHost_setWidget(key: string, lines: string): void;
declare function __ts2goHost_clearStatus(key: string): void;
declare function __ts2goHost_setStatus(key: string, text: string): void;
declare function __ts2goHost_confirm(title: string, message: string): boolean;
declare function __ts2goHost_customTui(): any;
declare function __ts2goHost_setEditorText(text: string): void;
// Editor-component and autocomplete-provider bridges (lib/ts2goext/pi_bridge_ui.go).
// UI.setEditorComponent and UI.addAutocompleteProvider hand the extension's
// factory to the bridge untouched; the bridge owns the TUI side, wraps the
// factory against the Go editor/provider it installs, and calls the extension's
// callbacks back through tsgo.Call. See the SetEditorComponent and
// AddAutocompleteProvider implementations there.
declare function __ts2goHost_setEditorComponent(factory: any): void;
declare function __ts2goHost_addAutocompleteProvider(factory: any): void;
// __pi_AutocompleteSurface names the members of the provider object a factory
// receives as `current` and returns. It is ambient and unreferenced on purpose:
// the object itself is built by the extension and consumed by the bridge above,
// so there is no runtime to host for this type. It declares the member names so
// a factory that delegates (`current.getSuggestions(...)`) resolves instead of
// being rejected as an unsupported method.
declare class __pi_AutocompleteSurface {
  getSuggestions(...args: any[]): any;
  applyCompletion(...args: any[]): any;
}
declare function __ts2goHost_setTitle(title: string): void;
declare function __ts2goHost_setHiddenThinkingLabel(label: string): void;
declare function __ts2goHost_setWorkingVisible(visible: boolean): void;
declare function __ts2goHost_setWorkingMessage(message: string): void;
declare function __ts2goHost_setWorkingIndicator(options: string): void;
declare function __ts2goHost_setTheme(theme: string): boolean;
declare function __ts2goHost_cwd(): string;
declare function __ts2goHost_isIdle(): boolean;
declare function __ts2goHost_hasUI(): boolean;
declare function __ts2goHost_shutdown(): void;
declare function __ts2goHost_getContextUsage(): string;
declare function __ts2goHost_sessionDir(): string;
declare function __ts2goHost_sessionEntries(): string;
declare function __ts2goHost_sessionBranch(): string;
declare function __ts2goHost_sessionFile(): string;
declare function __ts2goHost_modelFind(provider: string, id: string): string;
declare function __ts2goHost_modelStream(model: string, request: string, options: string): string;
declare function __ts2goHost_modelComplete(model: string, request: string, options: string): string;
declare function __ts2goHost_hasConfiguredAuth(model: string): boolean;
declare function __ts2goHost_getApiKeyAndHeaders(model: string): string;
declare function __ts2goHost_modelRefresh(): string;
declare function __ts2goHost_modelGetError(): string;
declare function __ts2goHost_modelGetAvailable(): string;
declare function __ts2goHost_execJSON(command: string, args: string): string;
declare function __ts2goHost_sendUserMessage(content: string, deliverAs: string): void;
// Custom-message injection (lib/ts2goext/pi_bridge_actions.go SendMessage):
// the bridge takes JSON because the host decodes the message and the options
// object itself rather than a stringified echo.
declare function __ts2goHost_sendMessage(message: string, options: string): void;
declare function __ts2goHost_registerCommand(name: string, description: string): void;
declare function __ts2goHost_registerCommandHandler(name: string, handler: () => void): void;
declare function __ts2goHost_commandArgs(): string;
declare function __ts2goHost_registerToolJSON(name: string, description: string, parameters: string): void;
declare function __ts2goHost_registerToolHandler(name: string, handler: () => void): void;
declare function __ts2goHost_toolArgs(): string;
declare function __ts2goHost_setToolResult(result: string): void;
declare function __ts2goHost_onEvent(event: string): void;
declare function __ts2goHost_registerEventHandler(event: string, handler: () => void): void;
declare function __ts2goHost_setThinkingLevel(level: string): void;
declare function __ts2goHost_getThinkingLevel(): string;
declare function __ts2goHost_setLabel(entryID: string, label: string): void;
declare function __ts2goHost_getFlag(name: string): string;
declare function __ts2goHost_getAllTools(): string;
declare function __ts2goHost_getActiveTools(): string;
declare function __ts2goHost_setActiveTools(tools: string): void;
declare function __ts2goHost_getCommands(): string;
declare function __ts2goHost_appendEntry(customType: string, data: string): void;
declare function __ts2goHost_setModel(model: string): boolean;
declare function __ts2goHost_registerFlag(name: string, options: string): void;
declare function __ts2goHost_registerMessageRenderer(type: string, renderer: () => void): void;
declare function __ts2goHost_registerEntryRenderer(type: string, renderer: () => void): void;
// Footer/header surface bridges (lib/ts2goext/pi_bridge_surface.go). The shim
// calls the factory with the theme proxy on the JS side and hands the resulting
// component to the bridge, which installs its render(width) as the surface
// renderer (sdk.Context.SetFooterRenderer/SetHeaderRenderer).
declare function __ts2goHost_setFooterRenderer(component: any): void;
declare function __ts2goHost_setHeaderRenderer(component: any): void;
// Editor/input dialog bridges (lib/ts2goext/ts2goext.go Editor/Input):
// ctx.ui.editor / ctx.ui.input over sdk.Context.Editor/EditorWithoutPrefill
// and Context.Input; an absent prefill/placeholder is Pi's undefined.
declare function __ts2goHost_editor(title: string, initial?: string): any;
declare function __ts2goHost_input(title: string, placeholder?: string): any;
// Shortcut bridge (lib/ts2goext/ts2goext.go RegisterShortcut/RegisterShortcutHandler):
// pi.registerShortcut over sdk.Extension.Shortcut; the handler crosses the
// boundary as a stored callback, as registerCommand's does.
declare function __ts2goHost_registerShortcut(key: string, description: string): void;
declare function __ts2goHost_registerShortcutHandler(key: string, handler: () => void): void;
declare function __ts2goHost_renderArgs(): string;
declare function __ts2goHost_renderOptions(): string;
declare function __ts2goHost_renderWidth(): number;
declare function __ts2goHost_setRenderResult(lines: string): void;
// __ts2goHost_unsupported reports a member this shim does not serve yet; the
// name is what the extension sees, so it stays exact.
//
// INVENTORY of what still reaches it. Six of the seven members have a faithful
// Go implementation on BOTH sides already: the gap is that this shim never
// calls the bridge, NOT that the capability is missing. Do not read this list
// as "not implemented".
//
//   ui.setFooter         sdk.Context.SetFooter (extensions/sdk/context.go:2064);
//                        host handler ui_bridge.go:1605;
//                        classified host_calls.go:62
//   ui.setHeader         sdk.Context.SetHeader (context.go:2090);
//                        ui_bridge.go:1607; host_calls.go:62
//   ui.editor            sdk.Context.Editor / EditorWithoutPrefill
//                        (context.go:595, 601); ui_bridge.go:1601;
//                        host_calls.go:47; ui_prompt.go:64
//   ui.input             sdk.Context.Input* (context.go:524-589);
//                        ui_bridge.go:1587; host_calls.go:47; ui_prompt.go:63
//   registerShortcut     API.RegisterShortcut (coding/extension/api.go:304) and
//                        coding/extension/shortcut.go
//   theme.*              a full UITheme (extensions/sdk/ui_theme.go: Fg 144,
//                        Bg 157, Style 339), and the palette is already on the
//                        wire: host.go:1856 caches it in connStatePushCache and
//                        host.go:2031 pushes it with every state update. The
//                        shim merely never decodes it.
//
// Only unregisterTool is genuinely absent: no Go implementation exists on
// either side (its only other hit is pi-codemode's runtime/execution.js).
// Serving the six is a scope decision taken above this file, not evidence that
// they are unimplemented.
declare function __ts2goHost_unsupported(name: string): void;
declare function __ts2goHost_homedir(): string;
declare function __ts2goHost_fetchText(url: string): string;
declare function __ts2goHost_readFile(path: string): string;
declare function __ts2goHost_parseFrontmatter(content: string): string;

// Bridge entry points the generated wrapper calls; declared here so they are
// part of the hostDeclarations contract the builder publishes.
declare function __ts2goHost_dispatchCommand(): void;
declare function __ts2goHost_dispatchEvent(): void;

// __ts2goHost_themeCall serves one theme-proxy member. The host renders it
// through the connection's cached palette (sdk.Context.UITheme,
// extensions/sdk/ui_theme.go), so a styled renderer is styled instead of loud.
// `b` carries the member's second argument (the fg/bg token pair's text, or
// the JSON-encoded style options); members with one argument pass "".
declare function __ts2goHost_themeCall(member: string, a: string, b: string): string;

// __pi_unservedTheme is the theme proxy handed to message/entry renderers.
// Every style member is served by __ts2goHost_themeCall; the theme is reachable
// because the host caches the palette per connection (host.go:1856) and pushes
// it with every state update (host.go:2031), and extensions/sdk/ui_theme.go
// carries a faithful UITheme (Fg, Bg, Style). A member the bridge cannot serve
// still fails loudly with a named error instead of silently rendering unstyled.
function __pi_unservedTheme(): any {
  return {
    fg: (color: string, text: string): string => __ts2goHost_themeCall("fg", color, text),
    bg: (color: string, text: string): string => __ts2goHost_themeCall("bg", color, text),
    bold: (text: string): string => __ts2goHost_themeCall("bold", text, ""),
    italic: (text: string): string => __ts2goHost_themeCall("italic", text, ""),
    underline: (text: string): string => __ts2goHost_themeCall("underline", text, ""),
    inverse: (text: string): string => __ts2goHost_themeCall("inverse", text, ""),
    strikethrough: (text: string): string => __ts2goHost_themeCall("strikethrough", text, ""),
    style: (text: string, options: any): string => __ts2goHost_themeCall("style", text, JSON.stringify(options === undefined || options === null ? {} : options)),
    getFgAnsi: (color: string): string => __ts2goHost_themeCall("getFgAnsi", color, ""),
    getBgAnsi: (color: string): string => __ts2goHost_themeCall("getBgAnsi", color, ""),
  };
}

export type Theme = any;
export type Component = any;
export type ToolInfo = any;
export type SlashCommandInfo = any;
export type SlashCommand = any;
export type ModelRoute = any;
export type ModelRouteRequest = any;
export type SessionEntry = any;
export type SessionMessageEntry = any;
export type SessionBeforeSwitchEvent = any;
export type JsonAgentSessionEvent = any;
export type AllEvents = any;
export type AllToolUpdates = any;
export type AssistantMessageEvent = any;
export type BashToolDetails = any;
export type BashToolInput = any;
export type BeforeAgentStartEvent = any;
export type BeforeAgentStartResult = any;
export type BeforeCompactEvent = any;
export type BeforeProviderRequestEvent = any;
export type BeforeProviderRequestResult = any;
export type BashOperations = any;
export type BuildSystemPromptOptions = any;
export type CommandContext = any;
export type CommandContextOperations = any;
export type CustomEditor = any;
export type EditOperations = any;
export type EditToolDetails = any;
export type EditToolInput = any;
export type EntryRenderer = any;
export type Event = any;
export type Extension = any;
export type ExtensionHandler = any;
export type FindOperations = any;
export type FindToolDetails = any;
export type FindToolInput = any;
export type FooterEntryRenderer = any;
export type GetMessagesOptions = any;
export type GrepToolDetails = any;
export type GrepToolInput = any;
export type HeaderEntryRenderer = any;
export type InputRenderer = any;
export type KeybindingsManager = any;
export type LsOperations = any;
export type LsToolDetails = any;
export type LsToolInput = any;
export type MessageEndEvent = any;
export type MessageRenderer = any;
export type MessageUpdateEvent = any;
export type ModelInfo = any;
export type ReadOperations = any;
export type ReadToolDetails = any;
export type ReadToolInput = any;
export type RenderedShellComponent = any;
export type RegisteredTool<T = any, R = any, S = any> = any;
export type Resource = any;
export type ResourceLoader = any;
export type SendMessageOptions = any;
export type StreamFn = any;
export type StreamFunction = any;
export type StreamSimpleOptions = any;
export type SubagentToolDetails = any;
export type SubagentToolInput = any;
export type ThinkingLevel = any;
export type ThinkingLevelChangeEvent = any;
export type Ticker = any;
export type TimelineEntry = any;
export type ToolDefinition<T = any, R = any, S = any> = any;
export type ToolResultEvent = any;
export type ToolUpdateEvent = any;
export type ToolUpdateHandler = any;
export type ToolExecutionMode = any;
export type TurnStartEvent = any;
export type TurnStopEvent = any;
export type UserMessageEvent = any;
export type WriteOperations = any;
export type WriteToolDetails = any;
export type WriteToolInput = any;
export type TruncationResult = any;
export type ProjectTrustEventResult = any;
export type WorkingIndicatorOptions = any;
export type BorderedLoader = any;
export type AgentMessage = any;
export type AgentToolResult<T = any> = any;
export type Message = any;
export type AssistantMessage = any;
export type Model = any;
export type AgentTool<T = any, R = any, S = any> = any;
export type ExtensionToolDefinition<T = any, R = any, S = any> = any;
export type ToolDef<T = any, R = any, S = any> = any;

// ExtensionAPI is structural on purpose: the generic registerEntryRenderer /
// registerMessageRenderer / appendEntry members must stay visible so generic
// call sites type-check (the regex pipeline hit TS2347 without them), and the
// index signature keeps every other published member usable while T13 lands
// the real declarations.
export interface ExtensionAPI {
  registerEntryRenderer<T = any>(type: string, renderer: (entry: any, options: { expanded: boolean }, theme: any, width?: number) => any): void;
  registerMessageRenderer<T = any>(type: string, renderer: (message: any, options: { expanded: boolean; outputPad: boolean }, theme: any, width?: number) => any): void;
  appendEntry<T = any>(customType: string, data: T): boolean;
  [member: string]: any;
}

export type ExtensionFactory = (pi: ExtensionAPI) => void | Promise<void>;
export type ExtensionContext = any;
export type ExtensionCommandContext = any;

export const CONFIG_DIR_NAME = ".pi/agent";
export const DEFAULT_MAX_BYTES = 50 * 1024 * 1024;
export const DEFAULT_MAX_LINES = 2000;
export const VERSION = "0.0.0";

// CommandOptions matches the published shape closely enough for the bridge:
// description, optional argument completions, and the handler.
export type CommandOptions = {
  description: string;
  getArgumentCompletions?: (prefix: string) => any;
  handler: (args: string, ctx: Context) => void;
};

class __PiError {
  constructor(message: string) {}
}
export { __PiError as PiError };

class SessionManager {
  getCwd(): string { return __ts2goHost_cwd(); }
  getSessionDir(): string { return __ts2goHost_sessionDir(); }
  getEntries(): any[] { return JSON.parse(__ts2goHost_sessionEntries()); }
  getLabel(id: string): string { return ""; }
  getBranch(): any[] { return JSON.parse(__ts2goHost_sessionBranch()); }
  getSessionFile(): string { return __ts2goHost_sessionFile(); }
}

class UI {
  notify(message: string, kind: string): void { __ts2goHost_notify(message, kind); }
  setSessionName(name: string): void { __ts2goHost_setSessionName(name); }
  getSessionName(): string { return __ts2goHost_getSessionName(); }
  elapsedMs(): number { return __ts2goHost_agentElapsedMs(); }
  usage(): string { return __ts2goHost_agentUsage(); }
  setWidget(key: string, lines: string[]): void { __ts2goHost_setWidget(key, lines.join("\n")); }
  confirm(title: string, message: string): boolean { return __ts2goHost_confirm(title, message); }
  select(title: string, items: string[]): string {
    if (items.length === 0) return "";
    const chosen = __ts2goHost_confirm(title, items.join("\n"));
    return chosen ? items[0] : "";
  }
  // custom is generic so call sites may pass an explicit result type
  // (ctx.ui.custom<T>(...)); untyped methods reject type arguments (TS).
  custom<T>(factory: (...args: any[]) => any, opts?: any): Promise<T> { return __ts2goHost_customTui(); }
  setStatus(key: string, text?: string): void { if (text === undefined) { __ts2goHost_clearStatus(key); } else { __ts2goHost_setStatus(key, text); } }
  setEditorText(text: string): void { __ts2goHost_setEditorText(text); }
  setTitle(title: string): void { __ts2goHost_setTitle(title); }
  setHiddenThinkingLabel(label: string): void { __ts2goHost_setHiddenThinkingLabel(label); }
  setWorkingVisible(visible: boolean): void { __ts2goHost_setWorkingVisible(visible); }
  setWorkingMessage(message: string): void { __ts2goHost_setWorkingMessage(message); }
  setWorkingIndicator(options: any): void { __ts2goHost_setWorkingIndicator(JSON.stringify(options)); }
  setTheme(theme: string): boolean { return __ts2goHost_setTheme(theme); }
  setFooter(factory: any): void {
    if (factory === undefined || factory === null) { __ts2goHost_setFooterRenderer(undefined); return; }
    // The factory runs here so theme.fg/bg inside it are styled; tui and
    // footerData have no subprocess form, so the factory receives null for
    // them and a factory that needs them fails loudly.
    const component = factory(null, __pi_unservedTheme(), null);
    __ts2goHost_setFooterRenderer(component);
  }
  setHeader(factory: any): void {
    if (factory === undefined || factory === null) { __ts2goHost_setHeaderRenderer(undefined); return; }
    const component = factory(null, __pi_unservedTheme());
    __ts2goHost_setHeaderRenderer(component);
  }
  setEditorComponent(factory: any): void { __ts2goHost_setEditorComponent(factory); }
  addAutocompleteProvider(provider: any): void { __ts2goHost_addAutocompleteProvider(provider); }
  editor(title: string, initial?: string): any { return __ts2goHost_editor(title, initial); }
  input(title: string, placeholder?: string): any { return __ts2goHost_input(title, placeholder); }
}

class ModelRegistry {
  find(provider: string, id: string): any {
    const raw = __ts2goHost_modelFind(provider, id);
    return raw === "" ? undefined : JSON.parse(raw);
  }
  streamSimple(model: any, request: any, options?: any): any {
    return JSON.parse(__ts2goHost_modelStream(JSON.stringify(model), JSON.stringify(request), JSON.stringify(options || {})));
  }
  complete(model: any, request: any, options?: any): any {
    return JSON.parse(__ts2goHost_modelComplete(JSON.stringify(model), JSON.stringify(request), JSON.stringify(options || {})));
  }
  hasConfiguredAuth(model: any): boolean { return __ts2goHost_hasConfiguredAuth(JSON.stringify(model)); }
  getApiKeyAndHeaders(model: any): any { const raw = __ts2goHost_getApiKeyAndHeaders(JSON.stringify(model)); return raw === "" ? undefined : JSON.parse(raw); }
  refresh(): any { const raw = __ts2goHost_modelRefresh(); return raw === "" ? undefined : JSON.parse(raw); }
  getError(): string { return __ts2goHost_modelGetError(); }
  getAvailable(): any[] { const raw = __ts2goHost_modelGetAvailable(); return raw === "" ? [] : JSON.parse(raw); }
}

class Context {
  ui: UI;
  sessionManager: SessionManager;
  modelRegistry: ModelRegistry;
  constructor() { this.ui = new UI(); this.sessionManager = new SessionManager(); this.modelRegistry = new ModelRegistry(); }
  hasUI(): boolean { return __ts2goHost_hasUI(); }
  cwd(): string { return __ts2goHost_cwd(); }
  isIdle(): boolean { return __ts2goHost_isIdle(); }
  shutdown(): void { __ts2goHost_shutdown(); }
  getContextUsage(): any { const raw = __ts2goHost_getContextUsage(); return raw === "" ? undefined : JSON.parse(raw); }
}

// Pi is the ExtensionAPI surface an extension's default export receives.
class Pi {
  async exec(command: string, args: string[]): Promise<any> { return JSON.parse(__ts2goHost_execJSON(command, JSON.stringify(args))); }
  sendUserMessage(content: string, options?: { deliverAs?: string }): void {
    __ts2goHost_sendUserMessage(content, options && options.deliverAs ? options.deliverAs : "");
  }
  sendMessage(message: any, options?: any): void {
    __ts2goHost_sendMessage(JSON.stringify(message === undefined ? null : message), JSON.stringify(options === undefined ? {} : options));
  }
  registerCommand(name: string, opts: CommandOptions): void {
    __ts2goHost_registerCommand(name, opts.description);
    const h = opts.handler;
    __ts2goHost_registerCommandHandler(name, () => { h(__ts2goHost_commandArgs(), new Context()); });
  }
  registerTool(tool: { name?: string; description: string; parameters?: any; execute: (...args: any[]) => any }): void {
    const name = tool.name;
    if (!name) return;
    __ts2goHost_registerToolJSON(name, tool.description, JSON.stringify(tool.parameters));
    const execute = tool.execute;
    __ts2goHost_registerToolHandler(name, () => { __ts2goHost_setToolResult(JSON.stringify(execute("", JSON.parse(__ts2goHost_toolArgs()), null, null, new Context()))); });
  }
  unregisterTool(name: string): void { __ts2goHost_unsupported("unregisterTool"); }
  on(event: string, handler: (event: any, ctx: Context) => void): void {
    __ts2goHost_onEvent(event);
    const h = handler;
    __ts2goHost_registerEventHandler(event, () => { h(event, new Context()); });
  }
  notify(message: string, kind?: string): void { __ts2goHost_notify(message, kind || "info"); }
  setWidget(key: string, lines: string[]): void { __ts2goHost_setWidget(key, lines.join("\n")); }
  setStatus(key: string, text?: string): void { if (text === undefined) { __ts2goHost_clearStatus(key); } else { __ts2goHost_setStatus(key, text); } }
  setTitle(title: string): void { __ts2goHost_setTitle(title); }
  setTheme(theme: string): boolean { return __ts2goHost_setTheme(theme); }
  setWorkingIndicator(options: any): void { __ts2goHost_setWorkingIndicator(JSON.stringify(options)); }
  setWorkingMessage(message: string): void { __ts2goHost_setWorkingMessage(message); }
  setWorkingVisible(visible: boolean): void { __ts2goHost_setWorkingVisible(visible); }
  shutdown(): void { __ts2goHost_shutdown(); }
  setThinkingLevel(level: string): void { __ts2goHost_setThinkingLevel(level); }
  getThinkingLevel(): string { return __ts2goHost_getThinkingLevel(); }
  setLabel(entryID: string, label: string): void { __ts2goHost_setLabel(entryID, label); }
  getFlag(name: string): any { const raw = __ts2goHost_getFlag(name); return raw === "" ? undefined : JSON.parse(raw); }
  getAllTools(): any[] { return JSON.parse(__ts2goHost_getAllTools()); }
  getActiveTools(): any[] { return JSON.parse(__ts2goHost_getActiveTools()); }
  setActiveTools(tools: string[]): void { __ts2goHost_setActiveTools(JSON.stringify(tools)); }
  getCommands(): any[] { return JSON.parse(__ts2goHost_getCommands()); }
  getContextUsage(): any { const raw = __ts2goHost_getContextUsage(); return raw === "" ? undefined : JSON.parse(raw); }
  appendEntry<T = any>(customType: string, data?: T): void { __ts2goHost_appendEntry(customType, JSON.stringify(data === undefined ? null : data)); }
  setModel(model: any): boolean { return __ts2goHost_setModel(JSON.stringify(model)); }
  registerFlag(name: string, options: any): void { __ts2goHost_registerFlag(name, JSON.stringify(options === undefined ? {} : options)); }
  registerShortcut(key: any, options: any): void {
    __ts2goHost_registerShortcut(String(key), options?.description ?? "");
    const h = options?.handler;
    if (h === undefined || h === null) return;
    __ts2goHost_registerShortcutHandler(String(key), () => { h(new Context()); });
  }
  registerMessageRenderer<T = any>(type: string, renderer: (message: T, options: { expanded: boolean; outputPad: boolean }, theme: any, width?: number) => string[] | undefined): void {
    __ts2goHost_registerMessageRenderer(type, () => {
      const message = JSON.parse(__ts2goHost_renderArgs());
      const options = JSON.parse(__ts2goHost_renderOptions());
      const lines = renderer(message, options, __pi_unservedTheme(), __ts2goHost_renderWidth());
      __ts2goHost_setRenderResult(lines === undefined ? "[]" : JSON.stringify(lines));
    });
  }
  registerEntryRenderer<T = any>(type: string, renderer: (entry: T, options: { expanded: boolean }, theme: any, width?: number) => string[] | undefined): void {
    __ts2goHost_registerEntryRenderer(type, () => {
      const entry = JSON.parse(__ts2goHost_renderArgs());
      const options = JSON.parse(__ts2goHost_renderOptions());
      const lines = renderer(entry, options, __pi_unservedTheme(), __ts2goHost_renderWidth());
      __ts2goHost_setRenderResult(lines === undefined ? "[]" : JSON.stringify(lines));
    });
  }
}
export { Pi, Context, UI, SessionManager, ModelRegistry };

// The agent-side packages also serve the TUI value helpers extensions import
// through them (fg/Text/Container/DynamicBorder, matching the regex pipeline's
// piNamespaceValueNames); class forms so unrewritten `new` call sites work.
export function fg(_color: string, _text: string): string { return ""; }
export class Text {
  constructor(...args: any[]) {}
  toString(): string { return ""; }
  render(width: number): string[] { return []; }
  invalidate(): void {}
}
export class Container {
  private children: any[] = [];
  constructor(...args: any[]) {}
  addChild(child: any): void { this.children.push(child); }
  removeChild(child: any): void {}
  render(width: number): string[] { return []; }
  invalidate(): void {}
}
export class DynamicBorder {
  constructor(format?: (s: string) => string) {}
  render(width: number): string[] { return []; }
  handleInput(data: string): void {}
  invalidate(): void {}
  dispose(): void {}
}

// __pi_register drives the default-exported extension factory with a fresh
// Pi instance; the appended wrapper calls it with the rewritten __pi_extension
// binding (same shape as the regex pipeline's piAPIShim).
export function __pi_register(extension: (pi: any) => void): void { extension(new Pi()); }

// __pi_dispatchCommand/__pi_dispatchEvent are the Command/Event entry points
// the appended wrapper calls; keeping them in the shim keeps every host-call
// declaration in one module for the hostDeclarations contract.
export function __pi_dispatchCommand(): void { __ts2goHost_dispatchCommand(); }
export function __pi_dispatchEvent(): void { __ts2goHost_dispatchEvent(); }

// -- value stubs (ported from the regex pipeline's piValueStubs table) --

export function getAgentDir(): string { return __ts2goHost_homedir(); }
export function defineTool(tool: any): any { return tool; }
export function fetch(url: string): string { return __ts2goHost_fetchText(url); }
export function fetchText(url: string): string { return __ts2goHost_fetchText(url); }
export function readFile(path: string, encoding?: string): string { return __ts2goHost_readFile(path); }
export function truncateHead(text: string, maxLines: number): string {
  let seen = 0;
  for (let i = 0; i < text.length; i = i + 1) {
    if (text.charAt(i) === "\n") {
      seen = seen + 1;
      if (seen >= maxLines) return text.substring(0, i);
    }
  }
  return text;
}
export function createBashTool(cwd: string, opts?: any): any {
  return { name: "bash", description: "", parameters: {}, execute: () => "" };
}
export function buildSessionContext(entries: any, leafId?: any): any {
  return { messages: entries || [], thinkingLevel: "", model: null };
}
export class DefaultResourceLoader {
  constructor(options?: any) {}
  async reload(): Promise<void> { return; }
  getExtensions(): any { return { extensions: [] }; }
}
export function getCapabilities(): any { return {}; }
export function createAssistantMessageEventStream(...args: any[]): any { return {}; }
// parseFrontmatter is a real generic function (not `any`) so extensions that
// pass type arguments (parseFrontmatter<Record<string, unknown>>(content))
// type-check; mirrors the regex pipeline's piParseFrontmatterStub.
export function parseFrontmatter<T = Record<string, unknown>>(content: string): { frontmatter: T; body: string } {
  return JSON.parse(__ts2goHost_parseFrontmatter(content));
}

// Remaining published values: declared without a runtime body, mirroring the
// regex pipeline's `declare const` fallback. Real implementations land with
// T13 per the sdk-exports ledger.
export declare const convertToLlm: any;
export declare const serializeConversation: any;
export declare const truncateConversation: any;
export declare const formatReadLineRange: any;
export declare const formatSize: any;
export declare const truncateLine: any;
export declare const getMarkdownTheme: any;
export declare const getSettingsListTheme: any;
export declare const withFileMutationQueue: any;
export declare const createEditTool: any;
export declare const createEditToolDefinition: any;
export declare const createFindTool: any;
export declare const createFindToolDefinition: any;
export declare const createGrepTool: any;
export declare const createGrepToolDefinition: any;
export declare const createLsTool: any;
export declare const createLsToolDefinition: any;
export declare const createReadTool: any;
export declare const createReadToolDefinition: any;
export declare const createWriteTool: any;
export declare const createWriteToolDefinition: any;
export declare const createBashToolDefinition: any;