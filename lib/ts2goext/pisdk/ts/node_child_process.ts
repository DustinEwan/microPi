// node:child_process shim: host-backed synchronous and asynchronous process
// execution. Ported from the regex pipeline's piNodeStubs["node:child_process"]
// so both paths drive the identical __ts2goHost_* ABI.

declare function __ts2goHost_execSync(command: string, opts: any): string;
declare function __ts2goHost_execFileSync(file: string, args: string, opts: any): string;
declare function __ts2goHost_spawnSync(file: string, args: string, opts: any): any;
declare function __ts2goHost_spawn(command: string, args: string, opts: any): any;

export interface ExecFileOptions {
  cwd?: string;
  env?: Record<string, string> | undefined;
  encoding?: string | null;
  timeout?: number;
  maxBuffer?: number;
  killSignal?: string | number;
  uid?: number;
  gid?: number;
  shell?: boolean | string;
}

export interface SpawnOptions {
  cwd?: string;
  env?: Record<string, string> | undefined;
  encoding?: string | null;
  timeout?: number;
  stdio?: any;
  shell?: boolean | string;
  uid?: number;
  gid?: number;
}

export type ChildProcess = any;
export type ChildProcessWithoutNullStreams = any;

export function execSync(command: string, opts?: any): string { return __ts2goHost_execSync(command, opts); }
export function execFileSync(file: string, args?: string[], opts?: any): string { return __ts2goHost_execFileSync(file, JSON.stringify(args || []), opts); }
export function spawnSync(file: string, args?: string[], opts?: any): any { return __ts2goHost_spawnSync(file, JSON.stringify(args || []), opts); }
export function spawn(command: string, args?: string[], opts?: SpawnOptions): any { return __ts2goHost_spawn(command, JSON.stringify(args || []), opts); }