// pi SDK shim: @earendil-works/pi-ai.
// Model streaming and provider helpers cross the ABI as JSON. The TypeBox
// schema surface is shared with the "typebox" specifier through ./typebox.ts;
// the full provider surface lands with T13 per sdk-exports.toml.

declare function __ts2goHost_modelFind(provider: string, id: string): string;
declare function __ts2goHost_modelStream(model: string, request: string, options: string): string;
declare function __ts2goHost_getenv(name: string): string;
declare function __ts2goHost_randomUUID(seed: string): string;

// Type (value + type alias) is re-exported from the shared typebox module so
// both specifiers hand extensions the same schema constructor.
export { Type } from "./typebox.ts";

export type Api = any;
export type Model<T = any> = any;
export type Message = any;
export type AssistantMessage = any;
export type UserMessage = any;
export type ToolResultMessage = any;
export type TextContent = any;
export type ImageContent = any;
export type ThinkingContent = any;
export type Tool = any;
export type StopReason = any;
export type OAuthCredentials = any;
export type OAuthLoginCallbacks = any;
export type SimpleStreamOptions = any;
export type StreamSimpleOptions = any;
export type AssistantMessageEventStream = any;
export type ToolCallArgumentsStream = any;
export type TranscriptContext = any;
export type ThinkingLevelMap = any;
export type Context = any;

class ModelRegistry {
  find(provider: string, id: string): any {
    const raw = __ts2goHost_modelFind(provider, id);
    return raw === "" ? undefined : JSON.parse(raw);
  }
}
export function getModelRegistry(): any { return new ModelRegistry(); }

function __pi_streamResult(model: any, request: any, options: any, complete: boolean): any {
  // Mirrors the regex pipeline's piCompleteShim: env-scoped API key resolution
  // and the federation bypass stay identical so both paths behave the same.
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
  const raw = __ts2goHost_modelStream(JSON.stringify(model), JSON.stringify(request), JSON.stringify(options || {}));
  return raw === "" ? undefined : JSON.parse(raw);
}

export function streamSimple(model: any, request: any, options?: any): any {
  return __pi_streamResult(model, request, options, false);
}
export function completeSimple(model: any, request: any, options?: any): any {
  return __pi_streamResult(model, request, options, true);
}
export function complete(model: any, request: any, options?: any): any {
  return __pi_streamResult(model, request, options, true);
}

export function StringEnum(values: any, options?: any): any {
  return values;
}

export function createAssistantMessageEventStream(...args: any[]): any { return {}; }

export function uuidv7(): string { return __ts2goHost_randomUUID("uuidv7"); }

// The pi-ai package also serves the TUI value helpers extensions import
// through it (fg/Text/Container/DynamicBorder); class forms so unrewritten
// `new` call sites work.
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

// Remaining published values without a host ABI yet: declared without a
// runtime body, mirroring the regex pipeline's `declare const` fallback.
export declare const calculateCost: any;
export declare const collapseSystemMessages: any;
export declare const getCurrentSystemPrompt: any;
export declare const getCurrentTools: any;