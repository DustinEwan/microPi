// Node builtin shim: node:os.
// Scaffold (T12): static module injected via ts2go moduleAliases.

declare function __ts2goHost_homedir(): string;

export function homedir(): string { return __ts2goHost_homedir(); }