// Node builtin shim: node:fs/promises.
// Scaffold (T12): static module injected via ts2go moduleAliases.

declare function __ts2goHost_readFile(path: string): string;
declare function __ts2goHost_writeFile(path: string, content: string): void;

export function readFile(path: string, encoding?: string): string { return __ts2goHost_readFile(path); }
export function writeFile(path: string, content: string): void { __ts2goHost_writeFile(path, content); }