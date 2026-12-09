# ts2go gallery corpus — load-status & gap analysis

> Corpus: 50 real packages pulled from the pi.dev/packages gallery
> (`test/parity/corpus/gallery/manifest.json`), driven by
> `test/parity/cmd/pigallery` (install → stage → ts2go build → load → wire probes).
> Runner: `pigallery -upi-bin <bin> -timeout 300s -out <dir>`.
>
> **Run:** `/tmp/gallery-run9` against `/tmp/upi-cp` (Math.trunc global + array
> destructuring landed), supersedes `/tmp/gallery-run8` (a transient go-download
> network regression that dropped the count to 5). Registered count is back to 7.
>
> **Run history:** run7 = 7 → run8 = 5 (network/toolchain-download flakes, not code)
> → run9 = 7. The two run9 timeouts (`pi-lens`, `gentle-pi`) are npm-install/build
> wall-clock, not ts2go failures.

## ts2go compiler/runtime fixes landed (this workstream)

These close first-error blockers that run 9/10 showed on real packages. All are
in the ts2go tree; the embedded toolchain zip must be regenerated before the next
corpus run picks them up.

- **`instanceof`** (was TSG1002, e.g. pi-mcp-adapter `abort.ts`): HIR const
  `JS.InstanceOf`, validate allow-list entry, lower → `tsgo.InstanceOf`.
  Runtime stamps each instance with a hidden `\x00constructor` tag and matches
  single-level class membership (no prototype chains; subclass chains are a
  documented divergence). Emitter auto-wires the class value object.
- **Logical assignment `??=` / `||=` / `&&=`** (was TSG1002, e.g.
  @benvargas/pi-claude-code-use `index.ts`): desugared in HIR build to the
  matching logical operator applied to an assignment
  (`x ??= y` → `x ?? (x = y)`), reusing the existing `NullishCoalesce` /
  `LogicalOr` / `LogicalAnd` runtime ops.

Verified end-to-end with function-scoped probe builds (`/tmp/instanceof-test`,
`/tmp/na2`); ts2go `internal/...` suites green (runtime failures are the
pre-existing pinned-node-oracle version mismatch, unrelated).

## Headline

| | count |
|---|---|
| total | 50 |
| **valid + registered** | **7** |
| failed | 41 |
| timeout | 2 |

The 7 that load are all simple, dependency-free extensions:
`pi-simplify` plus the six `.upstream` examples (hello, custom-header,
dynamic-tools, hidden-thinking-label, bookmark, entry-renderer).

**Every real npm package fails.** The dominant blocker is *module resolution*,
not compiler syntax.

## Failure taxonomy (TSG code → # of the 43 failed packages carrying it)

A package usually carries several codes at once; the first (blocking) diagnostic
is listed per package in the raw report.

| code | # pkgs | meaning |
|---|---|---|
| TSG0001 | 31 | TypeScript diagnostic — member gaps, `Buffer`, shim arity |
| TSG2001 | 31 | unsupported syntax — `new Map/Set/Promise`, `new Class()` |
| TSG3002 | 30 | member/method unsupported on a runtime value |
| TSG1001 | 29 | destructuring / `import *` / object spread |
| TSG1002 | 28 | `instanceof` + for-of destructuring |
| TSG1004 | 26 | import specifier not a local/alias module; dynamic `import()` |
| TSG3001 | 19 | unsupported global — **`process` (now fixed)**, others |

**run7 `new X` construct counts (occurrences):** `new Map` 1502, `new Promise` 732,
`new __pi_Set` 677, `new __PiError` 528, `new URL` 416, `new RegExp` 199,
`new AbortController` 106, `new WeakMap` 73. The `__pi_Set`/`__PiError` residuals
are `Symbol.iterator` + missing-property gaps, not the constructor itself.
| TSG1002 | 22 | `instanceof` |
| TSG4001 | 3  | async generators |

## Missing modules (how many failed packages want each)

### `node:` builtins (need Go shims — goal step 4)
| module | # pkgs |
|---|---|
| `node:crypto` | 52 |
| `node:child_process` | 46 |
| `node:net` | 16 |
| `node:module` | 8 |
| `node:test` | 8 |
| `node:assert/strict` | 8 |
| `node:sqlite` | 6 |
| `node:http` | 5 |
| unprefixed `fs` / `path` / `crypto` | 7 / 7 / 5 |

### npm packages (need the Go npm client — goal step 8)
`@modelcontextprotocol/client` (49), `@modelcontextprotocol/sdk/*` (9+6+5),
`undici` (6), `linkedom` (6), `p-limit` (4), `langsmith`, `@earendil-works/pi-tui`
members, etc.

### Relative modules (staging gap)
`./usage.ts`, `./types.ts`, `./config.ts`, `./picker.ts`, `./prompt.ts`,
`./commands/view.ts`, `./chunks/*.ts`, `#shared/site`, … — multi-file packages
whose sibling modules are not all staged/resolvable.

## Unsupported members/methods (TSG3002)

High-frequency families:
- **typebox / `__pi_schema`**: `get`, `set`, `optional`, `Optional`, `init`,
  `keys`, `check`, `extend`, `freeze`, `defineProperty`, `text`, `any`, `json`.
- **DOM-ish**: `removeEventListener`, `addEventListener`, `requestRender`,
  `waitForIdle`.
- **Number statics**: `Number.isNaN` (and the rest of the `Number` statics).

## Compiler syntax gaps (ts2go work — goal step 6)

- `new Map()` / `new Set()` / `new Promise()` / `new SomeClass()` (TSG2001) —
  runtime needs Map/Set; `new` is only allowed for class declarations today.
- ~~destructuring declarations~~ — array + object destructuring now supported
  (see "What has landed"); object spread, `import * as ns` remain (TSG1001/TSG1004).
- `instanceof` (TSG1002) — needs a hidden class tag on constructors.
- dynamic `import()` (TSG1004).

## What has landed since this run

- **node:child_process shim** (microPi `9d9bb00d7`): `execSync`/`execFileSync`/
  `spawnSync` host bridges (`lib/ts2goext/childprocess.go`); args cross the bridge
  as JSON strings (host decls reject arrays). Also fixed `fs.readdirSync` to return
  a JSON string for the same reason.
- **node:crypto shim** (microPi `e78ca054d`): `createHash`/`createHmac`/
  `randomUUID`/`randomBytes`/`randomInt`/`timingSafeEqual` host bridges
  (`lib/ts2goext/crypto.go`). Stateful Hash/Hmac TS classes buffer data and call
  the host once at `digest()`; `randomBytes` returns an object with a
  `toString(encoding)` because ts2go forbids `.toString` on string receivers.
  Covers the dominant corpus crypto surface (~855 of uses). Cipher/key/X509
  members remain unshimmed.
- **Unprefixed builtin aliases** (microPi `e6ffd279e`): `fs`/`path`/`crypto`
  written without the `node:` prefix resolve to the same synthesized shims.
- **TypeBox schema methods** (microPi `02d81eaa6`): the common `Type.Object /
  String / Optional / Number / Array / Union / Record / Literal / Enum / ...`
  builder methods are added to the ambient `__pi_Schema` and the pi-ai
  `__pi_SchemaImpl`, clearing the TSG3002 typebox family for command/tool
  parameter schemas. Value-level helpers (`Value.Get`/`Value.Check`) and the
  rarer constructors remain unshimmed.
- **`process` global** (ts2go `67085f2`, microPi `246a24efc`): validate allow-list
  (`env/platform/cwd/exit/argv/pid/version`), emitter → `tsgo.Process`, runtime
  `runtime/tsgo/process.go`, embedded in the regenerated toolchain/module zips.
  This removes the TSG3001 `process` blocker (25 pkgs) and the `process.*`
  TSG3002 member errors. Packages that *only* used `process` are the nearest-term
  wins; most still have other errors above.
- **node:fs shim expanded** (microPi `2fa879fac`): `appendFileSync`, `mkdirSync`,
  `readdirSync`, `rmSync`, `unlinkSync`, `copyFileSync`, `accessSync` + Go bridges
  in `lib/ts2goext/nodefs.go`.
- **Map/Set/WeakMap + Promise ctor + URL/RegExp/Number statics + localeCompare**
  (ts2go `a21b273`): jsapi method registry (`ReceiverMap/ReceiverSet/ReceiverWeakMap`),
  `Classify` for map/set/weakmap, `toString`/`valueOf`. Clears the `new Map/Set/WeakMap`
  and `new Promise<T>` construct gaps (run7 counts: `new Map` 1502, `new Promise` 732).
- **Array destructuring** (ts2go `49d76f3`): `const [a, b, ...rest] = arr` now lowers
  (positional `source[i]`, rest `source.slice(i)`); defaults and holes-in-default
  position fail closed; for-of array patterns remain unsupported. **Limitation:**
  module-level destructured bindings are assigned via IIFE in `main()` while the
  hoisted `var`-block initializers run in `init()` first, so a later module-level
  declaration that reads a destructured binding sees its zero value. Function-local
  destructuring (the common case) is unaffected; object destructuring shares this
  pre-existing limitation.

## Recommended order of attack

1. **Relative-module staging** (cheapest, unblocks many multi-file packages):
   stage the entry's whole directory and resolve sibling imports.
2. **`node:child_process` + `node:crypto` shims** (46 + 52 pkgs): the two biggest
   builtin gaps. `child_process` (execSync/spawnSync) is tractable; `crypto` is
   larger (hashing, random, hmac).
3. **typebox/`__pi_schema` runtime** (highest TSG3002 count): implement the schema
   builder methods in `lib/ts2goext`.
4. **`new Map/Set/Promise`** runtime + `instanceof` class tag.
5. **Go npm client** behind the installresolver seam for the npm-package imports.

Each step should be validated by re-running `pigallery` against a fresh binary and
re-bucketing `/tmp/gallery-runN/report.json`.