// Node builtin shim: node:fs.
// Scaffold (T12): static module injected via ts2go moduleAliases. Only the
// members the host ABI implements are exported; anything else stays
// unresolved so ts2go reports it.

declare function __ts2goHost_fileExists(path: string): boolean;
declare function __ts2goHost_readFile(path: string): string;
declare function __ts2goHost_writeFile(path: string, content: string): void;

export function existsSync(path: string): boolean { return __ts2goHost_fileExists(path); }
export function readFileSync(path: string, encoding?: string): string { return __ts2goHost_readFile(path); }
export function writeFileSync(path: string, content: string): void { __ts2goHost_writeFile(path, content); }