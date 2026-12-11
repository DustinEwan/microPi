// Package pisdk is the scaffold for the pi SDK shim module: a static set of
// TypeScript shim modules that ts2go injects through its moduleAliases config
// instead of the regex-synthesized stub modules produced today by
// synthesizePiAPIBridge in coding/extension/host/subprocess/builder_ts2go_pi.go.
//
// The shim modules live in ts/ and are embedded here. Every host interaction
// they perform is a call on the __ts2goHost_* ABI implemented by the parent
// package ts2goext; HostDeclarations extracts those declarations into the
// ts2go.json hostDeclarations contract.
//
// This package is scaffold only: nothing imports it yet. Wiring lands with
// the full T12 after T5/T15; see docs/ts2go-pisdk-shim.md for the mapping,
// the wiring plan, and the migration steps for T15 (deleting the regex
// passes) and T13 (extending the ABI surface per test/parity/sdk-exports.toml).
package pisdk
