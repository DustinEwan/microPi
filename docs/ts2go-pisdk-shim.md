# pi SDK shim module design (T12)

Status: wired and sole path. T6 removed the regex stub-synthesis pipeline;
the shim path (`coding/extension/host/subprocess/builder_ts2go_pisdk.go`) is
now the only ts2go bridge path and `TS2GO_PI_SDK_SHIM` no longer exists.
This document is the contract the T13 implement works against.

## Problem

Until T6, `upi install` compiled a TypeScript Pi extension through
`synthesizePiAPIBridge`, which rewrote the staged sources with a pipeline of
regex passes: `rewritePiNodeImports` / `rewritePiImports` turned every
`@mariozechner/pi-*` and `node:*` import into a synthesized
`@earendil-works/pi-*` stub module (one file per import, imported names
collected from the extension's import statements), a family of patching passes
fixed the rewritten sources for ts2go language gaps, and
`writePiAmbientModules` / `writePiNodeModules` materialized the stubs and the
`__pi_*.ts` shims into the staged work dir.

That was fragile: the stub shape depended on what the regex saw in the
extension's import lines, every new SDK surface needed a new regex, and the
host ABI contract (`hostDeclarations`) was extracted by scanning the
synthesized text. T6 deleted the pipeline; the sections below describe the
shim path that replaced it.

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

Go surface (verified by `shim_test.go`):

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
- `ConfigFragment()` — the ts2go.json fragment the builder's config mirrors.
  The builder assembles the fragment itself (it rewrites the alias targets to
  the staged paths), so `ConfigFragment` is the reference shape the tests
  assert against rather than a call the builder makes.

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
`coding/extension/host/subprocess/builder_ts2go_pisdk.go`; T6 made it the only
path. It materializes the embedded shim sources into the staged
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
`ts2goShimFingerprint`) plus the sha256 of the embedded `ts2go_modules.zip`
(`ts2goModulesDigest` in `hashWithTs2goShims`), so a shim change, a modules
archive change, or a pipeline switch invalidates
cached extension binaries.

Passes T6 deleted:

- `rewritePiNodeImports`, `rewritePiImports` — specifiers resolve through
  `moduleAliases`; import lines stay untouched.
- `splitPiInlineTypeImports`, `rewritePiNamespaceBindings`,
  `rewritePiSDKSubclasses`, `rewritePiTUIConstruction`,
  `piFixStubSpecifiers` — the shim modules are authored to satisfy ts2go's
  constraints directly (factories instead of imported-class construction,
  no subclassing of imported classes), so no source patching is needed.
- `writePiAmbientModules`, `writePiNodeModules`, `piWriteValueStubs`,
  `piGeneratedStubFiles` — replaced by the embedded shim sources.
- `piHostDeclarationsFrom` — replaced by `pisdk.HostDeclarations()`.

Passes the shim path applies today (the complete list, in order): the global
preamble (`piSDKGlobalPreamble`: `process`/`performance` declarations and the
`__PiError` class), `piLocalJSToTS` (local .js specifiers resolve as .ts),
`rewritePiSDKNodeImports` (Node namespace-import flattening, bare and
`node:` specifiers), `rewritePiErrors`, `rewritePiUICustomGenerics`, and
`rewritePiDefaultExport` on the entry, plus the shim-specific wrappers
(`piSDKAPIWrapper` and `writePiTsConfig`).

Syntax the deleted passes used to patch is no longer patched. T6 removed
`rewritePiToolMethods`, `piRewriteDestructuredArrow`, `rewritePiPerformance`,
`rewritePiBufferCalls`, `rewritePiSpreadProperties`, `piRewriteThemeCalls` and
the class-shape passes (`rewritePiNamespaceBindings`,
`rewritePiSDKSubclasses`, `rewritePiConstructors`, `rewritePiSuperCalls`,
`rewritePiSetConstruction`) without a shim-side replacement, so an extension
that needs one of those rewrites now stops with a ts2go compile error instead
of a rewritten source. That is a deliberate failure mode (loud, not silently
mis-compiled), and it is why the four lowering passes above were kept rather
than deleted with the rest: they are the rewrites the corpus still needs.

Known ts2go constraint, resolved in full T12: ts2go treats imported value
names that collide with ambient namespace names (`Type`) as namespaces and
rejects member calls on the original name. Two pieces resolve it without a
compiler change in microPi: the sibling ts2go repo landed the validator fix
(`f5a5d67` "validate: allow member calls on imported-module bindings", which
adds `Decl.Imported` and skips the TSG3002 gate for member calls on import
bindings), and the shim exports `Type` as a real value re-exported from
`typebox.ts`, so `Type.Object(...)` is a member call on an imported binding.
The microPi-side requirement is that the vendored `lib/ts2go` and the embedded
toolchain carry that validator fix; the corpus test
`TestTs2goPiSDKShimCorpus` is the regression gate.

## Migration plan

T12 (full): DONE. T15 (regex-pipeline removal): DONE (T6).

1. `pisdk` config is wired into the ts2go.json the builder produces; the
   embedded shim sources are staged under `_pisdk/` and published through
   `moduleAliases`.
2. The `Type`/ambient-namespace constraint is resolved (see the constraint
   section above); no microPi compiler change was needed.
3. The real type declarations land with T13; until then the shims export
   any-typed aliases plus whatever values the shim modules themselves define.
   The regex pipeline's derived value stubs (`piWriteValueStubs`) are gone, so
   a member the shim does not export is a compile error.
4. Conformance: `TestTs2goPiSDKShimCorpus` compiles every Pi example corpus
   entry through the shim path (the regex pipeline it once diffed against was
   removed in T6); a compile failure fails the test.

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

T15 (delete the regex passes): DONE, as T6.

1. The wiring landed with T12.
2. The passes listed above were deleted from `builder_ts2go_pi.go` together
   with their tests; the four lowering passes were kept.
3. `piHostDeclarationsFrom` is gone; the builder calls
   `pisdk.HostDeclarations()`.
4. The `TS2GO_PI_SDK_SHIM` gate and `ts2goPiSDKShimEnabled` were deleted with
   the pipeline, so there is no flag left that selects the regex path.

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
- Stale comment left on purpose: `lib/ts2goext/pisdk/shim.go` still describes
  its declaration pattern as "the same shape the builder's
  `piHostDeclarationsFrom` scans for", and that function is gone. The whole
  `lib/ts2goext` tree is packed into `ts2go_modules.zip`, which
  `ts2gomodules_drift_test.go` compares against disk, so fixing the comment
  there means regenerating the archive. T6 kept the archive byte-identical
  instead; the comment rides along with the next archive rebuild.