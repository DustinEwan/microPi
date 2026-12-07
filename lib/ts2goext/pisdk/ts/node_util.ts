// Node builtin shim: node:util (T14 batch 1).
//
// inspect is a JSON approximation of Node's util.inspect; format implements
// the %s/%d/%i/%f/%j/%o/%O/%% grammar host-side. promisify, deprecate,
// inherits and util.types are deferred (T13+).

declare function __ts2goHost_utilInspect(value: any): string;
declare function __ts2goHost_utilFormat(format: string, args: any): string;

export function inspect(value: any, options?: any): string { return __ts2goHost_utilInspect(value); }
export function format(fmt: string, ...args: any[]): string { return __ts2goHost_utilFormat(fmt, args); }