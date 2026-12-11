package subprocess

import (
	"strings"

	"github.com/MichaelKinsy/PiG/internal/coding/pigversion"
)

// The ts2go module versions the generated extension go.mod requires, and the
// input to the extension-binary cache key.
//
// The generated module is an ordinary Go module: it requires the PiG root
// module, the extension SDK module, and the ts2go runtime module at published
// tags, with no replace directives. The versions live here, separate from
// builder_ts2go.go, because automation/ci/modulepins fails any Go source that
// references the release-version constant within a couple of lines of a go.mod
// template line naming the root or SDK module path: the template there must
// not spell a version next to the module path, so the version strings are
// defined apart from the template that formats them.
//
// The ongoing loop for a ts2go change is four steps:
//
//  1. Change ts2go in its own repo (github.com/DustinEwan/ts2go) and test there.
//  2. Tag and push the ts2go change.
//  3. Run `go get github.com/DustinEwan/ts2go@<tag>` here: that is the whole
//     downstream step. The root module's require moves to the tag and the
//     dev-only replace directive is deleted.
//  4. Bump ts2goRuntimeVersion below to the same tag, so the root module and
//     every generated extension module require exactly one ts2go version.
//     TestTs2goModulePinMatchesRepoGoMod in ts2go_module_pin_test.go is the
//     gate that keeps the two in step.
const (
	// ts2goRuntimeVersion is the ts2go module version the generated extension
	// go.mod requires. It must equal the version the root go.mod requires, or
	// the root module and the generated module require two different versions
	// of the same module.
	ts2goRuntimeVersion = "v0.2.0"

	// ts2goPiModuleVersion is the PiG root module version the generated
	// extension go.mod requires. The generated module imports lib/ts2goext,
	// which lives in the root module, so it must require the root module at
	// the release version.
	ts2goPiModuleVersion = "v" + pigversion.PigVersion

	// ts2goSDKVersion is the extension SDK module version the generated
	// extension go.mod requires. It tracks the release version like the root
	// module require; it is not a hardcoded literal because internal/testenv
	// exists precisely because between releases the root go.mod can require
	// the SDK at a pseudo-version that diverges from the release version.
	ts2goSDKVersion = "v" + pigversion.PigVersion
)

// ts2goRequireVersions returns the module versions the generated extension
// go.mod requires, joined with NUL, as the input to the extension-binary cache
// key. The key must move when any of these versions moves, or a ts2go bump
// leaves every cached extension binary pinned to the runtime it was first
// built with.
func ts2goRequireVersions() string {
	return strings.Join([]string{
		ts2goRuntimeVersion,
		ts2goPiModuleVersion,
		ts2goSDKVersion,
	}, "\x00")
}

// ts2goShimDigest is the package-level seam for the version fold in the
// extension-binary cache key (hashWithTs2goShims in builder.go). Tests swap
// the variable to prove the key moves when the versions move.
var ts2goShimDigest = func() string { return ts2goRequireVersions() }
