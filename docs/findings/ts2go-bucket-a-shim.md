# T32 bucket-A shim: __ts2goHost_* host-method bridges

Status: landed on `work/ts2go-normal-path`. Fixes TSG3002 "host method
unsupported" for the non-theme pi API surface.

## Files changed
- `coding/extension/host/subprocess/builder_ts2go_pi.go` — piAPIShim prelude:
  ambient `declare function __ts2goHost_*` lines + shim methods on the
  SessionManager / UI / ModelRegistry / Context / Pi classes.
- `lib/ts2goext/pi_host_methods.go` — NEW: the Go bridge targets
  (`ErrUnsupportedMethod`, `Unsupported`, and the real SDK bridges).
- `coding/extension/host/subprocess/builder_ts2go_pi_test.go` —
  `TestTs2goBridgeHostMethodBridges`.

## Real bridges (SDK mapping unambiguous)
Each shim method lowers to `__ts2goHost_<name>` → `ts2goext.<Name>`.

UI: setStatus (undefined→ClearStatus), setEditorText, setTitle,
setHiddenThinkingLabel, setWorkingVisible, setWorkingMessage,
setWorkingIndicator, setTheme.
Context: isIdle, shutdown, getContextUsage.
SessionManager: getBranch, getSessionFile.
Pi: setThinkingLevel, getThinkingLevel, setLabel, getFlag, getAllTools,
getActiveTools, getCommands, appendEntry, setActiveTools, setModel.
ModelRegistry: complete, hasConfiguredAuth.

Complex args/returns cross the boundary as JSON (`JSON.stringify` in the
shim, `json.Unmarshal`/`json.Marshal` in Go); `getContextUsage`/`getFlag`
return `""` sentinel → `undefined` in the shim.

## Typed-error bridges (host capability not wired; fail loudly, name the method)
These resolve TSG3002 but call `__ts2goHost_unsupported("<name>")`, which
throws a JS Error (`tsgo.Throw(tsgo.Error(...))`) naming the method — handled
by the runtime's throw machinery, never a silent no-op. Tracked follow-ups to
become real bridges:
- UI: setFooter, setHeader, setEditorComponent, addAutocompleteProvider,
  editor, input
- Pi: registerFlag, registerShortcut, registerMessageRenderer,
  registerEntryRenderer

## Still TSG3002 (not bridged this pass)
- `ctx.sessionManager.getLeafEntry` — no SDK equivalent (only GetLeafID).
- `ctx.modelRegistry.findOfType` / `classify` — signature unclear.
- `pi.registerVirtualModel` — signature unclear.
- theme.fg / theme.bold / theme.bg (~188 sites) — deferred; e00e4aa7e already
  rewrote theme.fg. Awaiting root's fresh 70-extension corpus run before
  touching theme.

## Verification
- `go build ./lib/ts2goext/` clean.
- `go test ./lib/ts2goext/ -count=1` ok.
- `go test ./coding/extension/host/subprocess/ -run
  "TestTs2goBridgeHostMethodBridges|TestTs2goBridgeShimMethodCallsDeclaredHostFunction"
  -count=1` ok (staged shim contains the methods; hostDeclarations extraction
  picks up every new `__ts2goHost_*`).

## Risk
- Typed-error methods throw a JS Error at runtime if an extension calls them
  (loud, names the method). Theme scoping pending root's corpus run.