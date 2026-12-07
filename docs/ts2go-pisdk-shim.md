# pi SDK shim module design (T12 scaffold)

Status: scaffold only. Nothing imports `lib/ts2goext/pisdk` yet; wiring lands
with the full T12 after T5/T15. This document is the contract the full T12,
T13, and T15 implement against.

## Problem

Today `upi install` compiles a TypeScript Pi extension through
`synthesizePiAPIBridge`
(`coding/extension/host/subprocess/builder_ts2go_pi.go`), which rewrites the
staged sources with a pipeline of regex passes:

- `rewritePiNodeImports` / `rewritePiImports` rewrite every
  `@mariozechner/pi-*` and `node:*` import to a synthesized
  `@earendil-works/pi-*` stub module, one file per import, with the imported
  names collected from the extension's import statements.
- `splitPiInlineTypeImports`, `rewritePiNamespaceBindings`,
  `rewritePiSDKSubclasses`, `rewritePiTUIConstruction`,
  `rewritePiSetConstruction`, `piRewriteThemeCalls`,
  `piFixStubSpecifiers` patch the rewritten sources for ts2go language gaps
  (ambient namespace names, imported-class construction, subclassing).
- `writePiAmbientModules` / `writePiNodeModules` materialize the stubs and
  the `__pi_*.ts` shims into the staged work dir.

This is fragile: the stub shape depends on what the regex saw in the
extension's import lines, every new SDK surface needs a new regex, and the
host ABI contract (`hostDeclarations`) is extracted by scanning the
synthesized text.

## Goal

A static pi SDK shim module: a fixed set of TypeScript modules, embedded in
Go, injected through ts2go's `moduleAliases` config. The extension's import
lines stay untouched; ts2go resolves every SDK specifier through the alias
map to the shim module, which talks to the host exclusively through the
`__ts2goHost_*` ABI implemented by `lib/ts2goext`.

## Scaffold layout

```
lib/ts2goext/pisdk/
  doc.go            package documentation
  shim.go           module tables, ModuleAliases(), Sources(),
                    HostDeclarations(), ConfigFragment()
  shim_test.go      smoke tests (alias coverage, embedded sources,
                    host-declaration extraction, config fragment shape)
  ts/
    pi_coding_agent.ts   shim for @earendil-works/pi-coding-agent
    pi_tui.ts            shim for @earendil-works/pi-tui
    pi_ai.ts             shim for @earendil-works/pi-ai
    pi_ai_compat.ts      shim for @earendil-works/pi-ai/compat
    node_fs.ts           shim for node:fs
    node_fs_promises.ts  shim for node:fs/promises
    node_os.ts           shim for node:os
    node_path.ts         shim for node:path
    node_buffer.ts       shim for node:buffer
```

`pisdk` is a package of the root module (`github.com/MichaelKinsy/PiG`),
sibling of `lib/ts2goext` (the host ABI implementation). It imports nothing
from the builder packages, so it can be wired in without a dependency
cycle.

Go surface (all scaffold, verified by `shim_test.go`):

- `PiModules`, `LegacyScopes`, `NodeModules` — specifier tables.
- `ModuleAliases()` — the full `moduleAliases` fragment for ts2go.json:
  canonical specifiers, legacy `@mariozechner` scopes, and Node builtins,
  each mapped to a shim file.
- `Sources()` — embedded shim sources keyed by file name.
- `HostDeclarations()` — the `__ts2goHost_*` declarations extracted from the
  embedded sources into the ts2go.json `hostDeclarations` contract, with
  `callbackOwner: "caller"` for declarations that take a callback. The shim
  sources are the single source of the ABI contract; the builder no longer
  scans synthesized text.
- `ConfigFragment()` — the ts2go.json fragment a builder merges once T15
  deletes the regex synthesis.

## Surface mapping: pi SDK onto the `__ts2goHost_*` ABI

Every host interaction in a shim module is a `declare function
__ts2goHost_*` line; `HostDeclarations()` turns those lines into the
contract. The scaffold covers the skeleton of each surface; the full set
lands with T13.

| pi SDK surface | Shim module | ABI calls (scaffold) |
| --- | --- | --- |
| ExtensionAPI (`register`, commands, tools, events) | `pi_coding_agent.ts` | `registerCommand`, `registerCommandHandler`, `registerToolJSON`, `registerToolHandler`, `toolArgs`, `setToolResult`, `onEvent`, `registerEventHandler` |
| ExtensionContext (ui, session, cwd, confirm) | `pi_coding_agent.ts` | `cwd`, `sessionDir`, `sessionEntries`, `homedir`, `confirm`, `hasUI`, `customTui`, `notify` |
| Networking / file helpers (`fetch`, `readFile`, `getAgentDir`) | `pi_coding_agent.ts` | `fetchText`, `readFile`, `homedir` |
| TUI components (`Text`, `Container`, `DynamicBorder`) | `pi_tui.ts` | none yet — factories return locally declared classes because ts2go cannot construct classes declared in an imported module; rendering crosses the ABI when T13 wires the kit cells |
| Model registry / streaming (`pi-ai`) | `pi_ai.ts` | `modelFind`, `modelStream`, `getenv` (new calls T13 must add to the host) |
| Compat layer (`completeSimple`/`streamSimple` with env-scoped API keys) | `pi_ai_compat.ts` | `getenv`, `modelStream` |
| Node builtins (`fs`, `os`, `path`, `buffer`) | `node_*.ts` | `fileExists`, `readFile`, `writeFile`, `homedir`, `basename`, `join`, `pathResolve`, `pathIsAbsolute`; base64 stays pure TS until T13 decides |

Type surface: the shims export `any`-typed aliases for the published types
(`ExtensionAPI`, `ToolDefinition`, `Theme`, ...). They exist so published
extensions type-check; the real declarations land with T13 from the pinned
Pi packages.

## Wiring: moduleAliases replaces the regex passes

ts2go resolves bare specifiers through the `moduleAliases` map in
ts2go.json. The builder's future config fragment is `pisdk.ConfigFragment()`:

```json
{
  "moduleAliases": { "@earendil-works/pi-coding-agent": "pi_coding_agent.ts", ... },
  "hostDeclarations": { "registerCommand": { "ts": "declare function ...", ... }, ... },
  "shimFiles": ["pi_ai.ts", "pi_ai_compat.ts", "pi_coding_agent.ts", ...]
}
```

The shim files are provided to ts2go from the embedded sources (the builder
may still materialize them into the staged work dir for ts2go's include
list; that is a packaging detail, not synthesis — the content is fixed and
reviewed, not generated from the extension's import lines).

Passes that die with the shim (T15):

- `rewritePiNodeImports`, `rewritePiImports` — specifiers resolve through
  `moduleAliases`; import lines stay untouched.
- `splitPiInlineTypeImports`, `rewritePiNamespaceBindings`,
  `rewritePiSDKSubclasses`, `rewritePiTUIConstruction`,
  `piFixStubSpecifiers` — the shim modules are authored to satisfy ts2go's
  constraints directly (factories instead of imported-class construction,
  no subclassing of imported classes), so no source patching is needed.
- `writePiAmbientModules`, `writePiNodeModules` — replaced by the embedded
  sources.
- `piHostDeclarationsFrom` — replaced by `pisdk.HostDeclarations()`.

Passes that stay (ts2go language gaps, not SDK-specific): `lowerPiToolMethods`,
`lowerPiDestructuringArrows`, `lowerPiPerformanceCalls`,
`lowerPiUiCustomGenerics`, `lowerPiErrors`, `lowerPiBuffer`,
`lowerPiSpread`, `lowerPiObjectMethods`, `rewritePiSetConstruction`. These
lower syntax the ts2go compiler cannot compile in extensions that use them;
they belong to the compiler backlog, not the SDK shim.

Known ts2go constraint to resolve in full T12: ts2go treats imported value
names that collide with ambient namespace names (`Type`) as namespaces and
rejects member calls on the original name — the current rewriter works
around it by renaming the value import to `__pi_schema`. The shim must
either export `Type` under a name ts2go accepts or the compiler must learn
the module export. Tracked as a full-T12 item.

## Migration plan

T12 (full, after T5/T15):

1. Wire `pisdk.ConfigFragment()` into the ts2go.json the builder produces;
   provide the embedded shim sources to ts2go.
2. Resolve the `Type`/ambient-namespace constraint above.
3. Land the real type declarations from the pinned Pi packages (with T13).
4. Conformance: compile the existing extension corpus through the shim and
   diff behavior against the regex pipeline.

T13 (extend the ABI surface per `test/parity/sdk-exports.toml`):

- The ledger (`docs/extension-sdk-exports.md`, generated from
  `test/parity/sdk-exports.toml`) classifies every export of the modules Pi
  serves to extensions per runtime; `host:` cells are the host-provided
  surface. For each `host:` cell the shim needs, add the `__ts2goHost_*`
  declaration to the shim module (which automatically extends
  `HostDeclarations()`) and the implementation to `lib/ts2goext`. The
  scaffold already introduces calls the host must implement: `modelFind`,
  `modelStream`, `getenv`.
- The gap lanes (SdkTuiHelpers, SdkPiAiHelpers, SdkSessionGraph,
  SdkExportsLedger) decide which members become host calls; the shim is the
  delivery vehicle for the host-call cells.
- `make sdk-surface-drift` stays the gate: every shim export must correspond
  to a ledger row.

T15 (delete the regex passes):

1. Land T12 wiring; the regex pipeline becomes dead code behind a flag or
   simply unused.
2. Delete the passes listed above from `builder_ts2go_pi.go` and their
   tests; keep the syntax-lowering passes until the compiler backlog closes
   them.
3. `piHostDeclarationsFrom` is replaced by `pisdk.HostDeclarations()`; the
   builder calls the pisdk package instead of scanning synthesized text.

## Risks

- The shim modules are static: an extension importing a member the shim does
  not export gets a ts2go resolution error instead of a synthesized stub.
  That is the intended failure mode (loud, not silent), but it makes T13's
  ledger coverage a release gate for `upi install`.
- ts2go `moduleAliases` semantics (bare-specifier resolution, alias
  precedence over node_modules) must be verified against the pinned ts2go
  (`github.com/DustinEwan/ts2go`, replaced to `lib/ts2go` in go.mod) before
  wiring.
- Extensions that import SDK members by side effect only (type imports) must
  keep resolving; the alias map covers specifiers, not member names, so this
  holds by construction.