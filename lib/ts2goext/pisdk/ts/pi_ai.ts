// pi SDK shim: @earendil-works/pi-ai.
// Scaffold (T12): static module injected via ts2go moduleAliases. Model
// streaming crosses the ABI as JSON; the full provider surface lands with
// T13 per sdk-exports.toml.

declare function __ts2goHost_modelFind(provider: string, id: string): string;
declare function __ts2goHost_modelStream(model: string, request: string, options: string): string;
declare function __ts2goHost_getenv(name: string): string;

export type Model = any;
export type Type<T = any> = any;

class SchemaImpl {
  Object(x: any): any { return x; }
  String(x?: any): any { return { type: "string", description: x && x.description ? x.description : "" }; }
}
export const Type = new SchemaImpl();

class ModelRegistry {
  find(provider: string, id: string): any {
    const raw = __ts2goHost_modelFind(provider, id);
    return raw === "" ? undefined : JSON.parse(raw);
  }
}
export function getModelRegistry(): any { return new ModelRegistry(); }

export function streamSimple(model: any, request: any, options?: any): any {
  return JSON.parse(__ts2goHost_modelStream(JSON.stringify(model), JSON.stringify(request), JSON.stringify(options || {})));
}
export function completeSimple(model: any, request: any, options?: any): any {
  return JSON.parse(__ts2goHost_modelStream(JSON.stringify(model), JSON.stringify(request), JSON.stringify(options || {})));
}