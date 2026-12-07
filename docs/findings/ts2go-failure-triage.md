# T19 — Failure Triage Report: pre-existing subprocess/extension test failures

> **Provenance header (added at commit time, 2026-12-07).**
> - **Date measured:** 2026-12-07.
> - **Measured against commit `6f8681477`** (T5, "route all TS/JS extension sources to
>   the ts2go builder") on `work/ts2go-normal-path`, in the pinned throwaway worktree
>   `/home/dustin/worktrees/t19-baseline`. The baseline for comparison is `180c1e98d`.
> - **The counts below are a LOWER BOUND.** Subprocess chunks `aa`, `ab` and `ac` were
>   timeout-truncated at the 750 s wall (they reached roughly test ~330/452, ~452/452
>   and ~400/452 respectively under machine load); only chunk `ad` completed (348 s).
>   The real failure count for `coding/extension/host/subprocess` is therefore higher
>   than the 242 unique names recorded in Appendix B. Do not treat the totals as exact.
> - **sub9's baseline predates the T21 / T14 / T23 merges.** The T5 verdict in §4 and the
>   bucket counts were taken at `6f8681477`, which is *before* `46a46c3b6` (T21 npm:/git:
>   extension roots), `9ffb911e6` (T14 batch 1 Node builtins), `ad6c8710a` (stale
>   embedded ts2go_modules.zip), `25c0ce154` (T23 staging scope), `2e3beb66e` (T24 quoted
>   go.mod replace paths) and `6aff38903` (T25 dead Node-launcher tests). Consequently
>   any "new vs. baseline" comparison in this document **conflates** T5's effect with
>   those later changes, and several buckets (notably B/C/H owned by T25, D+E owned by
>   T23, and the §3-J go.mod-spaces bug owned by T24) are expected to have moved since.
>   Treat this document as a snapshot of `6f8681477`, not of the current tree.

---

**Scope:** categorize the ~61 pre-existing failures in `coding/extension/host/...`,
`coding/extension/source/`, and subprocess test areas.
**Commit under test:** `6f8681477` (T5) on `work/ts2go-normal-path`, in throwaway
worktree `/home/dustin/worktrees/t19-baseline` (pinned; main checkout moves).
**Baseline for comparison:** `180c1e98d`, worktree `/home/dustin/worktrees/t19-base-180`.
**Date:** 2026-12-07. **Author:** sub9 (independent verifier, READ-ONLY).

> STATUS: FINAL v2 — all 4 subprocess chunks run (aa/ab/ac timeout-truncated at 750s
> under load, ad completed in 348s), host/{cellpack,fusepack,tsruntime,inproc,
> runtimecell} + source packages run. 242 unique subprocess failures + 2 host-package
> failures captured. Sections 4 (T5 verdict) and 5 (stale Node-launcher tests) are
> empirically verified on both commits. Failure counts are a LOWER BOUND for aa/ab/ac
> (timeout-truncated); ad is complete.

---

## 1. Method

- `go test ./coding/extension/host/subprocess/` (1810 tests) run in 4 alphabetical
  chunks via `-run` alternation, excluding the known hanger
  `TestBuilderBuildContextCancelsAndDrainsNodeRuntimePreflight` (run separately, bounded).
- Machine was CPU-saturated (load 10–18, 4 CPUs) from 3 concurrent worker lanes;
  chunks aa/ab hit their 750s wall near test ~330/~452 and ~400/~452 respectively.
  Failure sets below are therefore a **lower bound** for the full package, but cover
  the densest failure regions (A–N alphabetically, all Node/ts2go integration areas).
- Cross-reference: sub7's merged-tree run (`/home/dustin/tmp/subprocess-t14-verify.log`,
  HEAD `9ffb911e6`, 61 FAIL lines, also timeout-truncated).
- Env notes: `NODE_OPTIONS=--max-old-space-size=512`, `TMPDIR=/home/dustin/tmp`,
  `GOMAXPROCS=2`, `-p 2`. Worktree was initially missing `extensions/sdk-ts/node_modules`
  and `.upstream/v1.6.0` (untracked deps); symlinked from main checkout mid-run.
  Failures caused by their absence are marked **[worktree-artifact]**.

## 2. Bucket summary

| # | Bucket | Count (so far) | Owner |
|---|--------|----------------|-------|
| A | parity — ts2go compiler / JS-API-registry gaps (TSG errors) | ~45 | T6 (shim coverage) |
| B | stale-test — packed Node cell spawn `exec format error` (Node sidecar removed) | ~25 | T25 |
| C | stale-test — Node-launcher build/preflight tests | 4 | T25 |
| D+E | single-file staging-scope bug: whole-package staging → `.mjs` rename fail / symlink ReadFile fail / bridge OOM / build timeout | ~25 | T23 (sub8) |
| F | env — **Windows node.exe via WSL interop** (`process.platform=win32`): all Node-bridge probes fail `ERR_INVALID_FILE_URL_PATH`; + Node-version gate (v26 vs pinned v24.22.2) | ~90 | none (env: install Linux node) |
| G | stale-test — rebrand `.pig`→`.micropi` config root | 3 | none |
| H | stale-test — Node-runtime object-form command validation removed | 1 | T25 |
| I | env — missing tools (`uv`, `cargo`) → tests SKIP, not fail | 0 fails | none |

Counts are unique test names across all 4 subprocess chunks (242 total; aa/ab/ac
timeout-truncated → lower bound) plus host packages (cellpack 1, inproc 1). Bucket
assignment is by dominant error signature; many tests carry two signatures (e.g. a
parity TSG error AND a WSL node-bridge error), counted once under the more specific
product-side bucket. The full name list is in the appendix.

## 3. Bucket details

### A. parity — ts2go compiler / JS-API-registry gaps (~30 tests) — owner: T6

The ts2go transpiler + shared JS API registry cannot compile extensions that use
Node-runtime-only APIs. Error signatures:

- **TSG3002 `method "X" is unsupported`** — `setEditorComponent`,
  `addAutocompleteProvider`, `newSession`, `getActiveTools`, `setModel`:
  - TestNodeAutocompleteChangeReentersPackedEditor
  - TestSyncPendingAutocompleteReachesOnlyAnEditorBuiltWithoutAProvider
  - TestNodeAutocompleteChainTellsTheHostWhenItAwaitsIO
  - TestPackedNodeMembersShareTheBaseProvidersIOAnnouncement
  - TestSyncAutocompleteNamesTheExtensionWhoseEditorRefused
  - TestSessionStartReplyWaitsForTheEditorInstallNotice
  - TestSlowAutocompleteProviderShowsItems
  - TestAutocompleteProviderErrorIsReturned
  - TestDrainAwaitsIsolatedNodeCommandThatWaitsForSessionChange (`newSession`)
  - TestNodeActionsThrowDuringFactory (`getActiveTools`, `setModel`)
  Evidence: `autocomplete_packed_editor_test.go:61: ... TSG3002: method "setEditorComponent" is unsupported`.
  These methods exist only in `runtime-node/runtime.mjs` (Node sidecar); no Go/ts2go shim.

- **TSG0001 `__pi_node_fs` missing members** (`appendFileSync`, `readdirSync`):
  - TestSharedCellsNeverShareAQuarantinedCell
  - TestSharedCellsOutliveTheSpawnersLoadContext
  - TestLoadAllConcurrentStartReportsFailuresInPlanOrder
  - TestLoadAllPreparesConcurrentlyAndRunsFactoriesInPlanOrder
  - TestNodeReadyPublishesNativeCompileCache (also `process`)
  Evidence: `cell_registry_test.go:140: ... TSG0001: Module '"./__pi_node_fs.ts"' has no exported member 'appendFileSync'`.

- **TSG0001/TSG3001 `process` global unsupported**:
  - TestCleanExtensionExitIsReported (`Cannot find name 'process'`)
  - TestSharedIsolatedNodeLauncherStartsInTheSpawnersGroup (fixture uses `process` + `appendFileSync`)

- **TSG2001/TSG1001/TSG1002 syntax + registry gaps**:
  - TestNodeUICallScheduledByAFinishedHandlerRuns (TSG2001 `new`, TSG1001 Method)
  - TestIsolatedStderrLogLoadFailure (broken fixture; generated code panics at init — see also §3-J)
  - TestContextIdentityCrossesSDKTransports/node (TSG1001 Spread unsupported)
  - TestNodeCommandArgumentCompletionsRunInTheExtensionProcess (registry member access; `mcp has no argument completions`)
  - TestNodeFlushesCompileCacheBeforeItRegisters (no whitelisted shim)
  - TestNodeJitiCachePersistsWithoutStaleSource (pinned TS compiler diagnostic)
  - plus TestNodeAdmissionDoesNotBindActionsBeforeFactoriesFinish,
    TestNodeCellInterleavedGoFactoryKeepsOrderAndBus, TestNodeRequestContextSpreadsLikePi,
    TestNodeMarkdownTransformerDoesNotCacheAcrossMessages, TestNodeEventSubscriptionChangesApplyToNextSnapshot,
    TestNodeRuntimeLoadsHighlightLanguages* (registry/syntax errors, same family)

**Verdict:** these are genuine ts2go-vs-Node parity gaps, not flakes. Fix = extend the
ts2go JS API registry / node:fs / node globals shims (T6 scope) or port the tests to
supported APIs.

### B. stale-test — packed Node cell spawn `exec format error` (~22 tests) — owner: T25

Packed Node cells publish a `runner` file that is a **text marker**
(`pig-node-launcher:<format>`, mode 0644 — see `packed_node.go:174-203`). Since the
Node sidecar removal (180c1e98d made `usesNodeRuntime` return false; no non-test code
handles the `pig-node-launcher:` marker), the packed-Go spawner
(`packed_go.go:848`) execs the marker file directly →
`fork/exec .../runner: exec format error`.

Evidence (representative): `node_cell_shared_test.go:99: ... spawn packed runner
/tmp/pig-sp-*/pig/cache/cells/node/*/runner: fork/exec ...: exec format error`.

Tests: TestSharedNodeCellCountersAreInstanceLocal, TestSharedNodeCellKeepsEachHostsEventBusApart,
TestSharedNodeCellKeepsVirtualWritesPerHost, TestSharedNodeCellAdmitsAHostWhoseJoinedProcessExitsBeforeAdmission,
TestSharedNodeCellKeepsOneBeforeExitListenerAcrossSessions, TestSharedNodeCellKeepsServingTheOtherHostAfterOneCloses,
TestSharedNodeCellAbortsOnlyTheEmittingHostsRun, TestSharedNodeCellCountsPendingToolsPerHost,
TestSharedNodeCellCrossesPayloadsToTheRequestersHostFirst, TestSharedNodeCellDrainsOnlyTheClosingHost,
TestSharedNodeCellDropsAGroupsStateWhenItsLastRuntimeLeaves, TestSharedNodeCellHoldsRegistryWritesPerHost,
TestSharedNodeCellKeepsAGroupsBusWhileAListenerRemains, TestSharedNodeCellNeverCrossesAPayloadToAForeignGroup,
TestSharedNodeCellReportsAnIdleLoopOnlyWhenNoOtherHostServes, TestSharedCellsAdmitASecondHostIntoTheRunningProcess,
TestSharedCellsStartTheSameCellOnceUnderARace, TestSharedCellsForgetAProcessWhenItsLastHostLeaves,
TestHostsWithoutARegistryKeepOneProcessEach, TestNodeEventBusListenersRemovedOnReloadAndShutdown,
TestHostTracksTheNodeCellItStarts, TestSharedCellsNeverShareAQuarantinedCell (mixed A+B),
TestCloseInCloseCallbacksSurvivesAFailingMechanism (mixed B+F).

**Verdict:** the packed-Node-cell product path is dead (Node sidecar removed). These
tests assert removed behavior → DELETE or port to ts2go cells (T25). The dead
`packed_node.go` publish path should also be removed or it will keep producing
un-spawnable cells.

### C. stale-test — Node-launcher build/preflight tests (4) — owner: T25

See §5 for the precise T25 list with file:line and delete/update recommendations.

### D+E. single-file staging-scope bug (~13 tests) — owner: T23 (staging scope) / T5 follow-up

**Unified root cause (code-read, `builder_ts2go.go:61-84`):** for a SINGLE-FILE source,
`buildTs2go` computes `stageSource = findPackageRoot(src)` — which walks up to the
nearest package.json, i.e. the **repo root** for testdata fixtures — and stages the
WHOLE package tree into workDir. `tsSourceForNodeEntry` only maps `.js` entries, so
`.mjs`/`.cjs`/`.ts` single files all take the whole-package path. Three observed
manifestations:

1. **`.mjs` rename failure** — `entryRel` stays `Base(src)`, but the file landed at
   `<workDir>/coding/.../src.mjs` → `stage ts2go JavaScript entry as X.ts: rename
   <workDir>/X.mjs: no such file or directory`.
2. **symlink ReadFile failure** — `copyDirContents` treats a symlink as a file
   (`entry.IsDir()` is false for symlinks) → `stage ts2go source: read
   <repo>/.upstream/current: is a directory` (`.upstream/current` is an untracked
   setup symlink present in the main checkout; reproduced in my worktree after
   symlinking it in). This is the error sub7's merged-tree run showed for
   TestFooterFactory*/TestCustomOverlay/TestSessionLog*/TestNodeDialog* etc.
3. **ts2go build timeout** — staging a 27k-file tree makes the ts2go compile exceed
   the build deadline under load → `ts2go library: context deadline exceeded`.

Tests (manifestation 1): TestAudit992NodeBridgeForwardsFederationOnlyAnthropicRequest,
TestNodeRuntimeFirstBranchReadOfAPersistedSession, TestHost_Integration_TSCustomOverlay,
TestHost_Integration_TSWidgetFactoryRendersInvalidatesResizesAndClears,
TestHost_Integration_TSParameterProperties, TestHost_Integration_CommandCustomOverlayWaitsForUser,
TestHost_Integration_RequestRenderBurstIsCoalescedBeforeIPC,
TestHost_Integration_ToolCustomOverlayWaitsForUser,
TestRegisteredProviderConfigAcrossProcessesMatchesPi (also TSG3002 "deref" — bucket A),
TestRegisteredProviderConfigXrefLifetime, TestReloadNodeFactoryDiagnosticMessages,
TestReloadReturnsConfiguredOrderForMixedPackedAndIsolatedCells,
TestReloadReportsUnresolvedConfigsWithoutFailing, TestReloadIsolatesExtensionLoadFailures,
TestNodeCellLoadsItsOtherMembersWhenOneEntryPointIsGone,
TestRestartAdoptsTheNewRegistrationsDeclarations (packed-node reload).
Tests (manifestation 2, from sub7 merged-tree log): TestFooterFactoryReceivesProvider,
TestFooterFactoryRefreshesAfterStatusChange, TestCustomOverlayExposesTerminalGeometry,
TestSessionLogReplicatesIncrementally, TestNodeRuntimeReportsRealUIStateNotStubs,
TestNodeRuntimeExposesSessionAndWorkingVisibleAPI, TestNodeDialogPublishesExpansionBeforeCompletion.
Tests (manifestation 4 — **bridge OOM**, chunk ad): TestSubagentExampleChildLifecycle,
TestSubagentExampleModelFacingOutputAndRendering, TestSubagentExampleRuntimeIntegration,
TestSubagentExampleStartsTheChildThroughTheHarnessEntry, TestSubagentExampleTaskCwdAgentDiscovery,
TestSubagentProjectTrustUpstream — building the upstream subagent example
(`.upstream/current/packages/coding-agent/examples/extensions/subagent/index.ts`)
stages the whole upstream package tree; the ts2go bridge (embedded node, capped at
512MB by the required `NODE_OPTIONS=--max-old-space-size=512`) dies with
`FATAL ERROR: Reached heap limit ... JavaScript heap out of memory` →
`tsapi bridge failed: signal: aborted`. This is the "bridge OOM / rc=124" family the
task brief attributed to T23 staging — same root cause (staging scope), and a scoped
staging fix (sub8/T23) should resolve it.

Tests (manifestation 3): TestHost_Integration_RequestRenderFromTimer,
TestHost_Integration_TSDoomOverlayOptions, TestHost_Integration_TSFileShim,
TestHost_Integration_TSWidgetFactoryIsNotRunOutsideTheTUI,
TestContextEditReachesTheNextExtensionsHandler.

**Note:** pre-existing — at 180c1e98d the manifestation-1 tests failed with
`ts2go compiles TypeScript sources; a plain JavaScript extension has no .ts entrypoint`.
T5 changed the failure mode, did not fix it. Fix = stage the entry's own directory for
single-file sources (or teach `tsSourceForNodeEntry` about `.mjs`/`.cjs` and compute
`entryRel = Rel(stageSource, src)`); also make `copyDirContents` skip/handle symlinks.
This is exactly sub8's T23 staging-scope area — coordinate the fix there.

Single-file `.mjs` extension sources built through the host fail with:
`stage ts2go JavaScript entry as X.ts: rename <workDir>/X.mjs <workDir>/X.ts: no such file or directory`.

Root cause (code-read, `builder_ts2go.go`): `tsSourceForNodeEntry` only maps `.js`
entries (`if !strings.HasSuffix(strings.ToLower(entry), ".js") { return entry }`), so
for `.mjs` it returns the entry unchanged; `stageSource` becomes
`findPackageRoot(src)` which walks up to the **repo root** (has package.json) and
stages the WHOLE repo into workDir, while `entryRel` stays `Base(src)` → the rename
target `<workDir>/X.mjs` does not exist (the file landed at
`<workDir>/coding/.../X.mjs`). Direct single-file builds outside a package tree work
(proven: TestNodeLauncherArtifactDoesNotRequirePOSIXShell passes on T5).

Tests: TestAudit992NodeBridgeForwardsFederationOnlyAnthropicRequest,
TestNodeRuntimeFirstBranchReadOfAPersistedSession, TestHost_Integration_TSCustomOverlay,
TestHost_Integration_TSWidgetFactoryRendersInvalidatesResizesAndClears,
TestHost_Integration_TSParameterProperties, TestHost_Integration_CommandCustomOverlayWaitsForUser,
TestHost_Integration_RequestRenderBurstIsCoalescedBeforeIPC,
TestHost_Integration_ToolCustomOverlayWaitsForUser.

**Note:** pre-existing — at 180c1e98d these failed with
`ts2go compiles TypeScript sources; a plain JavaScript extension has no .ts entrypoint`.
T5 changed the failure mode, did not fix it. Fix = teach `tsSourceForNodeEntry`
`.mjs`/`.cjs` and compute `entryRel = Rel(stageSource, src)`; also avoids the
whole-repo staging (T23 overlap).

### F. env — Node-bridge oracle / WSL / npm deps (~60+ tests) — owner: none (environment)

**ROOT CAUSE FOUND (definitive):** `node` on PATH (`/home/dustin/.local/bin/node`) is a
shell wrapper that execs **Windows node.exe** via WSL interop:
`#!/bin/sh` + `exec "/mnt/c/Program Files/nodejs/node.exe" "$@"`.
`node -e "console.log(process.platform)"` → **win32**. No Linux Node is installed.
Windows Node sees WSL paths as `\\wsl.localhost\Ubuntu\...` UNC paths, so ESM
resolution and `fileURLToPath` use the **Win32** parser and reject POSIX file URLs:
`TypeError [ERR_INVALID_FILE_URL_PATH]: File URL path must be absolute`
(`input: 'file:///home/dustin/worktrees/.../runtime-node/runtime.mjs'`,
`module: 'file://wsl.localhost/Ubuntu/.../[eval1]'`, stack in
`getPathFromURLWin32`). Every Node-bridge probe (`pioracle`, `--eval` loaders,
`Generations.admit`) therefore dies at startup. `nodeCellRequireNode(t)` gates pass
(node exists and runs), so the tests proceed and fail deep inside Node.
**Fix: install a Linux Node in WSL (or point the bridge at one). This is environmental —
do not chase these as product bugs.** This single root cause explains the large
TestNodeRuntime*/TestSharedNodeCell*/TestSessionReplacement* failure cluster in
chunk ac (96 `wsl.localhost` occurrences in chunk ac alone).

Two sub-families (both downstream of the above or of missing npm deps):

1. **WSL file-URL resolution**: Node (v26.4.0) on this WSL box resolves module URLs
   as `file://wsl.localhost/Ubuntu/home/dustin/...` and the Node-bridge probes fail:
   `module: 'file://wsl.localhost/Ubuntu/.../[eval1]'`,
   `at async Generations.admit (file://wsl.localhost/Ubuntu/.../runtime-node/generations.mjs:79:14)`.
   Tests: TestNodeHighlightRegistrationWaitsForHostRequests,
   TestNodeLoadsHighlightLanguagesWithoutHoldingTheEventLoop,
   TestNodeRenderRequestAfterReadyIsAnsweredBeforeTheHighlightRegistration,
   TestNodeRuntimeRPCCommandReportsBlockedOnlyWhileSuspended,
   TestNodeLoadsHighlightLanguagesAfterStartupSessionStart.

2. **Node version gate**: TestToolCallHandlerThrowIsWordedAsPi,
   TestToolCallReplyKeepsALoneSurrogateTheHandlerLeftAlone refuse to run:
   `node "v26.4.0" is not the qualified Node v24.22.2 (.node-version): this oracle's
   answers depend on...` — the oracle tests pin Node v24.22.2 via `.node-version`;
   the box has Windows Node v26.4.0. Environmental (same root cause as F).

3. **Node bridge / runtime crashes + missing deps**:
   `pioracle: node failed: exit status 1` + `node:internal/modules/esm/resolve:272`
   (TestNodeBarrelExportsEveryValuePiExports, TestNodeHostServesTheSDKBarrelPiExports),
   `Node.js v26.4.0` crash (TestNodeCellRepeatedCrashesStayIsolated),
   MessagePort errors (TestNodeProviderSocketFrameCopyIsLinear,
   TestNodeProviderSocketRejectsBadFrameBeforeNextEnvelope),
   TestNodeCompileCache* (mixed: `pioracle: node failed` + TSG errors),
   TestNodeFileURLMatchesNodePathToFileURL (nodeFileURL vs Node url.pathToFileURL on
   `dir with spaces/quote"less<greater>` — needs triage: real Go bug or Node-version drift),
   TestNodeLoadTimeActionsMatchPiLoader — **[worktree-artifact]** `pinned Pi package
   missing (run npm ci in extensions/sdk-ts)`; fixed mid-run by symlinking
   node_modules from the main checkout.

**Action:** these need an idle-box re-run with node_modules present; the WSL-URL
family is environmental (WSL + Node 26), the `pioracle: node failed` family may be
the same WSL issue surfacing in the bridge.

### G. stale-test — rebrand pig→micropi (3) — owner: none

- TestNewHostUsesEnvironmentHomeForConfigRoot: `config_root_test.go:23: builder config
  root = ".../.micropi", want ".../.pig"`
- TestNewHostUsesXDGConfigRoot: `config_root_test.go:38: ... "micropi", want "pig"`
- TestRegisterPublishesTheNodeCellOnlyUnderThePigHome (cellpack, node_cell_test.go:318):
  product publishes to `xdg/micropi/piglet-binary-cells/...`, test wants `xdg/pig/...`
Product renamed pig→micropi; tests still expect `.pig`. UPDATE expectations.

### Host packages outside subprocess — results (6f8681477)

- `coding/extension/host/fusepack`: **ok** (0 failures)
- `coding/extension/host/tsruntime`: **ok** (0 failures — the WSL unit tests pass; the
  WSL problem only bites real Node runtime launches, bucket F)
- `coding/extension/source`: **ok** (0 failures)
- `coding/extension/host/cellpack`: **1 failure** (TestRegisterPublishesTheNodeCellOnlyUnderThePigHome → bucket G)
- `coding/extension/host/inproc`: **1 failure** (TestRunnerShortcutsMatchPi → bucket F:
  WSL Windows-node + `undefined/pi-coding-agent` pinned-package path)
- `coding/extension/host/runtimecell`: **ok** (0 failures, 337s)

### H. stale-test — Node-runtime command validation (1) — owner: T25

TestAuditNodeRunnerRejectsObjectFormCommandRegistration: expects the Node runner to
reject object-form `registerCommand` handlers; with the sidecar gone the extension
loads and `failures=[]` (`audit_992_command_validation_test.go:27`). The asserted
rejection was a Node-runtime behavior. DELETE or re-point at ts2go validation.

### I. env — missing tools (SKIPs, not failures)

`uv not installed` (TestBuildExtCommand_PythonWithUV etc.) and `cargo is not
installed` (TestBuilderUsesStagedRustSDKWithoutCommittedPath) produce **SKIP**, not
FAIL. No action needed for the failure count; note for CI completeness.

### J. other — observed anomalies

- **tsgo native panic**: `panic: (tsgo.thrownValue)` from
  `pig.local/ts2go/broken/generated.init.0` during TestIsolatedStderrLogLoadFailure —
  the intentionally-broken fixture's generated code panics at init; the test expects a
  graceful load-failure report but the native panic escapes. Worth a T6/ts2go ticket.
- **Latent product bug (spaces in cache path)**: TestNodeLauncherSpawnsNodeDirectlyWith
  LauncherArguments and TestNodeBootstrapStartsInADirectoryWithURLSpecials fail on T5
  with `go.mod:11/13/15: usage: replace ...` — the generated go.mod
  (`builder_ts2go.go:232`) interpolates absolute replace paths unquoted; paths with
  spaces (`cache root with spaces`, `space # percent% é`) break `go mod tidy`. Real
  users with spaces in HOME/cache paths would hit this. (Tests themselves are stale
  per §5, but the bug is product-side.)
- **testbudget starvation**: several logs show `testbudget: the go test -timeout
  deadline is ... away` — the package is slower than its shard budget on this box;
  failures after such a line may be slowness, not hangs (see `automation/ci/test-grouped.sh`).

## 4. T5 verdict (FIXED / BROKEN) — FINAL, empirically verified

sub2's T5 report claims: *"T5 fixed 2 tests (a duplicate-identity cache test and a
POSIX-shell artifact test) and broke none."*

**Method:** precompiled test binaries from both commits
(`/home/dustin/tmp/t19-sub-180.test`, `t19-sub-6f8.test`), identical targeted runs
(PATH must include go; ts2go builds need it). Logs: `t19-verdict-180.log`,
`t19-verdict-6f8b.log`.

| Test | 180c1e98d | 6f8681477 | Verdict |
|------|-----------|-----------|---------|
| TestBuildCachesDuplicateIdentityUnderPortableFileName | **FAIL** (`plain JavaScript extension has no .ts entrypoint`) | **PASS** | FIXED by T5 ✔ |
| TestNodeLauncherArtifactDoesNotRequirePOSIXShell | **FAIL** (same `.mjs` error) | **PASS** (artifact is a Go binary, no `#!/bin/sh`) | FIXED by T5 ✔ |
| TestDuplicateIdentityStderrLogHasPortableFileName | PASS | PASS | unchanged |
| TestNodeLauncherSpawnsNodeDirectlyWithLauncherArguments | FAIL (`.mjs` error) | FAIL (go.mod spaces bug) | still fails, different error — NOT newly broken |
| TestNodeBootstrapStartsInADirectoryWithURLSpecials | FAIL (`.mjs` error) | FAIL (go.mod spaces bug) | still fails, different error — NOT newly broken |
| TestBuilderBuildContextCancelsAndDrainsNodeRuntimePreflight | **HANGS** (50s timeout panic) | **HANGS** (35s timeout panic) | pre-existing hang, NOT broken by T5 |
| TestBuilder_NodeHashIncludesSourcePath (180) / TestBuilder_Ts2goHashIsContentAddressed (6f8) | PASS / PASS | — | rename, both pass |

**Verdict on sub2's claim: CONFIRMED with one caveat.**
- FIXED: exactly the 2 claimed tests — `TestBuildCachesDuplicateIdentityUnderPortableFileName`
  and `TestNodeLauncherArtifactDoesNotRequirePOSIXShell`. Both fail at 180c1e98d with
  `ts2go compiles TypeScript sources; a plain JavaScript extension has no .ts entrypoint`
  and pass at 6f8681477 because T5's `ts2goJsEntryToTS` renames the `.mjs` entry to `.ts`.
- BROKEN: no test that passed at 180c1e98d was observed to fail at 6f8681477 in the
  targeted set. The hanging preflight test hangs on BOTH commits (single `.ts` file was
  already routed to ts2go at 180c1e98d — `builder.go:276-281` — so the Node preflight
  never runs on either commit).
- CAVEAT: T5 changed the failure *mode* of bucket-D tests (`.mjs` rename error instead
  of `no .ts entrypoint`) and exposed the latent go.mod-spaces bug (§3-J), but neither
  converts a pass into a fail. A full 1810-test differential on both commits was not
  run (box saturation); the targeted differential covers every test whose behavior T5's
  routing change can touch.

## 5. The 6 stale Node-launcher tests (T25 scope) — FINAL

| # | Test | file:line | 180c1e98d | 6f8681477 | Recommendation |
|---|------|-----------|-----------|-----------|----------------|
| 1 | TestNodeLauncherSpawnsNodeDirectlyWithLauncherArguments | node_launch_test.go:23 | FAIL | FAIL (go.mod spaces) | **DELETE** — asserts `Build` produces a `.runtime/` tree and spawns `node` directly; ts2go produces a self-contained Go binary. No ts2go equivalent behavior to assert. (Optionally keep a variant asserting the binary has no `#!/bin/sh` — already covered by #2.) |
| 2 | TestNodeLauncherArtifactDoesNotRequirePOSIXShell | node_launch_test.go:202 | FAIL | **PASS (fixed by T5)** | **UPDATE→KEEP** — now passes and is meaningful (artifact must not be a shell script). Rename to reflect ts2go, drop the `.runtime` expectations. |
| 3 | TestNodeBootstrapStartsInADirectoryWithURLSpecials | node_launch_test.go:234 | FAIL | FAIL (go.mod spaces) | **DELETE** — asserts the Node bootstrap files (`node-cli.mjs`, `node-cell.mjs`) exist in a `.runtime/` tree; that tree no longer exists. URL-specials coverage belongs in a ts2go path test if desired. |
| 4 | TestSharedIsolatedNodeLauncherStartsInTheSpawnersGroup | node_launcher_group_linux_test.go:29 | FAIL | FAIL (TSG0001 fixture) | **UPDATE** — the process-group assertion is still product-relevant for ts2go cells; port the fixture to a ts2go-buildable source (drop `process`/`appendFileSync` usage) instead of deleting. |
| 5 | TestLauncherDropsAnExportedPigExtGroup | node_launcher_group_linux_test.go:51 | FAIL | FAIL (same family) | **UPDATE** — same as #4; group hygiene logic still exists in the spawner. |
| 6 | TestBuilderBuildContextCancelsAndDrainsNodeRuntimePreflight | node_preflight_unix_test.go:21 | HANG | HANG | **DELETE or REWRITE** — asserts the Node runtime preflight runs (and is cancellable) during a `.ts` build; `.ts` now routes to ts2go, the preflight never runs, and the test deadlocks on its FIFO. If preflight-cancellation coverage is still wanted for the *launch* path (host.go:3595), rewrite against a warm-extension launch, not a build. |

Related but not counted in the 6: `TestFactoryLauncherEnvCarriesTheHostGroupOnlyWhenSharing`
(node_launcher_group_test.go:13) and `TestNodeLauncherAdmitsItsFirstGenerationInTheHostGroup`
(node_launcher_group_test.go:28) exercise launcher helpers that still exist;
`TestNodeRuntimePreflight*` (node_preflight_test.go:15,44,63) exercise the warm-launch
preflight which is still live code.

## 6. Prioritized recommendations

1. **T25 — delete/port the dead Node-sidecar test surface** (buckets B, C, H: ~27 tests).
   Largest single block of failures; all assert removed behavior. Also delete or gate
   `packed_node.go`'s publish path so it stops producing un-spawnable `runner` markers.
2. **T5 follow-up — fix `.mjs`/`.cjs` staging** (bucket D, ~8 tests): teach
   `tsSourceForNodeEntry` about `.mjs`/`.cjs`, compute `entryRel` relative to
   `stageSource`. Unblocks the TestHost_Integration_TS* family and removes a
   whole-repo-staging hazard (overlaps T23).
3. **T6 — extend ts2go JS API registry / node:fs / node globals shims** (bucket A, ~30
   tests): `setEditorComponent`, `addAutocompleteProvider`, `newSession`,
   `getActiveTools`/`setModel`, `appendFileSync`/`readdirSync`, `process`. Biggest
   count; each shim unblocks several tests. File the `tsgo.thrownValue` native-panic
   escape (§3-J) here too.
4. **Product bug — quote/validate replace paths in generated go.mod** (§3-J):
   `builder_ts2go.go:232` breaks on cache paths containing spaces. Small fix, real-user impact.
5. **Re-verify on an idle box** (buckets E, F): the 5 `context deadline exceeded`
   tests and the ~12 Node-bridge/WSL tests need a quiet machine + node_modules present
   before they can be finally bucketed. If the WSL-URL family persists on WSL, it is
   environmental (document, don't fix).
6. **Trivial stale-test updates** (bucket G): `.pig`→`.micropi` expectations, 2 tests.

## Appendix — evidence files

- `/home/dustin/tmp/t19-sub-chunk-aa.log` (chunk 1, 25 FAIL, timeout-truncated)
- `/home/dustin/tmp/t19-sub-chunk-ab.log` (chunk 2, 60 FAIL, timeout-truncated)
- `/home/dustin/tmp/t19-sub-chunk-ac.log` (chunk 3, running)
- `/home/dustin/tmp/t19-subprocess-6f868.log` (first full-package attempt, 23 FAIL before 550s timeout)
- `/home/dustin/tmp/t19-verdict-180.log`, `t19-verdict-6f8b.log` (T5 differential)
- `/home/dustin/tmp/subprocess-t14-verify.log` (sub7, merged tree `9ffb911e6`, 61 FAIL, cross-ref)
- `/home/dustin/tmp/t19-fails-6f8-partial.txt` (85 unique failing test names @ 6f8681477)


## Appendix B — full unique failing test names @ 6f8681477 (242 subprocess + 2 host)

```
TestADeferredRetirementLeavesTheNextGenerationConnectableInEverySDK
TestAbortedToolCallSettlesCooperativelyOrFailsAfterTheGrace
TestAudit992NodeBridgeForwardsFederationOnlyAnthropicRequest
TestAuditNodeRunnerRejectsObjectFormCommandRegistration
TestAutocompleteProviderErrorIsReturned
TestCleanExtensionExitIsReported
TestCloseInCloseCallbacksSurvivesAFailingMechanism
TestConcurrentIsolatedStartsClaimOnlyCompleteProcesses
TestContextEditReachesTheNextExtensionsHandler
TestContextIdentityCrossesSDKTransports
TestDebugToolchainPack
TestDrainAwaitsIsolatedNodeCommandThatWaitsForSessionChange
TestEmbeddedNodeRuntimeWidthUtilities
TestExtensionHostLogsStayInScopedTempDir
TestFailedIsolatedStartReapsItsProcessBeforeLoadAllReturns
TestHostAnswersACallItHasNoHandlerFor
TestHostFinalExtensionSetDoesNotRetryFailedPreload
TestHostFinalExtensionSetOwnsUnselectedPreloadUntilShutdown
TestHostFinalExtensionSetPreservesPreTrustState
TestHostLoadAndReloadPreserveConfiguredGuardOrder
TestHostTracksTheNodeCellItStarts
TestHost_Integration_CommandCustomOverlayWaitsForUser
TestHost_Integration_RequestRenderBurstIsCoalescedBeforeIPC
TestHost_Integration_RequestRenderFromTimer
TestHost_Integration_TSCustomOverlay
TestHost_Integration_TSDoomOverlayOptions
TestHost_Integration_TSFileShim
TestHost_Integration_TSParameterProperties
TestHost_Integration_TSWidgetFactoryIsNotRunOutsideTheTUI
TestHost_Integration_TSWidgetFactoryRendersInvalidatesResizesAndClears
TestHost_Integration_ToolCustomOverlayWaitsForUser
TestHostsWithoutARegistryKeepOneProcessEach
TestIsolatedSessionReplacementKeepsTheCacheThroughASymlinkedCwd
TestIsolatedStderrLogLifecycle
TestIsolatedStderrLogLoadFailure
TestLoadAllConcurrentStartReportsFailuresInPlanOrder
TestLoadAllPreparesConcurrentlyAndRunsFactoriesInPlanOrder
TestLoadErrorCarriesExtensionProcessCause
TestNewHostUsesEnvironmentHomeForConfigRoot
TestNewHostUsesXDGConfigRoot
TestNodeActionsThrowDuringFactory
TestNodeActiveToolsNarrowedToNoneSurvivesTheWire
TestNodeAdmissionDoesNotBindActionsBeforeFactoriesFinish
TestNodeAutocompleteChainTellsTheHostWhenItAwaitsIO
TestNodeAutocompleteChangeReentersPackedEditor
TestNodeBackgroundIsIdleReadsTheHostLive
TestNodeBarrelExportsEveryValuePiExports
TestNodeBeforeProviderHeadersRespondsWithMutatedHeaders
TestNodeBootstrapStartsInADirectoryWithURLSpecials
TestNodeCellInterleavedGoFactoryKeepsOrderAndBus
TestNodeCellLoadsItsOtherMembersWhenOneEntryPointIsGone
TestNodeCellRepeatedCrashesStayIsolated
TestNodeCommandArgumentCompletionsRunInTheExtensionProcess
TestNodeCompatCompletionAbortCancelsHostRequest
TestNodeCompileCacheStartsAtLibraryImportAndChecksSourceBytes
TestNodeCompileCacheSurvivesCorruptAndForeignEntries
TestNodeConfigRootMatchesTheSharedMatrix
TestNodeContextAndUIMethodsWorkDetached
TestNodeContextHasPendingMessagesReadsTheHostLive
TestNodeContextMembersThrowOnceTheRuntimeIsStale
TestNodeCrashAfterRetainedReloadRecoversWithoutReplay
TestNodeCustomFactoryGetsKeybindingsAndFocus
TestNodeCustomOverlayResolutionAndResize
TestNodeCustomOverlaySizingDefaults
TestNodeEventBusListenersRemovedOnReloadAndShutdown
TestNodeEventSubscriptionChangesApplyToNextSnapshot
TestNodeExtensionReadsExactlyTheSessionTheHostHolds
TestNodeExtensionUserAgentNamesPiGAndItsVersion
TestNodeFactoryLoadsAndReloadsWithControlCharactersInTheSocketDirectory
TestNodeFactoryWithControlCharacterBasenameLoadsAndReloads
TestNodeFileURLMatchesNodePathToFileURL
TestNodeFireAndForgetReportsHostErrorsButNotShutdown
TestNodeFlushesCompileCacheBeforeItRegisters
TestNodeHandlerErrorCarriesItsStack
TestNodeHighlightRegistrationWaitsForHostRequests
TestNodeHoldAfterATriggeringSendEndsWhereTheSendingCodeYields
TestNodeHostServesTheSDKBarrelPiExports
TestNodeIsIdleStaysBusyThroughTheSynchronousRunAfterATriggeringSendMessage
TestNodeIsolatedCrashAfterRetainedReloadRestarts
TestNodeIsolatedReloadReinvokesFactoryInTheRetainedProcess
TestNodeIsolatedReloadWaitsForCrashRestart
TestNodeJitiCachePersistsWithoutStaleSource
TestNodeLateProviderRegistrationDeclaresItsOperations
TestNodeLauncherSpawnsNodeDirectlyWithLauncherArguments
TestNodeLoadTimeActionsMatchPiLoader
TestNodeLoadTimeCompletionAnswersBeforeRegistration
TestNodeLoadsHighlightLanguagesWithoutHoldingTheEventLoop
TestNodeLoopTurnRunsQueuedImmediatesBeforeLaterFrames
TestNodeMarkdownTransformerDoesNotCacheAcrossMessages
TestNodeModelCallbackCancellationPrecedesResponse
TestNodeModelEventStreamBoundedFIFOAndTransportErrorShape
TestNodeModelRegistryPreservesModelIdentityAndDoesNotFabricateModels
TestNodeModelRegistryRuntimeAnswersAsAModelRuntime
TestNodeModelRegistryStreamsThroughHostRuntime
TestNodeModelRegistryTypedOperations
TestNodeModelRegistryVirtualModels
TestNodeNavigateTreeSendsFlatOptions
TestNodePromptEndWaitIgnoresAFinishedRunsSignal
TestNodeProviderConfigImagesAndClassifiers
TestNodeProviderSocketFrameCopyIsLinear
TestNodeProviderSocketRejectsBadFrameBeforeNextEnvelope
TestNodeRPCPromptEndCallbacksRunBeforeTheNextStep
TestNodeRawGoogleThinkingReachesHost
TestNodeReadyPublishesNativeCompileCache
TestNodeReloadEvaluatesAnEditedTypeModuleJsEntryAgain
TestNodeReloadReinvokesFactoriesInTheRetainedProcessWithPiLoaderRules
TestNodeReloadReinvokesFactoryFromAPathWithControlCharacters
TestNodeReloadRetiresTheOldGenerationBusListeners
TestNodeReloadWaitsForTheOldGenerationToDrainItsHandlers
TestNodeRenderRequestAfterReadyIsAnsweredBeforeTheHighlightRegistration
TestNodeRequestContextSpreadsLikePi
TestNodeRetainedRequestContextNormalAndCancelled
TestNodeRunBeginningRunsTheInputsImmediateBeforeTheFramesReadWithIt
TestNodeRuntimeArchiveMatchesSources
TestNodeRuntimeCompactReportsItsHandlerBlockedAndStaysUnparented
TestNodeRuntimeEntryBindWithReorderedMembersKeepsAnEdit
TestNodeRuntimeEventMessageIdentityAcrossAReplacement
TestNodeRuntimeEventMessageIdentityInOtherEvents
TestNodeRuntimeEventMessageIdentityPaths
TestNodeRuntimeEventMessageIsTheSessionEntryMessage
TestNodeRuntimeExtensionAPI
TestNodeRuntimeFirstBranchReadOfAPersistedSession
TestNodeRuntimeHoldsBackTheDrainReportOfAToolWaitingForItsAbortUntilTheAbortArrives
TestNodeRuntimeKeepsAnEditMadeOutsideMessageEnd
TestNodeRuntimeLoadsHighlightLanguagesAfterStartupSessionStart
TestNodeRuntimeLoadsHighlightLanguagesAtReadyWithoutStartupHandlers
TestNodeRuntimeMessageEndInPlaceEditReachesTheHost
TestNodeRuntimeOwnThinkingRuns
TestNodeRuntimeRPCCommandReportsBlockedOnlyWhileSuspended
TestNodeRuntimeReachesTools
TestNodeRuntimeReadsAnswerTheExtensionsOwnWrites
TestNodeRuntimeReleasesTheMessagesOfAPreviousSession
TestNodeRuntimeReportsAToolAtOnceWhenNoRunIsActive
TestNodeRuntimeReportsAToolThatIgnoresItsAbortOnceTheAbortArrived
TestNodeRuntimeReportsAToolWhoseRequestWasCancelledBeforeTheRunsSignal
TestNodeRuntimeReportsAnIdleLoopOnlyAfterInputEnd
TestNodeRuntimeReportsCommandSuspensionAfterInputEnd
TestNodeRuntimeRunsTheCodemodeMCPSDKExample
TestNodeRuntimeSDKSurfaceAdditions
TestNodeRuntimeSeedsTerminalCapabilitiesBeforeTheme
TestNodeRuntimeSessionReadsAfterAppendDoNotRescanTheLog
TestNodeRuntimeSetLoginSendsCanonicalDefinitionOnce
TestNodeRuntimeStartsWithHostTerminalCapabilities
TestNodeRuntimeStopsShowingAnAppendTheHostRefused
TestNodeRuntimeToolDispatch
TestNodeRuntimeUserBashOperations
TestNodeSessionBeforeCompactRestoresFileOpsSets
TestNodeSessionStartProviderRegistrationIsVisibleToTheRegistry
TestNodeSnapshotClearsPreviousSessionState
TestNodeStateSeedsTerminalCapabilitiesForMarkdown
TestNodeTerminalImageDefersTheWidthModule
TestNodeThemeAppearanceColorsAndStyle
TestNodeThemeModifiersAreChalks
TestNodeTickCallsOfAToolRunAfterItsEndWhenTheyArriveLate
TestNodeTimerCallbackCallsWaitForTheLoopTurn
TestNodeToolExecutionComponentDrawsVeryLargeSelfRenderedRowsPi5b5be2c31
TestNodeToolRenderersRunInTheExtensionProcess
TestNodeToolWithoutStartWindowTakesTheFileMutationQueueAfterAwaiting
TestNodeUICallScheduledByAFinishedHandlerRuns
TestNodeViewBounds
TestNodeViewCarriers
TestNodeViewCoalescedFramesKeepImagesUnsent
TestNodeViewConversationKinds
TestNodeViewFrontendOffSendsNoView
TestNodeViewImagesSendOnce
TestNodeViewKinds
TestNodeViewLinesAnnotations
TestNodeViewOpaqueComponents
TestNodeViewPinnedPrivateFields
TestNodeViewThemeAndListOnHost
TestNodeViewThemeOverride
TestNodeViewThemeTokens
TestNodeViewsSurviveHostValidation
TestPackedNodeCellReportsItsDrainedLoopOnEveryConnection
TestPackedNodeCellStartsWithHostTerminalCapabilities
TestPackedNodeMembersShareTheBaseProvidersIOAnnouncement
TestPackedProviderResponseAndToolPrompts
TestParkedProcessExitRemovesItsLogOnce
TestProcessExitAfterUnchangedReloadsIsReportedOnce
TestRecoveredExtensionTakesItsNewToolRegistration
TestRegisteredProviderConfigAcrossProcessesMatchesPi
TestRegisteredProviderConfigSameProcessMemberSeesUnregister
TestRegisteredProviderConfigXrefLifetime
TestReloadAcrossAPlacementChangeStartsAFreshProcess
TestReloadIsolatesExtensionLoadFailures
TestReloadNodeFactoryDiagnosticMessages
TestReloadOfAKilledNodeCellRefusesItsUnreapedProcess
TestReloadReportsUnresolvedConfigsWithoutFailing
TestReloadReturnsConfiguredOrderForMixedPackedAndIsolatedCells
TestReloadWaitsForReplacedPackedProcesses
TestRestartAdoptsTheNewRegistrationsDeclarations
TestRestartReplacesRegistrationBesideEveryReader
TestRetiredGenerationsWithPendingCallsEndWithTheSession
TestSessionReplacementAfterReloadReusesEveryCachedFactory
TestSessionReplacementHostClaimsTheParkedProcess
TestSessionReplacementKeepsTheCacheForACwdWithControlCharacters
TestSessionReplacementReleasesUnclaimedParkedProcesses
TestSessionReplacementSuccessorLoadsBeforeTheOutgoingHostRetires
TestSessionStartReplyWaitsForTheEditorInstallNotice
TestSharedCellsAdmitASecondHostIntoTheRunningProcess
TestSharedCellsForgetAProcessWhenItsLastHostLeaves
TestSharedCellsNeverShareAQuarantinedCell
TestSharedCellsOutliveTheSpawnersLoadContext
TestSharedCellsStartTheSameCellOnceUnderARace
TestSharedIsolatedNodeLauncherStartsInTheSpawnersGroup
TestSharedNodeCellAbortsOnlyTheEmittingHostsRun
TestSharedNodeCellAdmitsAHostWhoseJoinedProcessExitsBeforeAdmission
TestSharedNodeCellCountersAreInstanceLocal
TestSharedNodeCellCountsPendingToolsPerHost
TestSharedNodeCellCrossesPayloadsToTheRequestersHostFirst
TestSharedNodeCellDrainsOnlyTheClosingHost
TestSharedNodeCellDropsAGroupsStateWhenItsLastRuntimeLeaves
TestSharedNodeCellHoldsRegistryWritesPerHost
TestSharedNodeCellKeepsAGroupsBusWhileAListenerRemains
TestSharedNodeCellKeepsEachHostsEventBusApart
TestSharedNodeCellKeepsOneBeforeExitListenerAcrossSessions
TestSharedNodeCellKeepsServingTheOtherHostAfterOneCloses
TestSharedNodeCellKeepsVirtualWritesPerHost
TestSharedNodeCellNeverCrossesAPayloadToAForeignGroup
TestSharedNodeCellReportsAnIdleLoopOnlyWhenNoOtherHostServes
TestShutdownReapsExtensionProcesses
TestShutdownReleasesReplacedPackedProcessLeases
TestSlowAutocompleteProviderShowsItems
TestSubagentExampleChildLifecycle
TestSubagentExampleModelFacingOutputAndRendering
TestSubagentExampleRuntimeIntegration
TestSubagentExampleStartsTheChildThroughTheHarnessEntry
TestSubagentExampleTaskCwdAgentDiscovery
TestSubagentProjectTrustUpstream
TestSyncAutocompleteNamesTheExtensionWhoseEditorRefused
TestSyncPendingAutocompleteReachesOnlyAnEditorBuiltWithoutAProvider
TestTerminalInputNodeShimEndToEnd
TestTerminalInputNodeSurrogateQualification
TestTerminateProcessesDeliversTheOutputWrittenBeforeIt
TestTerminateProcessesEndsAtTheBoundForAPipeThatStaysOpen
TestTerminateProcessesLeavesTheStderrOfNodeExtensionsInTheirLog
TestTerminateProcessesOfSeveralHostsSharesOneBound
TestTerminateProcessesStopsNodeRuntimes
TestToolCallHandlerThrowIsWordedAsPi
TestToolCallReplyKeepsALoneSurrogateTheHandlerLeftAlone
TestToolExecuteThrowIsWordedAsPi
TestXrefMessageCrossesByNumberToTheReceiversOwnObject
TestRegisterPublishesTheNodeCellOnlyUnderThePigHome  (cellpack)
TestRunnerShortcutsMatchPi  (inproc)
```

---

# CORRECTION (appended 2026-12-07, post-T23) — the "contention timeout" attribution in bucket E is WRONG

> **This section is appended, not merged into the buckets above.** The original buckets are
> left exactly as they were written so the record still shows *what was believed and when it
> changed*. Where this section and the body disagree, **this section supersedes the body.**

## 1. The contention theory is refuted for the `context deadline exceeded` family

Section 6.5 of this report listed the `context deadline exceeded` tests as needing
re-verification "on an idle box" / "a quiet machine", and the surrounding narrative treated
them as load-sensitive. **That attribution is wrong.** These tests are not load-sensitive.

All six tests that this report recorded as failing with `context deadline exceeded` were
re-run on 2026-12-07 at commit `7b5d8f336` (post-T23), targeted with a single `-run`
invocation each, `GOMAXPROCS=2`, on a machine with three other workers running concurrently
and `/tmp` at 5.7 GB free:

```
$ grep -c "context deadline exceeded" t16-contention-spotcheck.log   t16-contention-spotcheck2.log
t16-contention-spotcheck.log:0
t16-contention-spotcheck2.log:0
```

**Zero occurrences.** Not one of the six reproduced the recorded failure mode. Four now fail
in 1.5–1.8 s with deterministic TypeScript-compile diagnostics, and one now **passes**.

## 2. The actual mechanism — the timeout was a symptom of the T23 staging-scope bug

The `context deadline exceeded` was never contention. It was a **downstream symptom of the
single-file staging-scope bug** that T23 (`25c0ce154`) fixed:

1. The pre-T23 builder staged **the whole package root** instead of the standalone `.ts`
   entry's own file.
2. That produced an **oversized build tree** for the ts2go compile.
3. The oversized compile **blew its build deadline**, so the test observed
   `context deadline exceeded`.
4. The timeout therefore **masked the ordinary compile failure that was always there.** The
   test was never going to pass; it was simply dying of a different, louder cause first.

T23 removed the oversized staging. The build now finishes in ~1.5 s and the **true** failure
— a plain TypeScript diagnostic — surfaces immediately.

**The runtime collapse is the tell:** these tests went from **50 s+ timeout panics to 1.5 s**.
A genuinely load-sensitive failure does not become 30× faster and deterministic; a failure
that was blocked behind an oversized build does.

## 3. Section 6.5 of this report is MOOT — do not act on it

> **Section 6.5 said:** "Re-verify on an idle box (buckets E, F): the 5 `context deadline
> exceeded` tests and the ~12 Node-bridge/WSL tests need a quiet machine + node_modules
> present before they can be finally bucketed."

**This advice is wrong and anyone still acting on it should stop.** No quiet machine is
needed. These tests fail deterministically on a *busy* one, with the same diagnostics every
time. The bucket-E "ts2go build timeout / contention" attribution sent work in the wrong
direction: it framed **fixable product bugs** (missing stub exports, unsupported ctx methods,
unresolvable modules, unsupported syntax) as **environmental noise to be excused**.

The half of 6.5 concerning the ~12 Node-bridge/WSL tests is **unaffected** by this
correction — that family really is environmental (bucket F, the WSL `node.exe` interop
root cause documented above) and remains correctly classified.

## 4. Per-test results (all six, verified 2026-12-07 at `7b5d8f336`)

| Test | Recorded cause (this report) | Actual cause at `7b5d8f336` | Was |
|---|---|---|---|
| `TestContextEditReachesTheNextExtensionsHandler` | `context deadline exceeded` (chunk aa) | `TSG1001: object property kind "Spread" is unsupported` — **FAIL 14.86 s** | FAIL |
| `TestHost_Integration_TSFileShim` | `context deadline exceeded` (chunk ab) | `TSG0001` stub missing `buildSessionContext`/`complete` + `TSG1004 typebox` — **FAIL 1.58 s** | FAIL |
| `TestHost_Integration_TSDoomOverlayOptions` | `context deadline exceeded` (chunk ab) | same fixture as TSFileShim — **FAIL 1.51 s** | FAIL |
| `TestHost_Integration_TSCustomOverlay` | `context deadline exceeded` (chunk ab) | same fixture: ~40 TSG diagnostics (`TSG3002` unsupported methods, `TSG1001` Method/Spread, `TSG2001` `new`, `TSG1004` typebox) — **FAIL 1.72 s** | FAIL |
| `TestHost_Integration_TSParameterProperties` | `context deadline exceeded` (chunk ab) | `TSG0001`/`TSG1004` compile diagnostics on `testdata/ts-param-prop.ts` — **FAIL 1.76 s** | FAIL |
| `TestRetiredGenerationsWithPendingCallsEndWithTheSession` | `context deadline exceeded` (chunk ac) | **now PASSES** (2.84 s; subtests `/shared-ok` 1.35 s and `/strict` 1.49 s both pass) | **PASS** |

**Score: 0 of 6 reproduce the contention failure. 4 fail deterministically at compile stage;
1 now passes outright.** The one that now passes (`TestRetiredGenerationsWithPendingCallsEndWith
TheSession`) is the strongest confirmation available: its recorded failure was *purely* the
timeout, with no underlying compile error hiding behind it, so removing the oversized staging
removed the failure entirely.

Note that the four still-failing tests are **not** a contradiction of the correction — they
are the correction's whole point. They were always broken; the timeout was hiding it.

## 5. What this does *not* say

- It does **not** retract bucket F (WSL `node.exe` interop, `ERR_INVALID_FILE_URL_PATH`).
  That root cause is independently verified and stands.
- It does **not** claim every historical timeout was a staging bug. Only the six tests
  recorded with `context deadline exceeded` were re-run, and all six are covered above.
- It does **not** conflate this with the separate tmpfs problem. A real `/tmp` sandbox-leak
  issue was found during this session (pig creates `/tmp/pig-sp-*` per process, does not
  clean up on abnormal exit, and does not honour `TMPDIR`; 20 leaked dirs totalling 4.1 GB
  were removed, taking `/tmp` from 78% to 9%). **That is a genuine defect and is worth
  filing separately, but it is not the cause of these timeouts.** The mechanism here is
  staging-tree size, not disk exhaustion. Keeping the two distinct matters: conflating them
  would have explained away a product bug as a disk symptom instead.

## 6. Provenance

Found by sub10 (T16 corpus validation) on 2026-12-07 while running the T16 corpus and
contention spot-checks at `7b5d8f336`. Surfaced specifically by **re-running under
tmpfs-cleanup conditions** — once 4.1 GB of leaked pig sandboxes were removed and `/tmp`
went from 78% to 9% free, the previously-"load-sensitive" tests ran fast and failed with
ordinary compile diagnostics instead of timing out. The tmpfs cleanup did not fix them; it
removed the last plausible environmental excuse and made the deterministic failure visible.

Evidence logs: `/home/dustin/tmp/t16-contention-spotcheck.log` (first three tests),
`/home/dustin/tmp/t16-contention-spotcheck2.log` (remaining three). Both contain zero
`context deadline exceeded` matches.
