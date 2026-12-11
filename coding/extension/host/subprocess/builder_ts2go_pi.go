package subprocess

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// piAPIShim is prepended to staged sources. It declares only generic JS/TS
// semantics and calls host functions implemented by lib/ts2goext; no source
// extension imports a microPi package.
const piAPIShim = `// Synthesized bridge for ordinary Pi extensions.
declare function __ts2goHost_registerCommand(name: string, description: string): void;
declare function __ts2goHost_registerCommandHandler(name: string, handler: () => void): void;
declare function __ts2goHost_registerToolJSON(name: string, description: string, schema: string): void;
declare function __ts2goHost_registerToolHandler(name: string, handler: () => void): void;
declare function __ts2goHost_registerMessageRenderer(type: string, handler: () => void): void;
declare function __ts2goHost_registerEntryRenderer(type: string, handler: () => void): void;
declare function __ts2goHost_renderArgs(): string;
declare function __ts2goHost_renderOptions(): string;
declare function __ts2goHost_renderWidth(): number;
declare function __ts2goHost_setRenderResult(result: string): void;
declare function __ts2goHost_toolArgs(): string;
declare function __ts2goHost_setToolResult(result: string): void;
declare function __ts2goHost_onEvent(name: string): void;
declare function __ts2goHost_registerEventHandler(name: string, handler: () => void): void;
declare function __ts2goHost_notify(message: string, kind: string): void;
declare function __ts2goHost_commandArgs(): string;
declare function __ts2goHost_commandName(): string;
declare function __ts2goHost_eventName(): string;
declare function __ts2goHost_dispatchCommand(): void;
declare function __ts2goHost_dispatchEvent(): void;
declare function __ts2goHost_setWidget(key: string, lines: string): void;
declare function __ts2goHost_setSessionName(name: string): void;
declare function __ts2goHost_getSessionName(): string;
declare function __ts2goHost_confirm(title: string, message: string): boolean;
declare function __ts2goHost_customTui(): number;
declare function __ts2goHost_hasUI(): boolean;
declare function __ts2goHost_cwd(): string;
declare function __ts2goHost_sessionDir(): string;
declare function __ts2goHost_sessionEntries(): string;
declare function __ts2goHost_now(): number;
declare function __ts2goHost_performanceNow(): number;
declare function __ts2goHost_agentElapsedMs(): number;
declare function __ts2goHost_agentUsage(): string;
declare function __ts2goHost_exec(command: string, args: string): string;
declare function __ts2goHost_execJSON(command: string, args: string): string;
declare function __ts2goHost_fetchText(url: string): string;
declare function __ts2goHost_readFile(path: string): string;
declare function __ts2goHost_writeFile(path: string, content: string): void;
declare function __ts2goHost_fileExists(path: string): boolean;
declare function __ts2goHost_basename(path: string): string;
declare function __ts2goHost_join(a: string, b: string): string;
declare function __ts2goHost_pathResolve(base: string, path: string): string;
declare function __ts2goHost_pathIsAbsolute(path: string): boolean;
declare function __ts2goHost_homedir(): string;
declare function __ts2goHost_decodeBase64(text: string): string;
declare function __ts2goHost_processPlatform(): string;
declare function __ts2goHost_promptCapture(): string;
declare function __ts2goHost_currentUserText(): string;
declare function __ts2goHost_promptMatch(text: string): string;
declare function __ts2goHost_sendUserMessage(content: string, deliverAs: string): void;
declare function __ts2goHost_switchSessionAndSend(path: string, customType: string, content: string, display: string): boolean;
declare function __ts2goHost_setStatus(key: string, text: string): void;
declare function __ts2goHost_clearStatus(key: string): void;
declare function __ts2goHost_setEditorText(text: string): void;
declare function __ts2goHost_setTitle(title: string): void;
declare function __ts2goHost_setHiddenThinkingLabel(label: string): void;
declare function __ts2goHost_setWorkingVisible(visible: boolean): void;
declare function __ts2goHost_setWorkingMessage(message: string): void;
declare function __ts2goHost_setWorkingIndicator(options: string): void;
declare function __ts2goHost_setTheme(name: string): boolean;
declare function __ts2goHost_isIdle(): boolean;
declare function __ts2goHost_shutdown(): void;
declare function __ts2goHost_getContextUsage(): string;
declare function __ts2goHost_sessionBranch(): string;
declare function __ts2goHost_sessionFile(): string;
declare function __ts2goHost_setThinkingLevel(level: string): void;
declare function __ts2goHost_getThinkingLevel(): string;
declare function __ts2goHost_setLabel(entryID: string, label: string): void;
declare function __ts2goHost_getFlag(name: string): string;
declare function __ts2goHost_registerFlag(name: string, options: string): void;
declare function __ts2goHost_getAllTools(): string;
declare function __ts2goHost_getActiveTools(): string;
declare function __ts2goHost_getCommands(): string;
declare function __ts2goHost_appendEntry(customType: string, data: string): void;
declare function __ts2goHost_setActiveTools(tools: string): void;
declare function __ts2goHost_setModel(model: string): boolean;
declare function __ts2goHost_modelComplete(model: string, request: string, options: string): string;
declare function __ts2goHost_hasConfiguredAuth(model: string): boolean;
declare function __ts2goHost_getApiKeyAndHeaders(model: string): string;
declare function __ts2goHost_modelRefresh(): string;
declare function __ts2goHost_modelGetError(): string;
declare function __ts2goHost_modelGetAvailable(): string;
declare function __ts2goHost_sendMessage(message: string, options: string): void;
declare function __ts2goHost_newSession(): void;
declare function __ts2goHost_registerMarkdownTransformer(handler: any): void;
declare function __ts2goHost_setEditorComponent(factory: any): void;
declare function __ts2goHost_addAutocompleteProvider(factory: any): void;
declare function __ts2goHost_unsupported(method: string): void;
// The autocomplete provider surface a fixture factory wraps. The class has no
// runtime use: it declares the member names the validator's method gate
// accepts, so a call on the untyped current a factory receives passes
// validation and lowers to a dynamic member call on the bridge's proxy.
declare class __pi_AutocompleteSurface {
  getSuggestions(...args: any[]): any;
  applyCompletion(...args: any[]): any;
}
declare const performance: { now(): number };
declare const process: any;
class __pi_Schema {
  Object(x: any): any { return x; }
  String(x?: any): any { return { type: "string", description: x && x.description ? x.description : "" }; }
  Number(x?: any): any { return { type: "number" }; }
  Integer(x?: any): any { return { type: "integer" }; }
  Boolean(x?: any): any { return { type: "boolean" }; }
  Any(...args: any[]): any { return {}; }
  Unknown(...args: any[]): any { return {}; }
  Never(...args: any[]): any { return {}; }
  Null(...args: any[]): any { return { type: "null" }; }
  Optional(x: any): any { return x; }
  Nullable(x: any): any { return x; }
  Array(x: any): any { return { type: "array", items: x }; }
  Tuple(...args: any[]): any { return { type: "array" }; }
  Union(...args: any[]): any { return { anyOf: args }; }
  Intersect(...args: any[]): any { return { allOf: args }; }
  Record(...args: any[]): any { return { type: "object" }; }
  Literal(...args: any[]): any { return {}; }
  Enum(x: any): any { return { enum: x }; }
  TemplateLiteral(...args: any[]): any { return { type: "string" }; }
  Partial(x: any): any { return x; }
  Required(x: any): any { return x; }
  Pick(x: any, ...args: any[]): any { return x; }
  Omit(x: any, ...args: any[]): any { return x; }
  KeyOf(x: any): any { return {}; }
}
const __pi_schema: any = new __pi_Schema();
function __pi_fg(color: string, text: string): string { return text; }
function __pi_Text(...args: any[]): any { return null; }
function __pi_Container(...args: any[]): any { return null; }
function __pi_DynamicBorder(...args: any[]): any { return null; }

type __pi_SDKBaseValue = {
  render(width: number): string[];
  handleInput(data: string): void;
  invalidate(): void;
  dispose(): void;
  addChild(child: any): void;
  toString(): string;
  getText(): string;
  setText(text: string): void;
  requestRender(): void;
};
function __pi_sdkBase(): __pi_SDKBaseValue {
  return {
    render: (width: number): string[] => [],
    handleInput: (data: string): void => {},
    invalidate: (): void => {},
    dispose: (): void => {},
    addChild: (child: any): void => {},
    toString: (): string => "",
    getText: (): string => "",
    setText: (text: string): void => {},
    requestRender: (): void => {},
  };
}
function __pi_newSDKBase(...args: any[]): __pi_SDKBaseValue { return __pi_sdkBase(); }
declare function __ts2goHost_objectAssign(target: any, source: any): any;
function __pi_spread(value: any): any { const target: any = {}; __ts2goHost_objectAssign(target, value); return target; }
function __pi_spreadInto(target: any, ...sources: any[]): any { const merged: any = {}; for (const source of sources) __ts2goHost_objectAssign(merged, source); __ts2goHost_objectAssign(merged, target); __ts2goHost_objectAssign(target, merged); return target; }
type __PiAPI = Pi;
type __PiContext = Context;
type CommandOptions = { description: string; getArgumentCompletions?: (prefix: string) => any; handler: (args: string, ctx: Context) => void };
class __PiError {
  message: string;
  constructor(message: string) { this.message = message; }
}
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
  custom(factory: (...args: any[]) => any, opts?: any): any { return __ts2goHost_customTui(); }
  setStatus(key: string, text?: string): void { if (text === undefined) { __ts2goHost_clearStatus(key); } else { __ts2goHost_setStatus(key, text); } }
  setEditorText(text: string): void { __ts2goHost_setEditorText(text); }
  setTitle(title: string): void { __ts2goHost_setTitle(title); }
  setHiddenThinkingLabel(label: string): void { __ts2goHost_setHiddenThinkingLabel(label); }
  setWorkingVisible(visible: boolean): void { __ts2goHost_setWorkingVisible(visible); }
  setWorkingMessage(message: string): void { __ts2goHost_setWorkingMessage(message); }
  setWorkingIndicator(options: any): void { __ts2goHost_setWorkingIndicator(JSON.stringify(options)); }
  setTheme(theme: string): boolean { return __ts2goHost_setTheme(theme); }
  setFooter(factory: any): void { __ts2goHost_unsupported("setFooter"); }
  setHeader(factory: any): void { __ts2goHost_unsupported("setHeader"); }
  setEditorComponent(factory: any): void { __ts2goHost_setEditorComponent(factory); }
  addAutocompleteProvider(provider: any): void { __ts2goHost_addAutocompleteProvider(provider); }
  editor(title: string, initial?: string): any { __ts2goHost_unsupported("editor"); return undefined; }
  input(title: string, placeholder?: string): any { __ts2goHost_unsupported("input"); return undefined; }
}
declare function __ts2goHost_getenv(name: string): string;
declare function __ts2goHost_modelFind(provider: string, id: string): string;
declare function __ts2goHost_modelStream(model: string, request: string, options: string): string;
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
  async newSession(): Promise<void> { __ts2goHost_newSession(); }
}
class Pi {
  async exec(command: string, args: string[]): Promise<any> { return JSON.parse(__ts2goHost_execJSON(command, JSON.stringify(args))); }
  sendUserMessage(content: string, options?: { deliverAs?: string }): void {
    __ts2goHost_sendUserMessage(content, options && options.deliverAs ? options.deliverAs : "");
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
  on(event: string, handler: (event: any, ctx: Context) => void): void {
    __ts2goHost_onEvent(event);
    const h = handler;
    __ts2goHost_registerEventHandler(event, () => { h(event, new Context()); });
  }
  setThinkingLevel(level: string): void { __ts2goHost_setThinkingLevel(level); }
  getThinkingLevel(): string { return __ts2goHost_getThinkingLevel(); }
  setLabel(entryID: string, label: string): void { __ts2goHost_setLabel(entryID, label); }
  getFlag(name: string): any { const raw = __ts2goHost_getFlag(name); return raw === "" ? undefined : JSON.parse(raw); }
  getAllTools(): any[] { return JSON.parse(__ts2goHost_getAllTools()); }
  getActiveTools(): any[] { return JSON.parse(__ts2goHost_getActiveTools()); }
  getCommands(): any[] { return JSON.parse(__ts2goHost_getCommands()); }
  appendEntry(customType: string, data?: any): void { __ts2goHost_appendEntry(customType, JSON.stringify(data === undefined ? null : data)); }
  setActiveTools(tools: string[]): void { __ts2goHost_setActiveTools(JSON.stringify(tools)); }
  setModel(model: any): boolean { return __ts2goHost_setModel(JSON.stringify(model)); }
  sendMessage(message: any, options?: any): void { __ts2goHost_sendMessage(JSON.stringify(message === undefined ? null : message), JSON.stringify(options === undefined ? {} : options)); }
  registerMarkdownTransformer(transformer: (markdown: string, context: any) => string): void { __ts2goHost_registerMarkdownTransformer(transformer); }
  registerFlag(name: string, options: any): void { __ts2goHost_registerFlag(name, JSON.stringify(options === undefined ? {} : options)); }
  registerShortcut(key: any, options: any): void { __ts2goHost_unsupported("registerShortcut"); }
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
function __pi_register(extension: (pi: any) => void): void { extension(new Pi()); }

// __pi_unservedTheme is the theme proxy handed to message/entry renderers.
// The theme object belongs to the drawing process and is not served across
// the subprocess boundary; every style member fails with a named error so a
// styled renderer is loud instead of silently unstyled.
function __pi_themeUnsupported(member: string): string {
  __ts2goHost_unsupported("theme." + member);
  return "";
}
function __pi_unservedTheme(): any {
  return {
    fg: (_color: string, _text: string): string => __pi_themeUnsupported("fg"),
    bg: (_color: string, _text: string): string => __pi_themeUnsupported("bg"),
    bold: (_text: string): string => __pi_themeUnsupported("bold"),
    italic: (_text: string): string => __pi_themeUnsupported("italic"),
    underline: (_text: string): string => __pi_themeUnsupported("underline"),
    inverse: (_text: string): string => __pi_themeUnsupported("inverse"),
    strikethrough: (_text: string): string => __pi_themeUnsupported("strikethrough"),
    style: (_text: string, _options: any): string => __pi_themeUnsupported("style"),
    getFgAnsi: (_color: string): string => __pi_themeUnsupported("getFgAnsi"),
    getBgAnsi: (_color: string): string => __pi_themeUnsupported("getBgAnsi"),
  };
}
`

const piAPIWrapper = `
export function Register(): void { __pi_register(__pi_extension); }
export function Command(): void { __ts2goHost_dispatchCommand(); }
export function Event(): void { __ts2goHost_dispatchEvent(); }
`

// Both npm scopes name the same host-provided SDK. Older published extensions
// still import the original @mariozechner scope; map them to one stub module.
var piLegacyScopes = map[string]string{
	"@mariozechner/pi-coding-agent": "@earendil-works/pi-coding-agent",
	"@mariozechner/pi-tui":          "@earendil-works/pi-tui",
	"@mariozechner/pi-ai":           "@earendil-works/pi-ai",
}

func piCanonicalSpecifier(spec string) string {
	if canonical, ok := piLegacyScopes[spec]; ok {
		return canonical
	}
	return spec
}

func piAmbientSpecifiers() []string {
	specs := make([]string, 0, len(piAmbientPackages)+len(piLegacyScopes))
	for spec := range piAmbientPackages {
		specs = append(specs, spec)
	}
	for spec := range piLegacyScopes {
		specs = append(specs, spec)
	}
	sort.Strings(specs)
	return specs
}

// Ambient stubs let published extensions type-check without node_modules.
// Unknown value imports are deliberately not invented: ts2go reports them.
var piAmbientPackages = map[string]string{
	"@earendil-works/pi-coding-agent": "__pi_coding_agent.ts",
	"@earendil-works/pi-tui":          "__pi_tui.ts",
	"@earendil-works/pi-ai":           "__pi_ai.ts",
	"@earendil-works/pi-ai/compat":    "__pi_ai_compat.ts",
	"typebox":                         "__pi_typebox.ts",
}

var (
	piTypeImport          = regexp.MustCompile(`(?m)^[ \t]*import[ \t]+type[ \t]+\{([^}]*)\}[ \t]+from[ \t]+["']([^"']+)["'];?[ \t]*\r?\n?`)
	piValueImport         = regexp.MustCompile(`(?m)^[ \t]*import[ \t]+\{([^}]*)\}[ \t]+from[ \t]+["']([^"']+)["'];?[ \t]*\r?\n?`)
	piDefaultImport       = regexp.MustCompile(`(?m)^[ \t]*import[ \t]+([A-Za-z_$][\w$]*)[ \t]+from[ \t]+["']([^"']+)["'];?[ \t]*\r?\n?`)
	piNamespaceImport     = regexp.MustCompile(`(?m)^[ \t]*import[ \t]+\*[ \t]+as[ \t]+([A-Za-z_$][\w$]*)[ \t]+from[ \t]+["']([^"']+)["'];?[ \t]*\r?\n?`)
	piDefaultExportFunc   = regexp.MustCompile(`(?m)^([ \t]*)export[ \t]+default[ \t]+((?:async[ \t]+)?function(?:[ \t]+[A-Za-z_$][\w$]*)?)`)
	piDefaultExportParen  = regexp.MustCompile(`(?m)^([ \t]*)export[ \t]+default[ \t]+(\()`)
	piDefaultExportIdent  = regexp.MustCompile(`([ \t]*)export[ \t]+default[ \t]+([A-Za-z_$][\w$]*)[ \t]*;?`)
	piDefaultReExport     = regexp.MustCompile(`(?m)^[ \t]*export[ \t]*\{[ \t]*default[ \t]*\}[ \t]*from[ \t]*["']([^"']+)["'];?`)
	piNamedExport         = regexp.MustCompile(`[ \t]*export[ \t]+\{([^}]*)\}[ \t]*;?[ \t]*\r?\n?`)
	piLocalDefaultImport  = regexp.MustCompile(`(?m)^([ \t]*)import[ \t]+([A-Za-z_$][\w$]*)[ \t]+from[ \t]+["'](\.[^"']+)["'];?[ \t]*\r?\n?`)
	piImportBinding       = regexp.MustCompile(`^\s*([A-Za-z_$][\w$]*)(?:\s+as\s+([A-Za-z_$][\w$]*))?\s*$`)
	piHostDeclarationLine = regexp.MustCompile(`(?m)^declare function (__ts2goHost_\w+)\((.*)\):\s*([^;]+);\s*$`)
	piToolExecuteMethod   = regexp.MustCompile(`(?m)^([ \t]*)async[ \t]+execute\(([^)]*)\)[ \t]*\{`)
	piPerformanceCall     = regexp.MustCompile(`\bperformance\.now\(\)`)
	piBufferFromBase64    = regexp.MustCompile(`Buffer\.from\(([^()]*),[ \t]*["']base64["']\)`)
	piBufferFromUtf8      = regexp.MustCompile(`Buffer\.from\(([^()]*)(?:,[ \t]*["']utf-?8["'])?\)`)
	piBufferToString      = regexp.MustCompile(`\.toString\(["']utf-?8["']\)`)
	piUICustomGeneric     = regexp.MustCompile(`(\.ui\.custom)[ \t]*<[^<>]*>[ \t]*\(`)
	piNewError            = regexp.MustCompile(`\bnew[ \t]+Error[ \t]*\(`)
	piNodeModules         = map[string]string{
		"node:child_process": "__pi_node_child_process.ts",
		"node:crypto":        "__pi_node_crypto.ts",
		"node:fs":            "__pi_node_fs.ts",
		"node:fs/promises":   "__pi_node_fs_promises.ts",
		"node:os":            "__pi_node_os.ts",
		"node:path":          "__pi_node_path.ts",
		"node:buffer":        "__pi_node_buffer.ts",
		"node:events":        "__pi_node_events.ts",
		"node:process":       "__pi_node_process.ts",
		"node:url":           "__pi_node_url.ts",
		"node:util":          "__pi_node_util.ts",
	}
	piNodeMembers = map[string][]string{
		"node:child_process": {"execSync", "execFileSync", "spawnSync", "spawn"},
		"node:crypto":        {"createHash", "createHmac", "randomUUID", "randomBytes", "randomInt", "timingSafeEqual"},
		"node:fs":            {"existsSync", "readFileSync", "writeFileSync", "appendFileSync", "mkdirSync", "readdirSync", "rmSync", "rmdirSync", "unlinkSync", "copyFileSync", "accessSync", "realpathSync", "chmodSync", "renameSync", "mkdtempSync", "closeSync", "statSync"},
		"node:fs/promises":   {"readFile", "writeFile", "readdir", "rename", "mkdir", "rm", "unlink", "chmod", "appendFile", "mkdtemp", "stat", "lstat"},
		"node:os":            {"homedir", "hostname", "tmpdir", "platform", "arch", "release", "type", "uptime", "loadavg", "totalmem", "freemem", "cpus", "endianness", "userInfo", "EOL"},
		"node:path":          {"basename", "join", "resolve", "isAbsolute", "dirname", "extname", "normalize", "relative", "sep", "delimiter", "parse"},
		"node:buffer":        {"toBase64"},
		"node:events":        {"EventEmitter"},
		"node:process":       {"argv", "pid", "platform", "version", "env", "exit", "cwd", "hrtime", "nextTick"},
		"node:url":           {"fileURLToPath", "pathToFileURL", "URL"},
		"node:util":          {"inspect", "format", "isDeepStrictEqual", "stripVTControlCharacters"},
	}
)

// piNamespaceValueNames maps imported Pi value names that ts2go treats as
// ambient namespaces to local shim names. Member calls on the original names
// are rejected even when a stub declares the member.
var piNamespaceValueNames = map[string]string{
	"Type":          "__pi_schema",
	"Text":          "__pi_Text",
	"Container":     "__pi_Container",
	"DynamicBorder": "__pi_DynamicBorder",
}

// piIsAmbientSpecifier recognizes original Pi package names and the local
// module paths produced by rewritePiImports.
func piIsAmbientSpecifier(spec string) bool {
	if _, ok := piAmbientPackages[piCanonicalSpecifier(spec)]; ok {
		return true
	}
	// rewritePiImports rewrites the specifier to a relative stub path, and
	// piFixStubSpecifiers prefixes it with ../.. per source depth. Match the
	// stub basename so nested sources resolve too.
	base := spec
	if idx := strings.LastIndex(base, "/"); idx >= 0 {
		base = base[idx+1:]
	}
	for _, target := range piAmbientPackages {
		if base == target {
			return true
		}
	}
	return false
}

// piImportedName returns the imported member and local binding of a named
// import specifier, ignoring inline `type` specifiers.
func piImportedName(part string) (imported, local string) {
	part = strings.TrimSpace(part)
	if part == "" || strings.HasPrefix(part, "type ") {
		return "", ""
	}
	fields := strings.Fields(part)
	imported = fields[0]
	local = imported
	if len(fields) >= 3 && fields[1] == "as" {
		local = fields[2]
	}
	return imported, local
}

// rewritePiNamespaceBindings removes Pi value imports whose names collide with
// ts2go's closed namespace registry and renames their local bindings to the
// shim names declared in piAPIShim. Only staged sources are changed.
func rewritePiNamespaceBindings(source string) string {
	bindings := map[string]string{}
	for _, match := range piValueImport.FindAllStringSubmatch(source, -1) {
		spec := strings.Trim(match[2], `"'`)
		if !piIsAmbientSpecifier(spec) {
			continue
		}
		for _, part := range strings.Split(match[1], ",") {
			part = strings.TrimSpace(strings.TrimPrefix(part, "type "))
			imported, local := piImportedName(part)
			if replacement, ok := piNamespaceValueNames[imported]; ok {
				bindings[local] = replacement
			}
		}
	}
	source = piValueImport.ReplaceAllStringFunc(source, func(text string) string {
		match := piValueImport.FindStringSubmatch(text)
		spec := strings.Trim(match[2], `"'`)
		if !piIsAmbientSpecifier(spec) {
			return text
		}
		parts := strings.Split(match[1], ",")
		kept := []string{}
		for _, part := range parts {
			imported, _ := piImportedName(part)
			if _, sensitive := piNamespaceValueNames[imported]; !sensitive {
				kept = append(kept, strings.TrimSpace(part))
			}
		}
		if len(kept) == 0 {
			return ""
		}
		return strings.Replace(text, match[1], strings.Join(kept, ", "), 1)
	})
	source = piDefaultImport.ReplaceAllStringFunc(source, func(text string) string {
		match := piDefaultImport.FindStringSubmatch(text)
		spec := strings.Trim(match[2], `"'`)
		if !piIsAmbientSpecifier(spec) {
			return text
		}
		if _, sensitive := piNamespaceValueNames[match[1]]; sensitive {
			return ""
		}
		return text
	})
	for local, replacement := range bindings {
		re := regexp.MustCompile(`\b` + regexp.QuoteMeta(local) + `\b`)
		source = re.ReplaceAllString(source, replacement)
	}
	return source
}

// piClassDeclaration matches locally declared classes that extend a value
// imported from an SDK package. ts2go rejects heritage clauses, so these are
// lowered to a local class with a synthesized base value.
var piClassDeclaration = regexp.MustCompile(`(?m)^([ \t]*)(export[ \t]+)?(?:abstract[ \t]+)?class[ \t]+([A-Za-z_$][\w$]*)[ \t]+extends[ \t]+([A-Za-z_$][\w$]*)[ \t]*\{`)

// rewritePiSDKSubclasses lowers `class Local extends ImportedSDKClass` to a
// local class that owns a shim base value and forwards overridden members to
// it. ts2go rejects heritage clauses, `new` on imported classes, and `super`.
// Rewrites are confined to class declarations, constructor bodies, and super
// member calls; ordinary `this` and `new Local(...)` stay intact.
func rewritePiSDKSubclasses(source string, sdkClasses map[string]bool) string {
	if len(sdkClasses) == 0 {
		return source
	}
	var names []string
	for name := range sdkClasses {
		names = append(names, name)
	}
	sort.Strings(names)
	members := map[string]bool{}
	for _, name := range names {
		members[name] = true
	}
	source = piClassDeclaration.ReplaceAllStringFunc(source, func(text string) string {
		match := piClassDeclaration.FindStringSubmatch(text)
		if match == nil || !sdkClasses[match[4]] {
			return text
		}
		class := match[1] + match[2] + "class " + match[3] + " {\n" +
			match[1] + "  private __pi_base = __pi_sdkBase();\n"
		body := strings.TrimPrefix(text, match[0])
		return class + rewritePiSuperCalls(rewritePiConstructors(body), members)
	})
	for _, name := range names {
		re := regexp.MustCompile(`\bnew[ \t]+` + regexp.QuoteMeta(name) + `[ \t]*\(`)
		source = re.ReplaceAllString(source, "__pi_newSDKBase(")
	}
	return source
}

// rewritePiConstructors drops a forwarding constructor's `super(...)` call,
// since the shim base is already initialized by the field initializer. Other
// statements in an explicit constructor are preserved.
func rewritePiConstructors(body string) string {
	re := regexp.MustCompile(`(?m)^([ \t]*)(?:public[ \t]+|private[ \t]+|protected[ \t]+)?constructor\(([^()]*)\)[ \t]*\{`)
	return re.ReplaceAllStringFunc(body, func(text string) string {
		match := re.FindStringSubmatch(text)
		open := strings.Index(text, "{")
		depth, end := 0, -1
		for i := open; i < len(text); i++ {
			switch text[i] {
			case '{':
				depth++
			case '}':
				depth--
				if depth == 0 {
					end = i + 1
				}
			}
			if end >= 0 {
				break
			}
		}
		if end < 0 {
			return text
		}
		inner := text[open+1 : end-1]
		inner = regexp.MustCompile(`(?m)^[ \t]*super\([^\n]*\);[ \t]*\r?\n?`).ReplaceAllString(inner, "")
		inner = regexp.MustCompile(`(?m)^[ \t]*super\([^\n]*\);[ \t]*$`).ReplaceAllString(inner, "")
		return match[1] + "constructor(" + match[2] + ") {" + inner + "}"
	})
}

// rewritePiSuperCalls turns `super.member(...)` into `this.__pi_base.member(...)`
// so calls stay within ts2go's supported local object model.
func rewritePiSuperCalls(source string, members map[string]bool) string {
	re := regexp.MustCompile(`\bsuper\.([A-Za-z_$][\w$]*)`)
	return re.ReplaceAllStringFunc(source, func(text string) string {
		match := re.FindStringSubmatch(text)
		if !members[match[1]] {
			return text
		}
		return "this.__pi_base." + match[1]
	})
}

// rewritePiSpreadProperties lowers simple object spreads to an explicit local
// helper. ts2go has conformant spread lowering for arrays and calls but not
// object literal properties.
func rewritePiSpreadProperties(source string) string {
	re := regexp.MustCompile(`\{[ \t]*(\.\.\.\s*[A-Za-z_$][\w$]*(?:\.[A-Za-z_$][\w$]*)*,[ \t]*)([^{}]*)\}`)
	return re.ReplaceAllStringFunc(source, func(text string) string {
		match := re.FindStringSubmatch(text)
		spread := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(match[1]), "..."))
		return "__pi_spreadInto({ " + strings.TrimSuffix(strings.TrimSpace(match[2]), ",") + " }, " + spread + ")"
	})
}

// piRewriteThemeCalls replaces theme member calls with a plain function call:
// ts2go only recognizes methods on locally declared classes, not object
// literals or ambient declarations. A function keeps the argument list intact.
func piRewriteThemeCalls(source string) string {
	source = regexp.MustCompile(`\bthm\.fg\(`).ReplaceAllString(source, "__pi_fg(")
	// A standalone `theme.fg(` receiver is rewritten to the __pi_fg helper, but a
	// member access like `ctx.ui.theme.fg(` must be left alone: rewriting it would
	// produce the invalid `ctx.ui.__pi_fg(`. Go regexp has no lookbehind, so a
	// leading capture group enforces the non-dot boundary and is restored via ${1}.
	return regexp.MustCompile(`(^|[^.\w])theme\.fg\(`).ReplaceAllString(source, "${1}__pi_fg(")
}

// rewritePiTUIConstruction lowers `new __pi_Text(...)` to the factory calls
// emitted in the synthesized TUI shims. ts2go cannot construct imported
// classes; factory calls return locally declared class instances.
func rewritePiTUIConstruction(source string) string {
	for name, factory := range piNamespaceValueNames {
		if name == "Type" {
			continue
		}
		re := regexp.MustCompile(`\bnew[ \t]+` + regexp.QuoteMeta(factory) + `[ \t]*\(`)
		source = re.ReplaceAllString(source, factory+"(")
	}
	return source
}

// synthesizePiAPIBridge rewrites an ordinary Pi extension into a ts2go library
// with a fixed Register/Command/Event export trio. Only staged sources are
// modified; published extension sources stay untouched.
// piSourceFiles lists every staged TypeScript source the compiler will see.
// Published extensions import helpers from sibling files; rewriting only the
// entry leaves those imports bound to uninstalled npm packages.
// piFixStubSpecifiers turns root-relative synthesized module targets into
// paths relative to the file being compiled. All staged files share one set of
// aliases, so nested source files otherwise import stubs that do not exist.
func piFixStubSpecifiers(source, rel string) string {
	dir := filepath.ToSlash(filepath.Dir(rel))
	if dir == "." {
		return piLocalJSToTS(source)
	}
	prefix := strings.Repeat("../", strings.Count(dir, "/")+1)
	for _, target := range piAmbientPackages {
		source = strings.ReplaceAll(source, `"./`+target+`"`, `"`+prefix+target+`"`)
	}
	for _, target := range piNodeModules {
		source = strings.ReplaceAll(source, `"./`+target+`"`, `"`+prefix+target+`"`)
	}
	return piLocalJSToTS(source)
}

var piLocalImport = regexp.MustCompile(`(["'])(?:\.\.?/[^"']+)\.js["']`)

// piLocalJSToTS rewrites a published TypeScript extension's runtime `.js`
// specifiers to the `.ts` sources the compiler consumes. The resolver does the
// same mapping for package entrypoints; staged sources need the same treatment.
func piLocalJSToTS(source string) string {
	return piLocalImport.ReplaceAllStringFunc(source, func(text string) string {
		return strings.TrimSuffix(text, `.js`+text[len(text)-1:]) + `.ts` + text[len(text)-1:]
	})
}

// piLocalModuleSpec returns the compiler-facing specifier for a staged sibling
// module. Published packages use Node's .js runtime spelling even in TS source;
// ts2go compiles the staged .ts files and needs the explicit extension.
func piLocalModuleSpec(spec string) string {
	if strings.HasSuffix(spec, ".js") {
		return strings.TrimSuffix(spec, ".js") + ".ts"
	}
	return spec
}

var piDestructuredArrow = regexp.MustCompile(`\(([ \t]*)\{([^{}]+)\}([ \t]*)\)[ \t]*=>[ \t]*`)

// piRewriteDestructuredArrow lowers `({ a, b }) => body` callbacks to
// `(__pi_arg) => { const a = __pi_arg.a; const b = __pi_arg.b; body }`.
// ts2go accepts only named parameters; published extensions commonly use
// destructuring in array callbacks.
func piRewriteDestructuredArrow(source string) string {
	var out strings.Builder
	rest := source
	for {
		loc := piDestructuredArrow.FindStringSubmatchIndex(rest)
		if loc == nil {
			out.WriteString(rest)
			return out.String()
		}
		out.WriteString(rest[:loc[0]])
		pattern := rest[loc[4]:loc[5]]
		binding := "__pi_arg"
		out.WriteString("(" + rest[loc[2]:loc[3]] + binding + rest[loc[6]:loc[7]] + ") => {")
		for _, field := range strings.Split(pattern, ",") {
			field = strings.TrimSpace(field)
			if colon := strings.Index(field, ":"); colon >= 0 {
				field = strings.TrimSpace(field[colon+1:])
			}
			name := field
			member := binding + "." + field
			if equal := strings.Index(field, "="); equal >= 0 {
				name = strings.TrimSpace(field[:equal])
				member = strings.TrimSpace(field[equal+1:])
			}
			if name != "" {
				fmt.Fprintf(&out, "const %s = %s;", name, member)
			}
		}
		body, tail := arrowExpressionBody(rest[loc[1]:])
		out.WriteString("return " + body + ";}")
		rest = tail
	}
}

// arrowExpressionBody returns the expression body of an arrow function and the
// rest of the source after that body. The expression ends at the comma or
// closing parenthesis that closes the surrounding call.
func arrowExpressionBody(text string) (body, tail string) {
	depth := 0
	for i, r := range text {
		switch r {
		case '(', '[':
			depth++
		case ')':
			if depth == 0 {
				return strings.TrimRight(text[:i], " \t\r\n"), text[i:]
			}
			depth--
		case ']':
			depth--
		case ',':
			if depth == 0 {
				return strings.TrimRight(text[:i], " \t\r\n"), text[i:]
			}
		}
	}
	return text, ""
}

func piSourceFiles(workDir, entry string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(workDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if path != workDir && (name == "node_modules" || (name == "dist" && !strings.HasPrefix(filepath.ToSlash(entry), "dist/")) || name == "generated" || strings.HasPrefix(name, ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(d.Name(), ".ts") && !strings.HasSuffix(d.Name(), ".d.ts") {
			rel, err := filepath.Rel(workDir, path)
			if err != nil {
				return err
			}
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	return files, err
}

func synthesizePiAPIBridge(workDir, entry string) error {
	if ts2goPiSDKShimEnabled() {
		// T12: the pisdk shim path replaces the regex pipeline when selected;
		// the regex passes below stay the default until T6 deletes them.
		return synthesizePiSDKBridge(workDir, entry)
	}
	files, err := piSourceFiles(workDir, entry)
	if err != nil {
		return err
	}
	aliases, types, values := map[string]string{}, map[string]bool{}, map[string]bool{}
	// Canonical aliases cover both scopes even when a package imports only one
	for _, spec := range piAmbientSpecifiers() {
		aliases[spec] = piAmbientPackages[piCanonicalSpecifier(spec)]
	}
	for _, rel := range files {
		path := filepath.Join(workDir, filepath.FromSlash(rel))
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read extension source %s: %w", rel, err)
		}
		source := string(data)
		sdkClasses := map[string]bool{}
		source = rewritePiNodeImports(source, aliases)
		source = rewritePiImports(source, aliases, types, values, sdkClasses)
		source = piFixStubSpecifiers(source, rel)
		source = splitPiInlineTypeImports(source, types, values)
		source = rewritePiToolMethods(source)
		source = piRewriteDestructuredArrow(source)
		source = rewritePiPerformance(source)
		source = rewritePiUICustomGenerics(source)
		source = rewritePiErrors(source)
		source = rewritePiBufferCalls(source)
		source = rewritePiNamespaceBindings(source)
		source = rewritePiTUIConstruction(source)
		source = rewritePiSDKSubclasses(source, sdkClasses)
		source = rewritePiSpreadProperties(source)
		source = piRewriteThemeCalls(source)
		if rel == filepath.ToSlash(entry) {
			factory, rewritten, ok := rewritePiDefaultExport(workDir, entry, source)
			if !ok {
				return fmt.Errorf("plain Pi extension needs a default-exported registration function")
			}
			source = rewritten
			if factory != "__pi_extension" {
				source += "\nconst __pi_extension = " + factory + ";\n"
			}
			source += piAPIWrapper
		}
		if err := os.WriteFile(path, []byte(piAPIShim+"\n"+source), 0o644); err != nil {
			return fmt.Errorf("write bridged source %s: %w", rel, err)
		}
	}
	if err := writePiTsConfig(workDir); err != nil {
		return err
	}
	stubSources, err := writePiAmbientModules(workDir, aliases, types, values)
	if err != nil {
		return err
	}
	if err := writePiNodeModules(workDir); err != nil {
		return err
	}
	inputs := append([]string{}, files...)
	inputs = append(inputs, piGeneratedStubFiles(aliases)...)
	cfg := map[string]any{
		"entry":            piLocalModuleSpec(entry),
		"library":          true,
		"strict":           false,
		"hostABI":          "micropi/v1",
		"hostImport":       defaultTS2GoHostImport,
		"hostPackage":      defaultTS2GoHostPackage,
		"package":          "generated",
		"register":         "Register",
		"commands":         map[string]string{"*": "Command"},
		"events":           map[string]string{"*": "Event"},
		"moduleAliases":    aliases,
		"compilerOptions":  map[string]any{"allowImportingTsExtensions": true},
		"hostDeclarations": piHostDeclarationsFrom(append([]string{piAPIShim}, stubSources...)...),
	}
	if inputs != nil {
		cfg["include"] = inputs
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(workDir, "ts2go.json"), append(data, '\n'), 0o644)
}

// piHostDeclarationsFrom turns shim and stub ambient declarations into ts2go's
// host-call contract. Every __ts2goHost_* call in generated sources has an
// entry, including callback-owning registration functions.
func piHostDeclarationsFrom(sources ...string) map[string]any {
	decls := map[string]any{}
	for _, source := range sources {
		for _, match := range piHostDeclarationLine.FindAllStringSubmatch(source, -1) {
			entry := map[string]any{"ts": strings.TrimSpace(match[0])}
			if strings.Contains(match[2], "=> void") {
				entry["callbackOwner"] = "caller"
			}
			decls[strings.TrimPrefix(match[1], "__ts2goHost_")] = entry
		}
	}
	return decls
}

// writePiTsConfig pins contextual typing to the non-strict mode the bridge
// config uses. Published extensions often rely on Pi's loose callback types.
func writePiTsConfig(workDir string) error {
	config := "{\"compilerOptions\":{\"noImplicitAny\":false,\"strict\":false,\"lib\":[\"lib.es2022.d.ts\",\"lib.dom.d.ts\"]}}\n"
	return os.WriteFile(filepath.Join(workDir, "tsconfig.json"), []byte(config), 0o644)
}

// piRelativeSpecifier makes a synthesized module target importable as a local
// TS module while config.moduleAliases keeps the original package alias.
func piRelativeSpecifier(target string) string {
	return "./" + strings.TrimPrefix(target, "./")
}

func piStubTarget(spec string) string {
	canonical := piCanonicalSpecifier(spec)
	if target, ok := piAmbientPackages[canonical]; ok {
		return target
	}
	if target, ok := piNodeModules[spec]; ok {
		return target
	}
	if canonical != spec {
		return piAmbientPackages[canonical]
	}
	return ""
}

// piBareNodeBuiltins are Node builtin specifiers that extensions sometimes
// write without the "node:" prefix (import fs from "fs"). They resolve to the
// same synthesized shims as their node:-prefixed forms. Only the specifiers
// measured in the gallery corpus are aliased.
var piBareNodeBuiltins = []string{"fs", "path", "crypto"}

func init() {
	for _, bare := range piBareNodeBuiltins {
		spec := "node:" + bare
		target, ok := piNodeModules[spec]
		if !ok {
			continue
		}
		if _, exists := piNodeModules[bare]; exists {
			continue
		}
		piNodeModules[bare] = target
		piNodeMembers[bare] = piNodeMembers[spec]
		piNodeStubs[bare] = piNodeStubs[spec]
	}
}

// rewritePiNodeImports turns namespace imports into explicit named imports of
// only the node APIs the host can implement. Other members stay unresolved and
// are reported by ts2go instead of acquiring invented behavior.
func rewritePiNodeImports(source string, aliases map[string]string) string {
	for _, match := range piNamespaceImport.FindAllStringSubmatch(source, -1) {
		spec := strings.Trim(match[2], `"'`)
		if _, ok := piNodeModules[spec]; !ok {
			continue
		}
		binding := match[1]
		for _, member := range piNodeMembers[spec] {
			source = strings.ReplaceAll(source, binding+"."+member, binding+"_"+member)
		}
		// node:fs exposes the Dirent type for withFileTypes readdir results; rewrite
		// the type reference so it resolves against the shim's exported interface.
		if spec == "node:fs" || spec == "fs" {
			source = strings.ReplaceAll(source, binding+".Dirent", binding+"_Dirent")
		}
		// fs.promises.* is a nested namespace: rewrite it to the fs/promises shim.
		// Only the fs binding exposes a promises sub-namespace, so match it on the
		// canonical node:fs specifier.
		if spec == "node:fs" || spec == "fs" {
			if promisesTarget, ok := piNodeModules["node:fs/promises"]; ok {
				for _, member := range piNodeMembers["node:fs/promises"] {
					source = strings.ReplaceAll(source, binding+".promises."+member, binding+"_promises_"+member)
				}
				_ = promisesTarget
			}
		}
	}
	return piNamespaceImport.ReplaceAllStringFunc(source, func(text string) string {
		match := piNamespaceImport.FindStringSubmatch(text)
		spec := strings.Trim(match[2], `"'`)
		if _, ok := piNodeModules[spec]; !ok {
			return text
		}
		aliases[spec] = piNodeModules[spec]
		local := piRelativeSpecifier(piNodeModules[spec])
		var out strings.Builder
		for _, member := range piNodeMembers[spec] {
			// Only emit an import for a member the source actually references. The
			// member list is the full supported surface, and a blanket import of every
			// member both bloats the stub and collides with TypeScript keywords: a
			// member named "type" would render `import { type as os_type }`, which
			// tsgo parses as a type modifier and rejects.
			if !strings.Contains(source, match[1]+"_"+member) {
				continue
			}
			fmt.Fprintf(&out, "import { %s as %s_%s } from \"%s\";\n", member, match[1], member, local)
		}
		// Dirent is a type-only export; the named import carries no runtime code
		// because ts2go lowers Import to a marker statement.
		if (spec == "node:fs" || spec == "fs") && strings.Contains(source, match[1]+"_Dirent") {
			fmt.Fprintf(&out, "import { Dirent as %s_Dirent } from \"%s\";\n", match[1], local)
		}
		// Emit fs_promises_* imports from the fs/promises shim when the source uses
		// the fs.promises sub-namespace.
		if spec == "node:fs" || spec == "fs" {
			if promisesLocal, ok := piNodeModules["node:fs/promises"]; ok {
				for _, member := range piNodeMembers["node:fs/promises"] {
					if strings.Contains(source, match[1]+"_promises_"+member) {
						fmt.Fprintf(&out, "import { %s as %s_promises_%s } from \"%s\";\n", member, match[1], member, piRelativeSpecifier(promisesLocal))
					}
				}
			}
		}
		return out.String()
	})
}

// rewritePiImports removes type-only imports of Pi packages and aliases value
// imports to synthesized local modules. Bare specifiers outside the known set
// are left alone so ts2go reports them instead of hiding a missing dependency.
func rewritePiImports(source string, aliases map[string]string, types, values, sdkClasses map[string]bool) string {
	source = piTypeImport.ReplaceAllStringFunc(source, func(text string) string {
		match := piTypeImport.FindStringSubmatch(text)
		spec := strings.Trim(match[2], `"'`)
		target := piStubTarget(spec)
		if target == "" {
			return text
		}
		aliases[spec] = target
		collectBindings(match[1], nil, types)
		// Imported names that are classes in Pi need local ambient aliases for
		// type positions even when the shim declares no runtime value.
		collectSDKClassBindings(match[1], sdkClasses)
		return strings.Replace(text, spec, piRelativeSpecifier(target), 1)

	})
	source = splitPiInlineTypeImports(source, types, values)
	source = piValueImport.ReplaceAllStringFunc(source, func(text string) string {
		match := piValueImport.FindStringSubmatch(text)
		spec := strings.Trim(match[2], `"'`)
		target := piStubTarget(spec)
		if target == "" {
			return text
		}
		aliases[spec] = target
		// Value imports supply the class bindings used in extends clauses and
		// constructor calls, including `X as Y` spellings.
		collectSDKClassBindings(match[1], sdkClasses)
		if _, node := piNodeModules[spec]; node {
			var out strings.Builder
			for _, part := range strings.Split(match[1], ",") {
				member := strings.TrimSpace(part)
				if member == "" {
					continue
				}
				fmt.Fprintf(&out, "import { %s } from \"%s\";\n", member, piRelativeSpecifier(target))
			}
			return out.String()
		}
		named, typed := []string{}, []string{}
		for _, part := range strings.Split(match[1], ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			if strings.HasPrefix(part, "type ") {
				typed = append(typed, strings.TrimSpace(strings.TrimPrefix(part, "type ")))
				continue
			}
			named = append(named, part)
		}
		collectBindings(strings.Join(typed, ","), nil, types)
		collectBindings(strings.Join(named, ","), values, nil)
		var out strings.Builder
		local := piRelativeSpecifier(target)
		if len(typed) > 0 {
			out.WriteString("import type { " + strings.Join(typed, ", ") + " } from \"" + local + "\";\n")
		}
		if len(named) > 0 {
			out.WriteString("import { " + strings.Join(named, ", ") + " } from \"" + local + "\";\n")
		}
		return out.String()
	})
	source = piDefaultImport.ReplaceAllStringFunc(source, func(text string) string {
		match := piDefaultImport.FindStringSubmatch(text)
		spec := strings.Trim(match[2], `"'`)
		target := piStubTarget(spec)
		if target == "" {
			return text
		}
		aliases[spec] = target
		if _, node := piNodeModules[spec]; node {
			binding := match[1]
			for _, member := range piNodeMembers[spec] {
				source = strings.ReplaceAll(source, binding+"."+member, binding+"_"+member)
			}
			var out strings.Builder
			for _, member := range piNodeMembers[spec] {
				// Only emit an import for a member the source actually references; a
				// member named "type" would otherwise render a malformed `import { type as … }`.
				if !strings.Contains(source, binding+"_"+member) {
					continue
				}
				fmt.Fprintf(&out, "import { %s as %s_%s } from \"%s\";\n", member, binding, member, piRelativeSpecifier(target))
			}
			return out.String()
		}
		values["default"] = true
		return strings.Replace(text, spec, piRelativeSpecifier(target), 1)
	})
	return source
}

// rewritePiToolMethods lowers object-literal `async execute(...) { ... }` to a
// property assignment. ts2go validates object methods as unsupported members;
// the arrow function keeps the body and argument list unchanged.
func rewritePiToolMethods(source string) string {
	for {
		match := piToolExecuteMethod.FindStringSubmatchIndex(source)
		if match == nil {
			return source
		}
		indent := source[match[2]:match[3]]
		brace := strings.IndexByte(source[match[5]:], '{')
		if brace < 0 {
			return source
		}
		start := match[5] + brace
		depth, end := 0, -1
		for i := start; i < len(source); i++ {
			switch source[i] {
			case '{':
				depth++
			case '}':
				depth--
				if depth == 0 {
					end = i + 1
				}
			}
			if end >= 0 {
				break
			}
		}
		if end < 0 {
			return source
		}
		replacement := indent + "execute: async (" + source[match[4]:match[5]] + ") => " + source[start:end]
		source = source[:match[0]] + replacement + source[end:]
	}
}

func rewritePiPerformance(source string) string {
	return piPerformanceCall.ReplaceAllString(source, "__ts2goHost_performanceNow()")
}

// rewritePiUICustomGenerics erases type arguments from local UI.custom calls:
// ts2go compiles the shim method as an untyped call that rejects them.
func rewritePiUICustomGenerics(source string) string {
	return piUICustomGeneric.ReplaceAllString(source, "$1(")
}

// rewritePiErrors avoids ts2go's unsupported Error inheritance by substituting
// a plain local class; only compilation, not error runtime semantics, matters.
func rewritePiErrors(source string) string {
	return piNewError.ReplaceAllString(source, "new __PiError(")
}

func rewritePiBufferCalls(source string) string {
	source = piBufferFromBase64.ReplaceAllString(source, "__pi_bufferFromBase64($1)")
	source = piBufferFromUtf8.ReplaceAllString(source, "$1")
	return piBufferToString.ReplaceAllString(source, "")
}

// splitPiInlineTypeImports turns `import { value, type T }` into two imports
// before the main rewrite pass, which only matches pure value or type imports.
func splitPiInlineTypeImports(source string, types, values map[string]bool) string {
	return piValueImport.ReplaceAllStringFunc(source, func(text string) string {
		match := piValueImport.FindStringSubmatch(text)
		if !strings.Contains(match[1], "type ") {
			return text
		}
		named, typed := []string{}, []string{}
		for _, part := range strings.Split(match[1], ",") {
			part = strings.TrimSpace(part)
			if strings.HasPrefix(part, "type ") {
				typed = append(typed, strings.TrimSpace(strings.TrimPrefix(part, "type ")))
				continue
			}
			named = append(named, part)
		}
		spec := strings.Trim(match[2], `"'`)
		// The rewritten `import type` lines are emitted after the plain type
		// import pass has already run, so collect the type bindings here.
		if len(typed) > 0 {
			collectBindings(strings.Join(typed, ","), nil, types)
		}
		var out strings.Builder
		if len(typed) > 0 {
			fmt.Fprintf(&out, "import type { %s } from \"%s\";\n", strings.Join(typed, ", "), spec)
		}
		if len(named) > 0 {
			fmt.Fprintf(&out, "import { %s } from \"%s\";\n", strings.Join(named, ", "), spec)
		}
		return out.String()
	})
}

func collectBindings(list string, values, types map[string]bool) {
	for _, part := range strings.Split(list, ",") {
		part = strings.TrimSpace(part)
		isType := strings.HasPrefix(part, "type ")
		if isType {
			part = strings.TrimSpace(strings.TrimPrefix(part, "type "))
		}
		match := piImportBinding.FindStringSubmatch(part)
		if match == nil {
			continue
		}
		name := match[1]
		if isType {
			if types != nil {
				types[name] = true
			}
			continue
		}
		if values != nil {
			values[name] = true
		}
		if types != nil {
			types[name] = true
		}
	}
}

// piSDKClassTypes lists SDK value exports that are classes in Pi. They need
// local ambient aliases so annotations and `new` calls type-check; runtime
// behavior comes from the synthesized shims, never from the SDK packages.
var piSDKClassTypes = map[string]bool{
	"CustomEditor":  true,
	"Text":          true,
	"Container":     true,
	"DynamicBorder": true,
}

func sdkClassType(name string) bool {
	return piSDKClassTypes[name]
}

func collectSDKClassBindings(list string, classes map[string]bool) {
	for _, part := range strings.Split(list, ",") {
		imported, local := piImportedName(part)
		if sdkClassType(imported) {
			classes[local] = true
		}
	}
}

// rewritePiDefaultExport returns the factory expression the Register wrapper
// invokes. It handles named/anonymous default functions and async functions,
// parenthesized function/arrow expressions, identifier defaults, named factory
// exports, and local default re-exports whose source is rewritten in place.
func rewritePiDefaultExport(workDir, entry, source string) (factory, rewritten string, ok bool) {
	if piDefaultExportFunc.MatchString(source) {
		rewritten = piDefaultExportFunc.ReplaceAllString(source, "${1}const __pi_extension = $2")
		return "__pi_extension", rewritten, true
	}
	if piDefaultExportParen.MatchString(source) {
		rewritten = piDefaultExportParen.ReplaceAllString(source, "${1}const __pi_extension = $2")
		return "__pi_extension", rewritten, true
	}

	rewritten = source
	for _, match := range piDefaultReExport.FindAllStringSubmatch(source, -1) {
		spec := match[1]
		target := resolvePiLocalModule(workDir, entry, spec)
		if target == "" {
			continue
		}
		data, err := os.ReadFile(target)
		if err != nil {
			continue
		}
		if !piDefaultExportFunc.Match(data) && !piDefaultExportParen.Match(data) && !piDefaultExportIdent.Match(data) {
			continue
		}
		if err := os.WriteFile(target, []byte(rewriteLocalPiFactory(string(data))), 0o644); err != nil {
			continue
		}
		rewritten = strings.Replace(rewritten, match[0], "import { __pi_extension } from "+strconv.Quote(piLocalModuleSpec(spec))+";", 1)
		return "__pi_extension", rewritten, true
	}
	for _, match := range piNamedExport.FindAllStringSubmatch(source, -1) {
		for _, part := range strings.Split(match[1], ",") {
			part = strings.TrimSpace(part)
			fields := strings.Fields(part)
			if len(fields) >= 3 && fields[1] == "as" && fields[2] == "default" {
				return fields[0], rewritten, true
			}
			if len(fields) == 3 && fields[0] == "default" && fields[1] == "as" {
				return fields[2], rewritten, true
			}
			if len(fields) == 1 && fields[0] != "default" && piLocalFactoryDeclared(source, fields[0]) {
				rewritten = strings.Replace(rewritten, match[0], "", 1)
				return fields[0], rewritten, true
			}
		}
	}
	found := false
	rewritten = piLocalDefaultImport.ReplaceAllStringFunc(rewritten, func(text string) string {
		if found {
			return text
		}
		match := piLocalDefaultImport.FindStringSubmatch(text)
		binding, spec := match[2], match[3]
		exportMatch := piDefaultExportIdent.FindStringSubmatch(rewritten)
		if exportMatch == nil || exportMatch[2] != binding {
			return text
		}
		target := resolvePiLocalModule(workDir, entry, spec)
		if target == "" {
			return text
		}
		data, err := os.ReadFile(target)
		if err != nil {
			return text
		}
		dep := string(data)
		if !piDefaultExportFunc.MatchString(dep) && !piDefaultExportParen.MatchString(dep) && !piDefaultExportIdent.MatchString(dep) {
			return text
		}
		if err := os.WriteFile(target, []byte(rewriteLocalPiFactory(dep)), 0o644); err != nil {
			return text
		}
		found = true
		return match[1] + "import { __pi_extension as " + binding + " } from " + strconv.Quote(piLocalModuleSpec(spec)) + ";\n"
	})
	if found {
		rewritten = strings.Replace(rewritten, piDefaultExportIdent.FindString(rewritten), "", 1)
		return "__pi_extension", rewritten, true
	}
	if piDefaultExportIdent.MatchString(rewritten) {
		rewritten = piDefaultExportIdent.ReplaceAllString(rewritten, "${1}const __pi_extension = $2;")
		return "__pi_extension", rewritten, true
	}
	return "", source, false
}

func piLocalFactoryDeclared(source, name string) bool {
	patterns := []*regexp.Regexp{
		regexp.MustCompile(`(?m)^\s*(?:export\s+)?(?:async\s+)?function\s+` + regexp.QuoteMeta(name) + `\b`),
		regexp.MustCompile(`(?m)^\s*(?:export\s+)?(?:const|let|var)\s+` + regexp.QuoteMeta(name) + `\b`),
	}
	for _, re := range patterns {
		if re.MatchString(source) {
			return true
		}
	}
	return false
}

func rewriteLocalPiFactory(source string) string {
	if piDefaultExportFunc.MatchString(source) {
		return piDefaultExportFunc.ReplaceAllString(source, "${1}export const __pi_extension = $2")
	}
	if piDefaultExportParen.MatchString(source) {
		return piDefaultExportParen.ReplaceAllString(source, "${1}export const __pi_extension = $2")
	}
	return piDefaultExportIdent.ReplaceAllString(source, "${1}export const __pi_extension = $2;")
}

func resolvePiLocalModule(workDir, entry, spec string) string {
	if !strings.HasPrefix(spec, ".") {
		return ""
	}
	dir := filepath.Dir(filepath.Join(workDir, filepath.FromSlash(entry)))
	path := filepath.Join(dir, filepath.FromSlash(spec))
	if strings.HasSuffix(path, ".js") {
		path = strings.TrimSuffix(path, ".js") + ".ts"
	}
	return path
}

// writePiAmbientModules writes one local TS module per imported Pi package.
// Type names are synthesized from the imports; value stubs cover only the
// small set the host can support natively.
func writePiAmbientModules(workDir string, aliases map[string]string, types, values map[string]bool) ([]string, error) {
	var sources []string
	seen := map[string]bool{}
	for _, spec := range piAmbientSpecifiers() {
		target, ok := aliases[spec]
		if !ok || seen[target] {
			continue
		}
		spec = piCanonicalSpecifier(spec)
		seen[target] = true
		body := piAmbientModule(spec, types, values)
		if err := os.WriteFile(filepath.Join(workDir, filepath.FromSlash(target)), []byte(body), 0o644); err != nil {
			return nil, fmt.Errorf("write ambient module %s: %w", target, err)
		}
		sources = append(sources, body)
	}
	return sources, nil
}

// writePiNodeModules emits synthesized shims for Node builtins extensions
// import; otherwise rewritten imports point at files that do not exist.
func writePiNodeModules(workDir string) error {
	for spec, target := range piNodeModules {
		if err := os.WriteFile(filepath.Join(workDir, filepath.FromSlash(target)), []byte(piNodeStubs[spec]), 0o644); err != nil {
			return fmt.Errorf("write node shim %s: %w", target, err)
		}
	}
	return nil
}

func piGeneratedStubFiles(aliases map[string]string) []string {
	seen := map[string]bool{}
	files := []string{}
	for _, spec := range piAmbientSpecifiers() {
		if target, ok := aliases[spec]; ok && !seen[target] {
			seen[target] = true
			files = append(files, target)
		}
	}
	for _, target := range piNodeModules {
		if !seen[target] {
			seen[target] = true
			files = append(files, target)
		}
	}
	return files
}

// piGenericType lists imported aliases extensions instantiate with type
// arguments. All other ambient aliases remain plain `any` declarations.
func piGenericType(name string) bool {
	switch name {
	case "ToolDefinition", "AgentTool", "ExtensionToolDefinition", "ToolDef", "RegisteredTool", "Model":
		return true
	}
	return false
}

// piCompleteShim is the shared host-backed completion shim. compat, pi-ai and
// any module importing complete/completeSimple/streamSimple get it verbatim;
// the dedup in piWriteValueStubs guarantees it is emitted at most once.
const piCompleteShim = `declare function __ts2goHost_getenv(name: string): string;
declare function __ts2goHost_modelStream(model: string, request: string, options: string): string;
function __pi_complete(model: any, request: any, options: any): any {
  const env = options && options.env ? options.env : {};
  const get = (name: string): string => {
    const scoped = env[name];
    const value = scoped !== undefined && scoped !== null && scoped !== "" ? scoped : __ts2goHost_getenv(name);
    return value === undefined || value === null ? "" : String(value);
  };
  const provider = model.provider && model.provider.id ? model.provider.id : model.provider;
  const federation = provider === "anthropic" && model.api === "anthropic-messages" &&
    get("ANTHROPIC_FEDERATION_RULE_ID") !== "" && get("ANTHROPIC_ORGANIZATION_ID") !== "" && get("ANTHROPIC_IDENTITY_TOKEN_FILE") !== "";
  if (!federation && (!options || (!options.apiKey && !options.headers))) {
    return { stopReason: "error", errorMessage: "No API key for provider: " + provider };
  }
  return JSON.parse(__ts2goHost_modelStream(JSON.stringify(model), JSON.stringify(request), JSON.stringify(options || {})));
}
export function complete(model: any, request: any, options: any): any {
  return __pi_complete(model, request, options);
}
export function completeSimple(model: any, request: any, options: any): any {
  return __pi_complete(model, request, options);
}
export function streamSimple(model: any, request: any, options: any): any {
  return __pi_complete(model, request, options);
}
`

// piBuildSessionContextStub reconstructs a session context from raw entries so
// callers can read .messages / .thinkingLevel / .model without the SDK.
const piBuildSessionContextStub = `export function buildSessionContext(entries: any, leafId?: any): any {
  return { messages: entries || [], thinkingLevel: "", model: null };
}
`

// piDefaultResourceLoaderStub mirrors the loader contract used by inline
// extension naming: construct with options, reload(), then getExtensions().
const piDefaultResourceLoaderStub = `export class DefaultResourceLoader {
  constructor(options?: any) {}
  async reload(): Promise<void> { return; }
  getExtensions(): any { return { extensions: [] }; }
}
`

// piGetCapabilitiesStub is a pure-API placeholder; staged fixtures only need it
// to type-check.
const piGetCapabilitiesStub = `export function getCapabilities(): any { return {}; }
`

// piCreateAssistantMessageEventStreamStub is a pure-API placeholder.
const piCreateAssistantMessageEventStreamStub = `export function createAssistantMessageEventStream(...args: any[]): any { return {}; }
`

// piParseFrontmatterStub mirrors Pi's parseFrontmatter (utils/frontmatter.ts):
// the parsed YAML header and trimmed body of a markdown document. It is typed
// as a real generic function (not `any`) so extensions that pass type arguments
// (parseFrontmatter<Record<string, unknown>>(content)) type-check; the host
// bridge returns the same { frontmatter, body } shape the Node runtime does.
const piParseFrontmatterStub = `declare function __ts2goHost_parseFrontmatter(content: string): string;
export function parseFrontmatter<T = Record<string, unknown>>(content: string): { frontmatter: T; body: string } {
  return JSON.parse(__ts2goHost_parseFrontmatter(content));
}
`

// piValueStubs is the single seam for value-stub coverage. Every ambient module
// derives its value exports from the parsed-import map via piWriteValueStubs; a
// name listed here gets its hand-written shim, and any other imported value
// falls back to a generic `any` export. T32's host-method / object-property
// coverage plugs into the same loop.
var piValueStubs = map[string]string{
	"getAgentDir":                       piGetAgentDirStub,
	"defineTool":                        piDefineToolStub,
	"fetch":                             piFetchStub,
	"fetchText":                         piFetchStub,
	"readFile":                          piReadFileStub,
	"truncateHead":                      piTruncateHeadStub,
	"createBashTool":                    piBashToolStub,
	"buildSessionContext":               piBuildSessionContextStub,
	"DefaultResourceLoader":             piDefaultResourceLoaderStub,
	"getCapabilities":                   piGetCapabilitiesStub,
	"createAssistantMessageEventStream": piCreateAssistantMessageEventStreamStub,
	"complete":                          piCompleteShim,
	"completeSimple":                    piCompleteShim,
	"streamSimple":                      piCompleteShim,
	"StringEnum":                        piStringEnumStub,
	"parseFrontmatter":                  piParseFrontmatterStub,
}

// ts2goShimFingerprint returns a stable digest of the Pi shim-generation surface
// (the ambient package list and the value-stub table). The extension-binary cache
// key is computed from the staged source BEFORE buildTs2go synthesizes the ambient
// Pi stubs, so without this a builder change that alters the shims (e.g. adding a
// value stub) would not invalidate an already-published binary and a stale one
// would keep being served. Folding this in makes the cache key track the shim
// output the compiler actually consumes.
func ts2goShimFingerprint() string {
	h := sha256.New()
	// piAPIShim is prepended verbatim to every staged ts2go source, so it is part
	// of the shim surface the compiler consumes; fold it in so a change to the
	// bridge (e.g. the __PiError class) invalidates an already-published binary.
	_, _ = io.WriteString(h, "apishim\x00"+piAPIShim+"\x00")
	for _, spec := range piAmbientSpecifiers() {
		_, _ = io.WriteString(h, "pkg\x00"+spec+"\x00"+piAmbientPackages[piCanonicalSpecifier(spec)]+"\x00")
	}
	stubs := make([]string, 0, len(piValueStubs))
	for name := range piValueStubs {
		stubs = append(stubs, name)
	}
	sort.Strings(stubs)
	for _, name := range stubs {
		_, _ = io.WriteString(h, "stub\x00"+name+"\x00"+piValueStubs[name]+"\x00")
	}
	// T12: the pipeline selection and the embedded shim sources are part of the
	// shim surface the compiler consumes; folding them in keeps a cached
	// extension binary from being served across a shim-path switch or a shim
	// source change.
	if ts2goPiSDKShimEnabled() {
		_, _ = io.WriteString(h, "pisdk\x00"+pisdkShimFingerprint()+"\x00")
	}
	return hex.EncodeToString(h.Sum(nil))
}

// piWriteValueStubs emits the value exports for one ambient module. It is the
// derive-from-parsed-imports mechanism: names come from the values map, not a
// hardcoded per-specifier list. Names owned by another mechanism are skipped —
// default bindings, namespace-renamed bindings (piNamespaceValueNames), and the
// ambient SDK classes (piSDKClassTypes) declared by the class loop.
func piWriteValueStubs(body *strings.Builder, values map[string]bool) {
	emitted := map[string]bool{}
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if name == "default" {
			continue
		}
		if _, renamed := piNamespaceValueNames[name]; renamed {
			continue
		}
		if piSDKClassTypes[name] {
			continue
		}
		if shim, ok := piValueStubs[name]; ok {
			if !emitted[shim] {
				body.WriteString(shim)
				emitted[shim] = true
			}
			continue
		}
		fmt.Fprintf(body, "export declare const %s: any;\n", name)
	}
}

// piExtensionAPIInterface types the `pi` parameter structurally instead of
// as `any`: TypeScript rejects type arguments on calls to untyped (any)
// functions (TS2347), so extensions that call generic Pi methods
// (registerEntryRenderer<T>, appendEntry<T>) need a real signature. The index
// signature keeps every other member permissive; runtime coverage is still
// enforced fail-closed by the Pi class stub.
const piExtensionAPIInterface = `export interface ExtensionAPI {
  registerEntryRenderer<T = any>(type: string, renderer: (entry: any, options: { expanded: boolean }, theme: any, width?: number) => any): void;
  registerMessageRenderer<T = any>(type: string, renderer: (message: any, options: { expanded: boolean; outputPad: boolean }, theme: any, width?: number) => any): void;
  appendEntry<T = any>(customType: string, data: T): boolean;
  [member: string]: any;
}
`

func piAmbientModule(spec string, types, values map[string]bool) string {
	var body strings.Builder
	body.WriteString("// Synthesized ambient stub; pi sources are never modified.\n")
	for name := range types {
		if name == "ExtensionAPI" {
			body.WriteString(piExtensionAPIInterface)
			continue
		}
		if piGenericType(name) {
			fmt.Fprintf(&body, "export type %s<T = any, R = any, S = any> = any;\n", name)
		} else {
			fmt.Fprintf(&body, "export type %s = any;\n", name)
		}
	}
	for _, name := range []string{"ExtensionAPI", "ExtensionContext", "ExtensionCommandContext", "SlashCommandInfo", "Model", "Component", "Theme", "ToolInfo"} {
		if types[name] {
			continue
		}
		if name == "ExtensionAPI" {
			body.WriteString(piExtensionAPIInterface)
			continue
		}
		fmt.Fprintf(&body, "export type %s = any;\n", name)
	}
	for _, name := range []string{"CustomEditor", "Text", "Container", "DynamicBorder"} {
		if types[name] || values[name] {
			fmt.Fprintf(&body, "export declare class %s { constructor(...args: any[]); }\n", name)
		}
	}
	if spec == "@earendil-works/pi-tui" {
		body.WriteString(piTUIStub)
		return body.String()
	}
	if spec == "@earendil-works/pi-ai/compat" {
		body.WriteString(piCompleteShim)
		return body.String()
	}
	if stub, ok := piNodeStubs[spec]; ok {
		body.WriteString(stub)
		return body.String()
	}
	if spec == "@earendil-works/pi-ai" && values["Type"] {
		body.WriteString(piTypeStub)
	}
	if spec != "@earendil-works/pi-coding-agent" {
		if values["Text"] {
			body.WriteString(piCodeAgentTextStub)
		}
		piWriteValueStubs(&body, values)
		return body.String()
	}
	if values["DynamicBorder"] {
		body.WriteString(piDynamicBorderStub)
	}
	if values["Text"] {
		body.WriteString(piCodeAgentTextStub)
	}
	piWriteValueStubs(&body, values)
	return body.String()
}

const piGetAgentDirStub = `declare function __ts2goHost_homedir(): string;
export function getAgentDir(): string { return __ts2goHost_homedir(); }
`

// piDefineToolStub mirrors Pi's defineTool: an identity function that only
// brands the tool definition. Without it, extensions importing defineTool
// (the canonical tool example shape) call an undefined binding at module
// init and crash the generated binary.
const piDefineToolStub = `export function defineTool(tool: any): any { return tool; }
`

// piStringEnumStub mirrors Pi's StringEnum (packages/ai/src/utils/string-enum.ts):
// a string-enum schema `{ type: "string", enum: values }` with optional
// description/default. Without it, extensions importing StringEnum from pi-ai
// (e.g. pi-insights' tool/insight schemas) get an undefined binding and crash
// the generated binary at module init when the schema is constructed.
const piStringEnumStub = `export function StringEnum(values: any, options?: any): any {
  const schema: any = { type: "string", enum: values };
  if (options && options.description) {
    schema.description = options.description;
  }
  if (options && options.default !== undefined) {
    schema.default = options.default;
  }
  return schema;
}
`
const piFetchStub = `declare function __ts2goHost_fetchText(url: string): string;
export function fetch(url: string): string { return __ts2goHost_fetchText(url); }
export function fetchText(url: string): string { return __ts2goHost_fetchText(url); }
`
const piReadFileStub = `declare function __ts2goHost_readFile(path: string): string;
export function readFile(path: string, encoding?: string): string { return __ts2goHost_readFile(path); }
`
const piTruncateHeadStub = `export function truncateHead(text: string, maxLines: number): string {
  let seen = 0;
  for (let i = 0; i < text.length; i = i + 1) {
    if (text.charAt(i) === "\n") {
      seen = seen + 1;
      if (seen >= maxLines) return text.substring(0, i);
    }
  }
  return text;
}
`
const piBashToolStub = `export function createBashTool(cwd: string, opts?: any): any {
  return { name: "bash", description: "", parameters: {}, execute: () => "" };
}
`
const piBufferStub = `export class Buffer {
  static from(text: string, encoding?: string): string { return text; }
}
`

// piTUIValueStub declares the pi-tui value surface. Box/Markdown/Spacer are
// classes so extensions can `new` them (ts2go lowers `new` on imported
// classes once the symbol table names the declaration kind). Text stays a
// factory function because the builder renames its imports and upstream code
// calls it without `new`.
const piTUIValueStub = `class __pi_TextImpl {
  toString(): string { return ""; }
}
export function __pi_Text(...args: any[]): any { return new __pi_TextImpl(); }
class __pi_ContainerImpl {
  addChild(child: any): void {}
}
export function __pi_Container(): any { return new __pi_ContainerImpl(); }
class __pi_DynamicBorderImpl {
  constructor(format?: (s: string) => string) {}
  render(width: number): string[] { return []; }
  handleInput(data: string): void {}
  invalidate(): void {}
}
export function __pi_DynamicBorder(format?: (s: string) => string): any { return new __pi_DynamicBorderImpl(format); }
export class Box {
  constructor(...args: any[]) {}
  addChild(child: any): void {}
  removeChild(child: any): void {}
  toString(): string { return ""; }
  render(width: number): string[] { return []; }
}
export class Markdown {
  constructor(...args: any[]) {}
  toString(): string { return ""; }
  render(width: number): string[] { return []; }
}
export class Spacer {
  constructor(...args: any[]) {}
  toString(): string { return ""; }
  render(width: number): string[] { return []; }
}
export class SelectList {
  constructor(items: any[], maxHeight: number, options?: any) {}
  setSelectedIndex(index: number): void {}
  onSelect: ((item: any) => void) | undefined;
  onCancel: (() => void) | undefined;
  render(width: number): string[] { return []; }
  invalidate(): void {}
  handleInput(data: string): void {}
}
export class SettingsList {
  constructor(items: any[], maxHeight: number, theme: any, onValueChange?: (id: string, value: any) => void, onClose?: () => void, options?: any) {}
  render(width: number): string[] { return []; }
  invalidate(): void {}
  handleInput(data: string): void {}
}
`
const piCodeAgentTextStub = `class __pi_TextImpl {
  toString(): string { return ""; }
}
export function __pi_Text(...args: any[]): any { return new __pi_TextImpl(); }
`
const piDynamicBorderStub = `class __pi_DynamicBorderImpl {
  constructor(format?: (s: string) => string) {}
  render(width: number): string[] { return []; }
  handleInput(data: string): void {}
  invalidate(): void {}
}
export function __pi_DynamicBorder(format?: (s: string) => string): any { return new __pi_DynamicBorderImpl(format); }
`
const piTUIStub = `export function hyperlink(text: string, url: string): string { return text; }
declare function __ts2goHost_visibleWidth(text: string): number;
declare function __ts2goHost_truncateToWidth(text: string, maxWidth: number, ellipsis: string, pad: boolean): string;
declare function __ts2goHost_stripTerminalSequences(text: string): string;
export function visibleWidth(text: string): number { return __ts2goHost_visibleWidth(text); }
export function truncateToWidth(text: string, maxWidth: number, ellipsis: string = "...", pad: boolean = false): string {
  return __ts2goHost_truncateToWidth(text, maxWidth, ellipsis, pad);
}
export function stripTerminalSequences(text: string): string { return __ts2goHost_stripTerminalSequences(text); }
export function matchesKey(data: string, key: string): boolean {
  if (key === "enter" || key === "return") return data === "\r" || data === "\n";
  if (key === "escape" || key === "esc") return data === "\x1b";
  if (key === "tab") return data === "\t";
  if (key === "backspace") return data === "\x7f" || data === "\b";
  return false;
}
` + piTUIValueStub

const piTypeStub = `class __pi_SchemaImpl {
  Object(x: any): any { return x; }
  String(x?: any): any { return { type: "string", description: x && x.description ? x.description : "" }; }
  Number(x?: any): any { return { type: "number" }; }
  Integer(x?: any): any { return { type: "integer" }; }
  Boolean(x?: any): any { return { type: "boolean" }; }
  Any(...args: any[]): any { return {}; }
  Unknown(...args: any[]): any { return {}; }
  Never(...args: any[]): any { return {}; }
  Null(...args: any[]): any { return { type: "null" }; }
  Optional(x: any): any { return x; }
  Nullable(x: any): any { return x; }
  Array(x: any): any { return { type: "array", items: x }; }
  Tuple(...args: any[]): any { return { type: "array" }; }
  Union(...args: any[]): any { return { anyOf: args }; }
  Intersect(...args: any[]): any { return { allOf: args }; }
  Record(...args: any[]): any { return { type: "object" }; }
  Literal(...args: any[]): any { return {}; }
  Enum(x: any): any { return { enum: x }; }
  TemplateLiteral(...args: any[]): any { return { type: "string" }; }
  Partial(x: any): any { return x; }
  Required(x: any): any { return x; }
  Pick(x: any, ...args: any[]): any { return x; }
  Omit(x: any, ...args: any[]): any { return x; }
  KeyOf(x: any): any { return {}; }
}
export const __pi_schema = new __pi_SchemaImpl();
`

var piNodeStubs = map[string]string{
	"node:child_process": `declare function __ts2goHost_execSync(command: string, opts: any): string;
declare function __ts2goHost_execFileSync(file: string, args: string, opts: any): string;
declare function __ts2goHost_spawnSync(file: string, args: string, opts: any): any;
declare function __ts2goHost_spawn(command: string, args: string, opts: any): any;
export interface ExecFileOptions { cwd?: string; env?: Record<string, string> | undefined; encoding?: string | null; timeout?: number; maxBuffer?: number; killSignal?: string | number; uid?: number; gid?: number; shell?: boolean | string; }
export interface SpawnOptions { cwd?: string; env?: Record<string, string> | undefined; encoding?: string | null; timeout?: number; stdio?: any; shell?: boolean | string; uid?: number; gid?: number; }
export type ChildProcess = any;
export type ChildProcessWithoutNullStreams = any;
export function execSync(command: string, opts?: any): string { return __ts2goHost_execSync(command, opts); }
export function execFileSync(file: string, args?: string[], opts?: any): string { return __ts2goHost_execFileSync(file, JSON.stringify(args || []), opts); }
export function spawnSync(file: string, args?: string[], opts?: any): any { return __ts2goHost_spawnSync(file, JSON.stringify(args || []), opts); }
export function spawn(command: string, args?: string[], opts?: SpawnOptions): any { return __ts2goHost_spawn(command, JSON.stringify(args || []), opts); }
`,
	"node:crypto": `declare function __ts2goHost_hash(algo: string, data: string, encoding: string): string;
declare function __ts2goHost_hmac(algo: string, key: string, data: string, encoding: string): string;
declare function __ts2goHost_randomBytesHex(n: number): string;
declare function __ts2goHost_randomBytesEncode(hexstr: string, encoding: string): string;
declare function __ts2goHost_randomUUID(seed: string): string;
declare function __ts2goHost_randomInt(lo: number, hi: number): number;
declare function __ts2goHost_timingSafeEqual(a: string, b: string): boolean;
class __pi_Hash {
  algo: string;
  buf: string;
  constructor(algo: string) { this.algo = algo; this.buf = ""; }
  update(data: string): __pi_Hash { this.buf = this.buf + data; return this; }
  digest(encoding?: string): string { return __ts2goHost_hash(this.algo, this.buf, encoding || "hex"); }
}
class __pi_Hmac {
  algo: string;
  key: string;
  buf: string;
  constructor(algo: string, key: string) { this.algo = algo; this.key = key; this.buf = ""; }
  update(data: string): __pi_Hmac { this.buf = this.buf + data; return this; }
  digest(encoding?: string): string { return __ts2goHost_hmac(this.algo, this.key, this.buf, encoding || "hex"); }
}
class __pi_RandomBytes {
  hex: string;
  constructor(hex: string) { this.hex = hex; }
  toString(encoding?: string): string {
    if (!encoding || encoding === "hex") { return this.hex; }
    return __ts2goHost_randomBytesEncode(this.hex, encoding);
  }
}
export function createHash(algo: string): __pi_Hash { return new __pi_Hash(algo); }
export function createHmac(algo: string, key: string): __pi_Hmac { return new __pi_Hmac(algo, key); }
export function randomUUID(): string { return __ts2goHost_randomUUID(""); }
export function randomBytes(n: number): __pi_RandomBytes { return new __pi_RandomBytes(__ts2goHost_randomBytesHex(n)); }
export function randomInt(min: number, max?: number): number { return __ts2goHost_randomInt(max === undefined ? 0 : min, max === undefined ? min : max); }
export function timingSafeEqual(a: string, b: string): boolean { return __ts2goHost_timingSafeEqual(a, b); }
`,
	"node:fs": `declare function __ts2goHost_fileExists(path: string): boolean;
declare function __ts2goHost_readFile(path: string): string;
declare function __ts2goHost_writeFile(path: string, content: string): void;
declare function __ts2goHost_appendFileSync(path: string, content: string): void;
declare function __ts2goHost_mkdirSync(path: string, opts: any): void;
declare function __ts2goHost_readdirSync(path: string, opts: any): any;
declare function __ts2goHost_rmSync(path: string, opts: any): void;
declare function __ts2goHost_rmdirSync(path: string, opts: any): void;
declare function __ts2goHost_unlinkSync(path: string): void;
declare function __ts2goHost_copyFileSync(src: string, dest: string): void;
declare function __ts2goHost_accessSync(path: string): void;
export function existsSync(path: string): boolean { return __ts2goHost_fileExists(path); }
export function readFileSync(path: string, encoding?: string): string { return __ts2goHost_readFile(path); }
export function writeFileSync(path: string, content: string, options?: any): void { __ts2goHost_writeFile(path, content); }
export function appendFileSync(path: string, content: string, options?: any): void { __ts2goHost_appendFileSync(path, content); }
export function mkdirSync(path: string, opts?: any): void { __ts2goHost_mkdirSync(path, opts); }
export function readdirSync(path: string, opts?: any): any { return __ts2goHost_readdirSync(path, opts); }
export function rmSync(path: string, opts?: any): void { __ts2goHost_rmSync(path, opts); }
export function rmdirSync(path: string, opts?: any): void { __ts2goHost_rmdirSync(path, opts); }
export function unlinkSync(path: string): void { __ts2goHost_unlinkSync(path); }
export function copyFileSync(src: string, dest: string): void { __ts2goHost_copyFileSync(src, dest); }
export function accessSync(path: string, mode?: any): void { __ts2goHost_accessSync(path); }
declare function __ts2goHost_realpathSync(path: string): string;
declare function __ts2goHost_chmodSync(path: string, mode: number): void;
declare function __ts2goHost_renameSync(oldPath: string, newPath: string): void;
declare function __ts2goHost_mkdtempSync(prefix: string): string;
export function realpathSync(path: string): string { return __ts2goHost_realpathSync(path); }
export function chmodSync(path: string, mode: number): void { __ts2goHost_chmodSync(path, mode); }
export function renameSync(oldPath: string, newPath: string): void { __ts2goHost_renameSync(oldPath, newPath); }
export function mkdtempSync(prefix: string): string { return __ts2goHost_mkdtempSync(prefix); }
declare function __ts2goHost_closeSync(fd: number): void;
export function closeSync(fd: number): void { __ts2goHost_closeSync(fd); }
declare function __ts2goHost_statSync(path: string): any;
class __pi_Stats {
  isFile(): boolean { return false; }
  isDirectory(): boolean { return false; }
  isBlockDevice(): boolean { return false; }
  isCharacterDevice(): boolean { return false; }
  isSymbolicLink(): boolean { return false; }
  isFIFO(): boolean { return false; }
  isSocket(): boolean { return false; }
}
export interface Dirent {
  name: string;
  isFile(): boolean;
  isDirectory(): boolean;
  isBlockDevice(): boolean;
  isCharacterDevice(): boolean;
  isSymbolicLink(): boolean;
  isFIFO(): boolean;
  isSocket(): boolean;
}
export function statSync(path: string): any { return __ts2goHost_statSync(path); }
`,
	"node:fs/promises": `declare function __ts2goHost_readFile(path: string): string;
declare function __ts2goHost_writeFile(path: string, content: string): void;
declare function __ts2goHost_readdirSync(path: string, opts: any): any;
declare function __ts2goHost_renameSync(oldPath: string, newPath: string): void;
declare function __ts2goHost_mkdirSync(path: string, opts: any): void;
declare function __ts2goHost_rmSync(path: string, opts: any): void;
declare function __ts2goHost_unlinkSync(path: string): void;
declare function __ts2goHost_chmodSync(path: string, mode: number): void;
declare function __ts2goHost_appendFileSync(path: string, content: string): void;
declare function __ts2goHost_mkdtempSync(prefix: string): string;
declare function __ts2goHost_stat(path: string): any;
declare function __ts2goHost_lstat(path: string): any;
export function readFile(path: string, encoding?: string): string { return __ts2goHost_readFile(path); }
export function writeFile(path: string, content: string, options?: any): void { __ts2goHost_writeFile(path, content); }
export function readdir(path: string): string[] { return JSON.parse(__ts2goHost_readdirSync(path, undefined)); }
export function rename(oldPath: string, newPath: string): void { __ts2goHost_renameSync(oldPath, newPath); }
export function mkdir(path: string, opts?: any): void { __ts2goHost_mkdirSync(path, opts); }
export function rm(path: string, opts?: any): void { __ts2goHost_rmSync(path, opts); }
export function unlink(path: string): void { __ts2goHost_unlinkSync(path); }
export function chmod(path: string, mode: any): void { __ts2goHost_chmodSync(path, mode); }
export function appendFile(path: string, content: string): void { __ts2goHost_appendFileSync(path, content); }
export function mkdtemp(prefix: string): string { return __ts2goHost_mkdtempSync(prefix); }
export function stat(path: string): any { return __ts2goHost_stat(path); }
export function lstat(path: string): any { return __ts2goHost_lstat(path); }
`,
	"node:os": `declare function __ts2goHost_homedir(): string;
declare function __ts2goHost_osHostname(): string;
declare function __ts2goHost_osTmpdir(): string;
declare function __ts2goHost_osPlatform(): string;
declare function __ts2goHost_osArch(): string;
declare function __ts2goHost_osRelease(): string;
declare function __ts2goHost_osType(): string;
declare function __ts2goHost_osUptime(): number;
declare function __ts2goHost_osLoadavg(): string;
declare function __ts2goHost_osTotalmem(): number;
declare function __ts2goHost_osFreemem(): number;
declare function __ts2goHost_osCpus(): string;
declare function __ts2goHost_osEol(): string;
declare function __ts2goHost_osEndianness(): string;
declare function __ts2goHost_osUserInfo(): string;
export function homedir(): string { return __ts2goHost_homedir(); }
export function hostname(): string { return __ts2goHost_osHostname(); }
export function tmpdir(): string { return __ts2goHost_osTmpdir(); }
export function platform(): string { return __ts2goHost_osPlatform(); }
export function arch(): string { return __ts2goHost_osArch(); }
export function release(): string { return __ts2goHost_osRelease(); }
export function type(): string { return __ts2goHost_osType(); }
export function uptime(): number { return __ts2goHost_osUptime(); }
export function loadavg(): number[] { return JSON.parse(__ts2goHost_osLoadavg()); }
export function totalmem(): number { return __ts2goHost_osTotalmem(); }
export function freemem(): number { return __ts2goHost_osFreemem(); }
export function cpus(): any[] { return JSON.parse(__ts2goHost_osCpus()); }
export function endianness(): string { return __ts2goHost_osEndianness(); }
export function userInfo(): any { return JSON.parse(__ts2goHost_osUserInfo()); }
export const EOL: string = __ts2goHost_osEol();
`,
	"node:path": `declare function __ts2goHost_basename(path: string): string;
declare function __ts2goHost_join(a: string, b: string): string;
declare function __ts2goHost_pathResolve(base: string, path: string): string;
declare function __ts2goHost_pathIsAbsolute(path: string): boolean;
declare function __ts2goHost_pathDirname(path: string): string;
declare function __ts2goHost_pathExtname(path: string): string;
declare function __ts2goHost_pathNormalize(path: string): string;
declare function __ts2goHost_pathRelative(base: string, path: string): string;
declare function __ts2goHost_pathSep(): string;
declare function __ts2goHost_pathDelimiter(): string;
declare function __ts2goHost_pathParse(path: string): any;
function joinAll(parts: string[]): string {
  let acc: string = "";
  for (let i = 0; i < parts.length; i++) {
    acc = i === 0 ? parts[i] : acc + "/" + parts[i];
  }
  return acc;
}
export function basename(path: string): string { return __ts2goHost_basename(path); }
export function join(...parts: string[]): string { return __ts2goHost_join(joinAll(parts), ""); }
export function resolve(...parts: string[]): string { return __ts2goHost_pathResolve(joinAll(parts), ""); }
export function isAbsolute(path: string): boolean { return __ts2goHost_pathIsAbsolute(path); }
export function dirname(path: string): string { return __ts2goHost_pathDirname(path); }
export function extname(path: string): string { return __ts2goHost_pathExtname(path); }
export function normalize(path: string): string { return __ts2goHost_pathNormalize(path); }
export function relative(base: string, path: string): string { return __ts2goHost_pathRelative(base, path); }
export const sep: string = __ts2goHost_pathSep();
export const delimiter: string = __ts2goHost_pathDelimiter();
export function parse(path: string): any { return __ts2goHost_pathParse(path); }
`,
	"node:url": `declare function __ts2goHost_urlFileURLToPath(url: string): string;
declare function __ts2goHost_urlPathToFileURL(path: string): string;
declare function __ts2goHost_urlParse(href: string, base: string): string;
export function fileURLToPath(url: string): string { return __ts2goHost_urlFileURLToPath(url); }
export function pathToFileURL(path: string): string { return __ts2goHost_urlPathToFileURL(path); }
export class URL {
  href: string;
  origin: string;
  protocol: string;
  username: string;
  password: string;
  host: string;
  hostname: string;
  port: string;
  pathname: string;
  search: string;
  hash: string;
  searchParams: any;
  constructor(input: string, base?: string) {
    const parsed = JSON.parse(__ts2goHost_urlParse(input, base === undefined ? "" : base));
    this.href = parsed.href;
    this.origin = parsed.origin;
    this.protocol = parsed.protocol;
    this.username = parsed.username;
    this.password = parsed.password;
    this.host = parsed.host;
    this.hostname = parsed.hostname;
    this.port = parsed.port;
    this.pathname = parsed.pathname;
    this.search = parsed.search;
    this.hash = parsed.hash;
    this.searchParams = parsed.searchParams;
  }
  toString(): string { return this.href; }
  toJSON(): any { return this.href; }
}
`,
	"node:util": `declare function __ts2goHost_utilInspect(value: any): string;
declare function __ts2goHost_utilFormat(format: string, args: any): string;
declare function __ts2goHost_utilIsDeepStrictEqual(a: any, b: any): boolean;
declare function __ts2goHost_utilStripVTControlCharacters(str: string): string;
export function inspect(value: any, options?: any): string { return __ts2goHost_utilInspect(value); }
export function format(fmt: string, ...args: any[]): string { return __ts2goHost_utilFormat(fmt, args); }
export function isDeepStrictEqual(a: any, b: any): boolean { return __ts2goHost_utilIsDeepStrictEqual(a, b); }
export function stripVTControlCharacters(str: string): string { return __ts2goHost_utilStripVTControlCharacters(str); }
`,
	"node:events": `declare function __ts2goHost_eventsEmitterCreate(self: any): number;
declare function __ts2goHost_eventsOn(handle: number, name: string, handler: any): void;
declare function __ts2goHost_eventsOnce(handle: number, name: string, handler: any): void;
declare function __ts2goHost_eventsOff(handle: number, name: string, handler: any): void;
declare function __ts2goHost_eventsRemoveAll(handle: number, name: string): void;
declare function __ts2goHost_eventsEmit(handle: number, name: string, args: any): boolean;
declare function __ts2goHost_eventsListenerCount(handle: number, name: string): number;
declare function __ts2goHost_eventsEventNames(handle: number): string;
export class EventEmitter {
  __handle: number;
  constructor() { this.__handle = __ts2goHost_eventsEmitterCreate(this); }
  on(name: string, handler: any): any { __ts2goHost_eventsOn(this.__handle, name, handler); return this; }
  addListener(name: string, handler: any): any { return this.on(name, handler); }
  once(name: string, handler: any): any { __ts2goHost_eventsOnce(this.__handle, name, handler); return this; }
  off(name: string, handler: any): any { __ts2goHost_eventsOff(this.__handle, name, handler); return this; }
  removeListener(name: string, handler: any): any { return this.off(name, handler); }
  removeAllListeners(name?: string): any { __ts2goHost_eventsRemoveAll(this.__handle, name === undefined ? "" : name); return this; }
  emit(name: string, ...args: any[]): boolean { return __ts2goHost_eventsEmit(this.__handle, name, args); }
  listenerCount(name: string): number { return __ts2goHost_eventsListenerCount(this.__handle, name); }
  eventNames(): string[] { return JSON.parse(__ts2goHost_eventsEventNames(this.__handle)); }
}
`,
	"node:process": `declare function __ts2goHost_processArgv(): string;
declare function __ts2goHost_processPid(): number;
declare function __ts2goHost_processExit(code: number): void;
declare function __ts2goHost_processHrtime(): string;
declare function __ts2goHost_processNextTick(handler: any): void;
declare function __ts2goHost_processVersion(): string;
declare function __ts2goHost_processEnv(): string;
declare function __ts2goHost_osPlatform(): string;
declare function __ts2goHost_cwd(): string;
export const argv: string[] = JSON.parse(__ts2goHost_processArgv());
export const pid: number = __ts2goHost_processPid();
export const platform: string = __ts2goHost_osPlatform();
export const version: string = __ts2goHost_processVersion();
export const env: any = JSON.parse(__ts2goHost_processEnv());
export function exit(code?: number): void { __ts2goHost_processExit(code === undefined ? 0 : code); }
export function cwd(): string { return __ts2goHost_cwd(); }
export function hrtime(prev?: any): any {
  const now = JSON.parse(__ts2goHost_processHrtime());
  if (prev === undefined) { return now; }
  let sec = now[0] - prev[0];
  let nsec = now[1] - prev[1];
  if (nsec < 0) { sec = sec - 1; nsec = nsec + 1000000000; }
  return [sec, nsec];
}
export function nextTick(handler: any): void { __ts2goHost_processNextTick(handler); }
`,
	"node:buffer": `export function toBase64(text: string): string {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
  let out = "";
  let i = 0;
  while (i < text.length) {
    const a = text.charCodeAt(i);
    const b = i + 1 < text.length ? text.charCodeAt(i + 1) : 0;
    const c = i + 2 < text.length ? text.charCodeAt(i + 2) : 0;
    out = out + alphabet.charAt(a >> 2);
    out = out + alphabet.charAt(((a & 3) << 4) | (b >> 4));
    out = out + (i + 1 < text.length ? alphabet.charAt(((b & 15) << 2) | (c >> 6)) : "=");
    out = out + (i + 2 < text.length ? alphabet.charAt(c & 63) : "=");
    i = i + 3;
  }
  return out;
}
export class Buffer {
  static from(text: string, encoding?: string): string { return text; }
}
`,
}
