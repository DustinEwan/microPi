package subprocess

import (
	"os"
	"path/filepath"
	"sync"
)

var (
	ts2goPackOnce sync.Once
	ts2goPackVal  *ts2goPack
	ts2goPackErr  error
)

func ts2goToolchain() *ts2goPack {
	ts2goPackOnce.Do(func() {
		ts2goPackVal, ts2goPackErr = openTs2goPack(toolchainArchiveFS())
	})
	return ts2goPackVal
}

// embeddedTs2goToolchain materializes the compiler, its pinned Node runtime and
// TypeScript bridge into a content-addressed cache directory. The compiler
// locates its assets through TS2GO_ROOT and TS2GO_NODE, so no source checkout
// or globally installed toolchain is needed.
func embeddedTs2goToolchain(cacheRoot string) (string, error) {
	pack := ts2goToolchain()
	if pack == nil {
		return "", ts2goPackErr
	}
	// The cache directory is named by the digest of the TOOLCHAIN archive
	// itself (pack.digest, computed in openTs2goPack), not of any other
	// artifact: a Go source or modules bump must not rename this directory.
	root := filepath.Join(cacheRoot, "ts2go-toolchain-"+pack.digest)
	compiler, _, _, err := materializePack(pack, root)
	if err != nil {
		return "", err
	}
	return compiler, nil
}

func nodeToolchainEnv(node, checkout string) []string {
	env := os.Environ()
	return append(env,
		"TS2GO_ROOT="+checkout,
		"TS2GO_TSAPI="+checkout,
		"TS2GO_NODE="+node,
	)
}

func ts2goCompilerEnvironment(binary string) []string {
	if filepath.Dir(binary) == "." {
		return os.Environ()
	}
	return nodeToolchainEnv(filepath.Join(filepath.Dir(binary), "node"), filepath.Join(filepath.Dir(binary), "root"))
}
