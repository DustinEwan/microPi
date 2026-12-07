// Node builtin shim: node:path.
// Scaffold (T12): static module injected via ts2go moduleAliases.
// T14 batch 1 extends the surface: dirname, extname, normalize, relative,
// sep and delimiter join the pre-existing basename/join/resolve/isAbsolute.

declare function __ts2goHost_basename(path: string): string;
declare function __ts2goHost_join(a: string, b: string): string;
declare function __ts2goHost_pathResolve(base: string, path: string): string;
declare function __ts2goHost_pathIsAbsolute(path: string): boolean;
declare function __ts2goHost_pathDirname(path: string): string;
declare function __ts2goHost_pathExtname(path: string): string;
declare function __ts2goHost_pathNormalize(path: string): string;
declare function __ts2goHost_pathRelative(base: string, path: string): string;
declare function __ts2goHost_pathSep(): string;
declare function __ts2goHost_pathDelimiter(): string;

export function basename(path: string): string { return __ts2goHost_basename(path); }
export function join(a: string, b: string): string { return __ts2goHost_join(a, b); }
export function resolve(base: string, path: string): string { return __ts2goHost_pathResolve(base, path); }
export function isAbsolute(path: string): boolean { return __ts2goHost_pathIsAbsolute(path); }
export function dirname(path: string): string { return __ts2goHost_pathDirname(path); }
export function extname(path: string): string { return __ts2goHost_pathExtname(path); }
export function normalize(path: string): string { return __ts2goHost_pathNormalize(path); }
export function relative(base: string, path: string): string { return __ts2goHost_pathRelative(base, path); }
export const sep: string = __ts2goHost_pathSep();
export const delimiter: string = __ts2goHost_pathDelimiter();