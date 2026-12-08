# T6 findings: ts2go node_modules staging/materialization

Branch: `work/ts2go-normal-path`. File owned: `coding/extension/host/subprocess/builder_ts2go.go`.

## Established fact (sub8's experiment, do not re-litigate)

The ts2go compiler DOES walk `node_modules` for bare specifiers in the staged
source tree. With `node_modules/some-bare-dep` present in the staged tree,
`buildTs2go` SUCCEEDED; the dep-absent control failed TSG1004+TSG0001.

CAUTION: the TSG1004 message ("not a relative local module or configured
module alias") never mentions node_modules and UNDER-DESCRIBES the real
behavior. It is not evidence that node_modules is ignored.

## What changed

1. **node_modules materialization** (`buildTs2go` + new
   `ts2goMaterializeNodeModules`): after `stageTs2goSource`, the builder copies
   `<packageRoot>/node_modules` into `workDir/node_modules` when the staged
   tree does not already carry one. `packageRoot` is `findPackageRoot(srcDir)`.
   - Directory entries whose staged tree includes node_modules: unchanged
     (materialization is a no-op when `workDir/node_modules` exists).
   - Single-file entries (.ts/.mjs/.cjs stage only the entry file) and
     source-mapped directories (stage a subdirectory of the package): these
     previously staged WITHOUT node_modules, so every bare import failed.
     Now the package's own node_modules is materialized.
   - Packages without dependencies stage nothing (no-op).

2. **Symlink bug fix in `copyDirContents`**: `DirEntry.IsDir()` is Lstat-based
   and returns false for a symlink-to-dir, so the copy fell into the file
   branch and `os.ReadFile` failed with "is a directory" (the 15 failures).
   `copyDirContents` now delegates to `copyDirContentsGuarded`, which uses
   `os.Stat` (follows symlinks) to choose the branch, so symlinked directories
   (npm/pnpm layouts) copy as real trees. A recursion-path ancestor set of
   symlink-resolved directory paths terminates symlink loops instead of
   exhausting the stack; two links to the same target on different branches
   still copy independently.

Note: `piSourceFiles` (bridge synthesis) already skips `node_modules`, so
materializing it does not feed dependency sources into the Pi API bridge.

## Tests

New file `coding/extension/host/subprocess/builder_ts2go_staging_test.go`:

- `TestCopyDirContentsFollowsSymlinkedDirectories` (the 15-failure bug)
- `TestCopyDirContentsSymlinkLoopTerminates`
- `TestTs2goMaterializeNodeModulesCopiesPackageDeps` (single-file entry path)
- `TestTs2goMaterializeNodeModulesKeepsAlreadyStaged`
- `TestTs2goMaterializeNodeModulesAbsentIsNoop`
- `TestTs2goMaterializeNodeModulesFollowsSymlinkedDeps` (pnpm-style links)

Evidence (GOMAXPROCS=2, targeted runs only, never full-tree):

- `go test ./coding/extension/host/subprocess/ -run 'TestCopyDirContents|TestTs2goMaterialize' -count=1`
  -> all 6 PASS.
- `go test ./coding/extension/host/subprocess/ -run 'Ts2go|TS2go|ts2go|Builder|Stage|CopyDir|Synthesize|PiAPI' -count=1`
  -> ok (10.2s), no regressions in the ts2go/builder set.
- `gofmt -l` clean on both files; `go vet ./coding/extension/host/subprocess/` clean.
- golangci-lint not installed in this environment; not run.

## Remaining risks

- Copying node_modules is a full recursive copy per build. Large dependency
  trees (hundreds of MB) make staging slow. A symlinked `workDir/node_modules`
  would be cheaper but is unverified against the ts2go compiler's walk; the
  experiment that unblocked T6 used a real directory, so copy is the safe
  default. Optimize only with measured need.
- Broken symlinks inside node_modules fail the staging copy with an explicit
  error (previously they failed too, differently). Deliberate: silent skips
  would hide resolution failures as TSG1004 later.
- `findPackageRoot` walks up to the filesystem root when no package.json
  exists; the `os.Stat` guard makes that a no-op, but an extension installed
  without its package root would not get its dependencies staged.