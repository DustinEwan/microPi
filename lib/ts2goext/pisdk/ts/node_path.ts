// Node builtin shim: node:path.
// Scaffold (T12): static module injected via ts2go moduleAliases.

declare function __ts2goHost_basename(path: string): string;
declare function __ts2goHost_join(a: string, b: string): string;
declare function __ts2goHost_pathResolve(base: string, path: string): string;
declare function __ts2goHost_pathIsAbsolute(path: string): boolean;

export function basename(path: string): string { return __ts2goHost_basename(path); }
export function join(a: string, b: string): string { return __ts2goHost_join(a, b); }
export function resolve(base: string, path: string): string { return __ts2goHost_pathResolve(base, path); }
export function isAbsolute(path: string): boolean { return __ts2goHost_pathIsAbsolute(path); }