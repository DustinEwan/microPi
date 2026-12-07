// pi SDK shim: @earendil-works/pi-ai/compat.
// Scaffold (T12): static module injected via ts2go moduleAliases. The compat
// layer keeps published extensions' completeSimple/streamSimple calls working
// over the host ABI, including the env-scoped API key resolution the current
// synthesized stub performs.

declare function __ts2goHost_getenv(name: string): string;
declare function __ts2goHost_modelStream(model: string, request: string, options: string): string;

function complete(model: any, request: any, options: any): any {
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

export function streamSimple(model: any, request: any, options: any): any {
  return complete(model, request, options);
}
export function completeSimple(model: any, request: any, options: any): any {
  return complete(model, request, options);
}