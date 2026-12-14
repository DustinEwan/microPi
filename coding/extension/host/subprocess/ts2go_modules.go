package subprocess

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// ts2goModulesFS carries the Go modules a generated ts2go extension imports
// (the PiG bridge and the SDK). Extracting them makes a binary-only upi able
// to build extensions with no source checkout; ts2go itself is not packaged
// here and is resolved from the module cache/proxy as an ordinary tagged
// dependency.
//
//go:embed ts2go_modules.zip
var ts2goModulesFS embed.FS

var ts2goModulesArchive = func() []byte {
	data, err := ts2goModulesFS.ReadFile("ts2go_modules.zip")
	if err != nil {
		panic(err)
	}
	return data
}()

// ts2goModulesDigest is the SHA-256 (hex) of the embedded ts2go modules
// archive. Generated extensions compile against the pig bridge and SDK
// sources extracted from this archive, so the archive is part of the
// extension-binary cache key: a zip change invalidates cached binaries
// instead of serving a stale one. ts2go itself is not packaged; it is a
// tagged module dependency. Computed once from the embedded bytes
// (deterministic, cheap); a var so tests can prove the cache key responds to
// an archive change.
var ts2goModulesDigest = func() string {
	sum := sha256.Sum256(ts2goModulesArchive)
	return hex.EncodeToString(sum[:])
}()

// ts2goModuleRoots extracts the embedded modules into cacheRoot and returns
// the roots of the pig and SDK modules in that order. The directory is
// content-addressed, so a binary built from different sources never reuses a
// stale extraction.
func ts2goModuleRoots(cacheRoot string) (pig, sdk string, err error) {
	sum := sha256.Sum256(ts2goModulesArchive)
	root := filepath.Join(cacheRoot, "ts2go-modules-"+hex.EncodeToString(sum[:8]))

	zr, err := zip.NewReader(bytes.NewReader(ts2goModulesArchive), int64(len(ts2goModulesArchive)))
	if err != nil {
		return "", "", fmt.Errorf("open embedded ts2go modules: %w", err)
	}
	for _, file := range zr.File {
		target := filepath.Join(root, filepath.FromSlash(file.Name))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return "", "", err
		}
		r, err := file.Open()
		if err != nil {
			return "", "", err
		}
		w, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
		if err != nil {
			_ = r.Close()
			return "", "", err
		}
		_, copyErr := io.Copy(w, r)
		closeErr := w.Close()
		_ = r.Close()
		if copyErr != nil {
			return "", "", copyErr
		}
		if closeErr != nil {
			return "", "", closeErr
		}
	}
	return filepath.Join(root, "pig"), filepath.Join(root, "sdk"), nil
}
