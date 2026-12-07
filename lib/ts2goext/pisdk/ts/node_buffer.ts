// Node builtin shim: node:buffer.
// Scaffold (T12): static module injected via ts2go moduleAliases. The base64
// encoder is pure TS because the host ABI has no buffer call yet; T13 may
// move it behind __ts2goHost_* if the surface grows.

export function toBase64(text: string): string {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
  let out = "";
  let i = 0;
  while (i < text.length) {
    const a = text.charCodeAt(i);
    const b = i + 1 < text.length ? text.charCodeAt(i + 1) : 0;
    const c = i + 2 < text.length ? text.charCodeAt(i + 2) : 0;
    out = out + alphabet.charAt(a >> 2);
    out = out + alphabet.charAt(((a & 3) << 4) | (b >> 4));
    out = out + (i + 1 < text.length ? alphabet.charAt(((b & 15) << 2) | (c >> 6)) : "=");
    out = out + (i + 2 < text.length ? alphabet.charAt(c & 63) : "=");
    i = i + 3;
  }
  return out;
}

export class Buffer {
  static from(text: string, encoding?: string): string { return text; }
}