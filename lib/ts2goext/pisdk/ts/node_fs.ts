// Node builtin shim: node:fs.
// Ported from the regex pipeline's piNodeStubs["node:fs"] so both paths drive
// the identical __ts2goHost_* ABI. Only the members the host ABI implements
// are exported; anything else stays unresolved so ts2go reports it.

declare function __ts2goHost_fileExists(path: string): boolean;
declare function __ts2goHost_readFile(path: string): string;
declare function __ts2goHost_writeFile(path: string, content: string): void;
declare function __ts2goHost_appendFileSync(path: string, content: string): void;
declare function __ts2goHost_mkdirSync(path: string, opts: any): void;
declare function __ts2goHost_readdirSync(path: string, opts: any): any;
declare function __ts2goHost_rmSync(path: string, opts: any): void;
declare function __ts2goHost_rmdirSync(path: string, opts: any): void;
declare function __ts2goHost_unlinkSync(path: string): void;
declare function __ts2goHost_copyFileSync(src: string, dest: string): void;
declare function __ts2goHost_accessSync(path: string): void;
export function existsSync(path: string): boolean { return __ts2goHost_fileExists(path); }
export function readFileSync(path: string, encoding?: string): string { return __ts2goHost_readFile(path); }
export function writeFileSync(path: string, content: string, options?: any): void { __ts2goHost_writeFile(path, content); }
export function appendFileSync(path: string, content: string, options?: any): void { __ts2goHost_appendFileSync(path, content); }
export function mkdirSync(path: string, opts?: any): void { __ts2goHost_mkdirSync(path, opts); }
export function readdirSync(path: string, opts?: any): any { return __ts2goHost_readdirSync(path, opts); }
export function rmSync(path: string, opts?: any): void { __ts2goHost_rmSync(path, opts); }
export function rmdirSync(path: string, opts?: any): void { __ts2goHost_rmdirSync(path, opts); }
export function unlinkSync(path: string): void { __ts2goHost_unlinkSync(path); }
export function copyFileSync(src: string, dest: string): void { __ts2goHost_copyFileSync(src, dest); }
export function accessSync(path: string, mode?: any): void { __ts2goHost_accessSync(path); }
declare function __ts2goHost_realpathSync(path: string): string;
declare function __ts2goHost_chmodSync(path: string, mode: number): void;
declare function __ts2goHost_renameSync(oldPath: string, newPath: string): void;
declare function __ts2goHost_mkdtempSync(prefix: string): string;
export function realpathSync(path: string): string { return __ts2goHost_realpathSync(path); }
export function chmodSync(path: string, mode: number): void { __ts2goHost_chmodSync(path, mode); }
export function renameSync(oldPath: string, newPath: string): void { __ts2goHost_renameSync(oldPath, newPath); }
export function mkdtempSync(prefix: string): string { return __ts2goHost_mkdtempSync(prefix); }
declare function __ts2goHost_closeSync(fd: number): void;
export function closeSync(fd: number): void { __ts2goHost_closeSync(fd); }
declare function __ts2goHost_statSync(path: string): any;
class __pi_Stats {
  isFile(): boolean { return false; }
  isDirectory(): boolean { return false; }
  isBlockDevice(): boolean { return false; }
  isCharacterDevice(): boolean { return false; }
  isSymbolicLink(): boolean { return false; }
  isFIFO(): boolean { return false; }
  isSocket(): boolean { return false; }
}
export interface Dirent {
  name: string;
  isFile(): boolean;
  isDirectory(): boolean;
  isBlockDevice(): boolean;
  isSymbolicLink(): boolean;
  isFIFO(): boolean;
  isSocket(): boolean;
}
export function statSync(path: string): any { return __ts2goHost_statSync(path); }