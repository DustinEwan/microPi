// Node builtin shim: node:url (T14 batch 1).
//
// fileURLToPath / pathToFileURL delegate to the host; URL is a locally
// declared class snapshotting the host-parsed components at construction.
// Divergence (documented): mutating search/hash after construction does not
// re-serialize href, and searchParams is a plain object, not a
// URLSearchParams instance.

declare function __ts2goHost_urlFileURLToPath(url: string): string;
declare function __ts2goHost_urlPathToFileURL(path: string): string;
declare function __ts2goHost_urlParse(href: string, base: string): string;

export function fileURLToPath(url: string): string { return __ts2goHost_urlFileURLToPath(url); }
export function pathToFileURL(path: string): string { return __ts2goHost_urlPathToFileURL(path); }

export class URL {
  href: string;
  origin: string;
  protocol: string;
  username: string;
  password: string;
  host: string;
  hostname: string;
  port: string;
  pathname: string;
  search: string;
  hash: string;
  searchParams: any;

  constructor(input: string, base?: string) {
    const parsed = JSON.parse(__ts2goHost_urlParse(input, base === undefined ? "" : base));
    this.href = parsed.href;
    this.origin = parsed.origin;
    this.protocol = parsed.protocol;
    this.username = parsed.username;
    this.password = parsed.password;
    this.host = parsed.host;
    this.hostname = parsed.hostname;
    this.port = parsed.port;
    this.pathname = parsed.pathname;
    this.search = parsed.search;
    this.hash = parsed.hash;
    this.searchParams = parsed.searchParams;
  }

  toString(): string { return this.href; }
  toJSON(): any { return this.href; }
}