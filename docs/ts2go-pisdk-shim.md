# pi SDK shim module design (T12)

Status: wired. The builder selects the shim path with `TS2GO_PI_SDK_SHIM`
(`coding/extension/host/subprocess/builder_ts2go_pisdk.go`); the regex pipeline
stays the default until T6 deletes it. This document is the contract the full
T12, T13, and T15 implement against.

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
    pi_agent_core.ts     shim for @earendil-works/pi-agent-core (type-only)
    typebox.ts           shim for the "typebox" specifier (Type re-export)
    node_fs.ts           shim for node:fs
    node_fs_promises.ts  shim for node:fs/promises
    node_os.ts           shim for node:os
    node_path.ts         shim for node:path
    node_buffer.ts       shim for node:buffer
    node_crypto.ts       shim for node:crypto
    node_child_process.ts shim for node:child_process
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

The shim path is `synthesizePiSDKBridge` in
`coding/extension/host/subprocess/builder_ts2go_pisdk.go`, selected by
`TS2GO_PI_SDK_SHIM`. It materializes the embedded shim sources into the staged
work dir under `_pisdk/` and publishes them through `moduleAliases` (targets
rewritten to the staged paths, since ts2go alias targets must resolve inside
the project root). `pisdk.ConfigFragment()` is the reference shape:

```json
{
  "moduleAliases": { "@earendil-works/pi-coding-agent": "pi_coding_agent.ts", ... },
  "hostDeclarations": { "registerCommand": { "ts": "declare function ...", ... }, ... },
  "shimFiles": ["pi_ai.ts", "pi_ai_compat.ts", "pi_coding_agent.ts", ...]
}
```

What the shim path keeps from the regex pipeline: `rewritePiDefaultExport`
(default-exported factory -> `__pi_extension`), `piLocalJSToTS` (local .js
specifiers resolve as .ts), `writePiTsConfig`, and a shim-specific wrapper
(`piSDKAPIWrapper`) whose Register/Command/Event trio imports `__pi_register`
and the dispatch entry points from the shim's `pi_coding_agent.ts` instead of
calling the host ABI directly. Node namespace imports (`import * as fs`) are
flattened by `rewritePiSDKNodeImports` because the compiler rejects them
outright (TSG1001); bare specifiers normalize to their `node:` form and the
named imports it emits target that resolved specifier, which `moduleAliases`
resolves to the shim module.

The cache key folds in the pipeline selection and a digest of the shim
sources + host declarations (`pisdkShimFingerprint` in
`ts2goShimFingerprint`) plus the ts2go module versions the generated go.mod
requires (`ts2goRequireVersions` behind `ts2goShimDigest` in
`hashWithTs2goShims`), so a shim change, a require-version bump, or a pipeline
switch invalidates cached extension binaries.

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

Passes the shim path applies today (the complete list, in order): the global
preamble (`piSDKGlobalPreamble`: `process`/`performance` declarations and the
`__PiError` class), `piLocalJSToTS` (local .js specifiers resolve as .ts),
`rewritePiSDKNodeImports` (Node namespace-import flattening, bare and
`node:` specifiers), `rewritePiErrors`, `rewritePiUICustomGenerics`, and
`rewritePiDefaultExport` on the entry, plus the shim-specific wrappers
(`piSDKAPIWrapper` and `writePiTsConfig`).

Passes NOT yet replicated in the shim: the regex path applies roughly ten
more passes that `synthesizePiSDKBridge` does not —
`rewritePiToolMethods`, `piRewriteDestructuredArrow`, `rewritePiPerformance`,
`rewritePiBufferCalls`, `rewritePiNamespaceBindings`,
`rewritePiTUIConstruction`, `rewritePiSDKSubclasses`,
`rewritePiSpreadProperties`, `piRewriteThemeCalls`, and
`rewritePiSetConstruction`/`rewritePiConstructors`/`rewritePiSuperCalls`.
An extension using any of those syntax shapes can compile through the regex
pipeline and fail through the shim path; the shim is not yet at parity.
Replicating (or retiring) them is tracked for the T5/T6 follow-up, not done
here. There is no `lowerPi*` pass family in the codebase; the lowering work
lives in the passes named above.

Known ts2go constraint, resolved in full T12: ts2go treats imported value
names that collide with ambient namespace names (`Type`) as namespaces and
rejects member calls on the original name. Two pieces resolve it without a
compiler change in microPi: the sibling ts2go repo landed the validator fix
(`f5a5d67` "validate: allow member calls on imported-module bindings", which
adds `Decl.Imported` and skips the TSG3002 gate for member calls on import
bindings), and the shim exports `Type` as a real value re-exported from
`typebox.ts`, so `Type.Object(...)` is a member call on an imported binding.
The microPi-side requirement is that the tagged ts2go module the repo requires
carries that validator fix; the corpus test `TestTs2goPiSDKShimCorpus` is the
regression gate. The vendored runtime mirror and the embedded modules
archive are gone: the generated extension module now requires the ts2go module
at a published tag like any other dependency.

The embedded toolchain still ships the ts2go COMPILER in the binary, so a
binary-only `upi` needs no source checkout to transpile. What it no longer
ships is the Go MODULES: they resolve from the module cache or proxy. The
trade-off is honest: extension builds are no longer offline-hermetic. A cold
`go mod tidy` in the generated module needs the root go.mod graph (~200 go.mod
fetches), which the old embedded archive plus local-path replaces avoided —
that archive's stated goal was that "a binary-only upi [is] able to build
extensions with no source checkout and no module proxy access". A warm module
cache and a reachable proxy are now part of the contract.

## The ts2go loop

A ts2go change is an ordinary tagged-module update, four steps:

1. Change ts2go in its own repo (github.com/DustinEwan/ts2go) and test there.
2. Tag and push the ts2go change.
3. Run `go get github.com/DustinEwan/ts2go@<tag>` here: that is the whole
   downstream step. The root go.mod require moves to the tag and the dev-only
   replace directive is deleted.
4. Bump `ts2goRuntimeVersion` in
   `coding/extension/host/subprocess/ts2go_versions.go` to the same tag, so
   the root module and every generated extension module require exactly one
   ts2go version. `TestTs2goModulePinMatchesRepoGoMod` is the gate that keeps
   the two in step.

The same loop applies to the PiG root module and the extension SDK module.
PiG is µPi's own root Go module (this repository, module
`github.com/MichaelKinsy/PiG`), not an external project; the generated
extension requires it by version, the same as any dependency. The generated
go.mod requires them at `v`+`pigversion.PigVersion` tags, with no replaces.
The consequence is deliberate and must not be a silent surprise:
extensions built from a dev checkout compile against the RELEASED
`lib/ts2goext` bridge at that tag, not the checkout's working copy. A bridge
edit in the checkout has no effect on extension builds until PiG is tagged
and the version constants move with it. Combined with the loss of
offline-hermetic builds above, a dev checkout's extension builds now depend on
published PiG, SDK, and ts2go tags resolving through the module proxy.

## Migration plan

T12 (full): DONE behind `TS2GO_PI_SDK_SHIM`.

1. `pisdk` config is wired into the ts2go.json the builder produces; the
   embedded shim sources are staged under `_pisdk/` and published through
   `moduleAliases`.
2. The `Type`/ambient-namespace constraint is resolved (see the constraint
   section above); no microPi compiler change was needed.
3. The real type declarations land with T13; the shims export any-typed
   aliases and port the regex pipeline's value stubs in the meantime.
4. Conformance: `TestTs2goPiSDKShimCorpus` compiles every Pi example corpus
   entry through both pipelines and diffs the outcomes; the shim path must not
   regress an entry the regex pipeline compiles.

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
  (`github.com/DustinEwan/ts2go`) before
  wiring.
- Extensions that import SDK members by side effect only (type imports) must
  keep resolving; the alias map covers specifiers, not member names, so this
  holds by construction.
- KNOWN FOLLOW-UP (cold-cache module resolution): with the replaces gone, the
  first extension build on a machine whose module cache lacks
  `github.com/MichaelKinsy/PiG@v<pigversion>` must download that module's zip
  (tens of MB) before the generated module resolves. On a slow link this
  exceeds per-build budgets (the spawn-extension build test is killed mid
  download by its context), and there is no single-shot, content-addressed
  pre-resolve step for the GENERATED module the way the toolchain archive has
  one. The fix is structural, not a timeout bump: resolve the generated
  module's PiG/SDK/ts2go dependencies once into a shared warm cache (or
  pre-warm the cache in the build image) instead of per-extension-build.
  Until then, warm the cache before extension builds on cold machines.