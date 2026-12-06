package subprocess

import (
    "io/fs"
    "testing"
)

func TestDebugToolchainPack(t *testing.T) {
    pack, err := openTs2goPack(ts2goToolchainFS)
    if err != nil { t.Fatal(err) }
    entries, err := fs.ReadDir(pack, ".")
    if err != nil { t.Fatal(err) }
    for _, e := range entries { t.Logf("entry %q dir=%v", e.Name(), e.IsDir()) }
}
