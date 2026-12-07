// Node builtin shim: node:os.
// Scaffold (T12): static module injected via ts2go moduleAliases.
// T14 batch 1 extends the surface beyond homedir: hostname, tmpdir,
// platform, arch, release, type, uptime, loadavg, totalmem, freemem, cpus,
// endianness, userInfo and the EOL constant.

declare function __ts2goHost_homedir(): string;
declare function __ts2goHost_osHostname(): string;
declare function __ts2goHost_osTmpdir(): string;
declare function __ts2goHost_osPlatform(): string;
declare function __ts2goHost_osArch(): string;
declare function __ts2goHost_osRelease(): string;
declare function __ts2goHost_osType(): string;
declare function __ts2goHost_osUptime(): number;
declare function __ts2goHost_osLoadavg(): string;
declare function __ts2goHost_osTotalmem(): number;
declare function __ts2goHost_osFreemem(): number;
declare function __ts2goHost_osCpus(): string;
declare function __ts2goHost_osEol(): string;
declare function __ts2goHost_osEndianness(): string;
declare function __ts2goHost_osUserInfo(): string;

export function homedir(): string { return __ts2goHost_homedir(); }
export function hostname(): string { return __ts2goHost_osHostname(); }
export function tmpdir(): string { return __ts2goHost_osTmpdir(); }
export function platform(): string { return __ts2goHost_osPlatform(); }
export function arch(): string { return __ts2goHost_osArch(); }
export function release(): string { return __ts2goHost_osRelease(); }
export function type(): string { return __ts2goHost_osType(); }
export function uptime(): number { return __ts2goHost_osUptime(); }
export function loadavg(): number[] { return JSON.parse(__ts2goHost_osLoadavg()); }
export function totalmem(): number { return __ts2goHost_osTotalmem(); }
export function freemem(): number { return __ts2goHost_osFreemem(); }
export function cpus(): any[] { return JSON.parse(__ts2goHost_osCpus()); }
export function endianness(): string { return __ts2goHost_osEndianness(); }
export function userInfo(): any { return JSON.parse(__ts2goHost_osUserInfo()); }
export const EOL: string = __ts2goHost_osEol();