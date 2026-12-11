// Package pisdk is the pi SDK shim surface: a static set of TypeScript shim
// modules that the ts2go builder injects through its moduleAliases config
// (synthesizePiSDKBridge in
// coding/extension/host/subprocess/builder_ts2go_pisdk.go). T6 removed the
// regex-synthesized stub pipeline this replaced, so the shim path is the only
// bridge path.
//
// The shim modules live in ts/ and are embedded here. Every host interaction
// they perform is a call on the __ts2goHost_* ABI implemented by the parent
// package ts2goext; HostDeclarations extracts those declarations into the
// ts2go.json hostDeclarations contract.
//
// See docs/ts2go-pisdk-shim.md for the mapping and the migration plan; the
// remaining ABI work is T13 (extending the surface per
// test/parity/sdk-exports.toml).
package pisdk
