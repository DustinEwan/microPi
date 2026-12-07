// pi SDK shim: @earendil-works/pi-coding-agent.
// Scaffold (T12): static module injected via ts2go moduleAliases, replacing
// the regex-synthesized stub. Host interactions go through the __ts2goHost_*
// ABI implemented by lib/ts2goext. The full surface lands with T13, driven by
// test/parity/sdk-exports.toml; see docs/ts2go-pisdk-shim.md.

declare function __ts2goHost_registerCommand(name: string, description: string): void;
declare function __ts2goHost_registerCommandHandler(name: string, handler: () => void): void;
declare function __ts2goHost_registerToolJSON(name: string, description: string, schema: string): void;
declare function __ts2goHost_registerToolHandler(name: string, handler: () => void): void;
declare function __ts2goHost_toolArgs(): string;
declare function __ts2goHost_setToolResult(result: string): void;
declare function __ts2goHost_onEvent(name: string): void;
declare function __ts2goHost_registerEventHandler(name: string, handler: () => void): void;
declare function __ts2goHost_notify(message: string, kind: string): void;
declare function __ts2goHost_commandArgs(): string;
declare function __ts2goHost_confirm(title: string, message: string): boolean;
declare function __ts2goHost_customTui(): number;
declare function __ts2goHost_hasUI(): boolean;
declare function __ts2goHost_cwd(): string;
declare function __ts2goHost_sessionDir(): string;
declare function __ts2goHost_sessionEntries(): string;
declare function __ts2goHost_homedir(): string;
declare function __ts2goHost_fetchText(url: string): string;
declare function __ts2goHost_readFile(path: string): string;

// Type surface. The real declarations land with T13 from the published Pi
// packages; until then extensions type-check against these aliases.
export type ExtensionAPI = any;
export type ExtensionContext = any;
export type ExtensionCommandContext = any;
export type SlashCommandInfo = any;
export type ToolInfo = any;
export type Model = any;
export type Theme = any;
export type Component = any;
export type ToolDefinition<T = any, R = any, S = any> = any;
export type AgentTool<T = any, R = any, S = any> = any;
export type ExtensionToolDefinition<T = any, R = any, S = any> = any;
export type ToolDef<T = any, R = any, S = any> = any;
export type RegisteredTool<T = any, R = any, S = any> = any;

// CommandOptions matches the published shape closely enough for the bridge:
// description, optional argument completions, and the handler.
export type CommandOptions = {
  description: string;
  getArgumentCompletions?: (prefix: string) => any;
  handler: (args: string, ctx: ExtensionCommandContext) => void;
};

class SessionManager {
  getCwd(): string { return __ts2goHost_cwd(); }
  getSessionDir(): string { return __ts2goHost_sessionDir(); }
  getEntries(): any[] { return JSON.parse(__ts2goHost_sessionEntries()); }
  getLabel(id: string): string { return ""; }
}

class UI {
  notify(message: string, kind: string): void { __ts2goHost_notify(message, kind); }
  hasUI(): boolean { return __ts2goHost_hasUI(); }
  confirm(title: string, message: string): boolean { return __ts2goHost_confirm(title, message); }
  custom(factory: (...args: any[]) => any, opts?: any): any { return __ts2goHost_customTui(); }
}

class Context {
  ui: UI;
  sessionManager: SessionManager;
  constructor() { this.ui = new UI(); this.sessionManager = new SessionManager(); }
  hasUI(): boolean { return __ts2goHost_hasUI(); }
  cwd(): string { return __ts2goHost_cwd(); }
}

// Pi is the ExtensionAPI surface an extension's default export receives.
class Pi {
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
    __ts2goHost_registerToolHandler(name, () => {
      __ts2goHost_setToolResult(JSON.stringify(execute("", JSON.parse(__ts2goHost_toolArgs()), null, null, new Context())));
    });
  }
  on(event: string, handler: (event: any, ctx: Context) => void): void {
    __ts2goHost_onEvent(event);
    const h = handler;
    __ts2goHost_registerEventHandler(event, () => { h(event, new Context()); });
  }
}

// register is the entry the generated Register export invokes with the
// extension's default-exported factory.
export function register(extension: (pi: Pi) => void): void { extension(new Pi()); }

export function getAgentDir(): string { return __ts2goHost_homedir(); }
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