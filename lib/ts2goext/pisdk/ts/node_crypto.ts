// node:crypto shim: host-backed hashing, HMAC, and randomness. Ported from
// the regex pipeline's piNodeStubs["node:crypto"] so both paths drive the
// identical __ts2goHost_* ABI.

declare function __ts2goHost_hash(algo: string, data: string, encoding: string): string;
declare function __ts2goHost_hmac(algo: string, key: string, data: string, encoding: string): string;
declare function __ts2goHost_randomBytesHex(n: number): string;
declare function __ts2goHost_randomBytesEncode(hexstr: string, encoding: string): string;
declare function __ts2goHost_randomUUID(seed: string): string;
declare function __ts2goHost_randomInt(lo: number, hi: number): number;
declare function __ts2goHost_timingSafeEqual(a: string, b: string): boolean;

class Hash {
  algo: string;
  buf: string;
  constructor(algo: string) { this.algo = algo; this.buf = ""; }
  update(data: string): Hash { this.buf = this.buf + data; return this; }
  digest(encoding?: string): string { return __ts2goHost_hash(this.algo, this.buf, encoding || "hex"); }
}

class Hmac {
  algo: string;
  key: string;
  buf: string;
  constructor(algo: string, key: string) { this.algo = algo; this.key = key; this.buf = ""; }
  update(data: string): Hmac { this.buf = this.buf + data; return this; }
  digest(encoding?: string): string { return __ts2goHost_hmac(this.algo, this.key, this.buf, encoding || "hex"); }
}

class RandomBytes {
  hex: string;
  constructor(hex: string) { this.hex = hex; }
  toString(encoding?: string): string {
    if (!encoding || encoding === "hex") { return this.hex; }
    return __ts2goHost_randomBytesEncode(this.hex, encoding);
  }
}

export function createHash(algo: string): Hash { return new Hash(algo); }
export function createHmac(algo: string, key: string): Hmac { return new Hmac(algo, key); }
export function randomUUID(): string { return __ts2goHost_randomUUID(""); }
export function randomBytes(n: number): RandomBytes { return new RandomBytes(__ts2goHost_randomBytesHex(n)); }
export function randomInt(min: number, max?: number): number { return __ts2goHost_randomInt(max === undefined ? 0 : min, max === undefined ? min : max); }
export function timingSafeEqual(a: string, b: string): boolean { return __ts2goHost_timingSafeEqual(a, b); }
