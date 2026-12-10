// Node builtin shim: node:fs/promises.
// Ported from the regex pipeline's piNodeStubs["node:fs/promises"] so both
// paths drive the identical __ts2goHost_* ABI.

declare function __ts2goHost_readFile(path: string): string;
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