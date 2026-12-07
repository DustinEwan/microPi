// Node builtin shim: node:process (T14 batch 1).
//
// cwd reuses __ts2goHost_cwd and platform reuses __ts2goHost_osPlatform
// (Node's win32 mapping). Divergences (documented): version is "" (no Node
// version on the host), argv mirrors the extension binary's os.Args, env is
// a module-init snapshot, and stdout/stderr/memoryUsage are deferred.

declare function __ts2goHost_processArgv(): string;
declare function __ts2goHost_processPid(): number;
declare function __ts2goHost_processExit(code: number): void;
declare function __ts2goHost_processHrtime(): string;
declare function __ts2goHost_processNextTick(handler: any): void;
declare function __ts2goHost_processVersion(): string;
declare function __ts2goHost_processEnv(): string;
declare function __ts2goHost_osPlatform(): string;
declare function __ts2goHost_cwd(): string;

export const argv: string[] = JSON.parse(__ts2goHost_processArgv());
export const pid: number = __ts2goHost_processPid();
export const platform: string = __ts2goHost_osPlatform();
export const version: string = __ts2goHost_processVersion();
export const env: any = JSON.parse(__ts2goHost_processEnv());

export function exit(code?: number): void { __ts2goHost_processExit(code === undefined ? 0 : code); }
export function cwd(): string { return __ts2goHost_cwd(); }
export function hrtime(prev?: any): any {
  const now = JSON.parse(__ts2goHost_processHrtime());
  if (prev === undefined) { return now; }
  let sec = now[0] - prev[0];
  let nsec = now[1] - prev[1];
  if (nsec < 0) { sec = sec - 1; nsec = nsec + 1000000000; }
  return [sec, nsec];
}
export function nextTick(handler: any): void { __ts2goHost_processNextTick(handler); }