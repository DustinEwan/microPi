package subprocess

import (
	"os"
	"path/filepath"
	"testing"
)

// writeTs2goStagingFile writes a file under dir, creating parents.
func writeTs2goStagingFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// symlinkTs2goDir creates a symlink to dir, skipping the test when the
// platform denies symlink creation (Windows without developer mode).
func symlinkTs2goDir(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable on this platform: %v", err)
	}
}

// copyDirContents must follow symlinked directories: DirEntry.IsDir() is
// Lstat-based and reports false for a symlink-to-dir, which sent the copy
// down the file branch and failed with "is a directory". npm and pnpm
// layouts are full of such links, so every build that stages a tree with
// them failed (the 15 symlink failures).
func TestCopyDirContentsFollowsSymlinkedDirectories(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	writeTs2goStagingFile(t, filepath.Join(src, "real", "a.txt"), "a")
	writeTs2goStagingFile(t, filepath.Join(src, "real", "nested", "b.txt"), "b")
	symlinkTs2goDir(t, filepath.Join(src, "real"), filepath.Join(src, "linked"))

	if err := copyDirContents(src, dst, nil); err != nil {
		t.Fatalf("copyDirContents over symlinked dir: %v", err)
	}
	for rel, want := range map[string]string{
		"real/a.txt":          "a",
		"real/nested/b.txt":   "b",
		"linked/a.txt":        "a",
		"linked/nested/b.txt": "b",
	} {
		data, err := os.ReadFile(filepath.Join(dst, filepath.FromSlash(rel)))
		if err != nil {
			t.Errorf("staged %s: %v", rel, err)
			continue
		}
		if string(data) != want {
			t.Errorf("staged %s = %q, want %q", rel, data, want)
		}
	}
}

func TestCopyDirContentsSymlinkLoopTerminates(t *testing.T) {
	// A symlink whose target is an ancestor directory is a cycle. The copy
	// must terminate instead of exhausting the stack.
	src := t.TempDir()
	dst := t.TempDir()
	writeTs2goStagingFile(t, filepath.Join(src, "pkg", "file.txt"), "x")
	symlinkTs2goDir(t, src, filepath.Join(src, "pkg", "loop"))

	if err := copyDirContents(src, dst, nil); err != nil {
		t.Fatalf("copyDirContents over symlink loop: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(dst, "pkg", "file.txt")); err != nil || string(data) != "x" {
		t.Errorf("pkg/file.txt = %q, %v; want %q", data, err, "x")
	}
}

// The ts2go compiler resolves bare specifiers by walking node_modules in the
// staged tree. A single-file entry stages only its own file, so the package's
// node_modules must be materialized into workDir or every bare import fails
// with TSG1004/TSG0001.
func TestTs2goMaterializeNodeModulesCopiesPackageDeps(t *testing.T) {
	pkg := t.TempDir()
	writeTs2goStagingFile(t, filepath.Join(pkg, "package.json"), `{"name":"pkg"}`)
	writeTs2goStagingFile(t, filepath.Join(pkg, "node_modules", "some-bare-dep", "package.json"), `{"name":"some-bare-dep","main":"index.js"}`)
	writeTs2goStagingFile(t, filepath.Join(pkg, "node_modules", "some-bare-dep", "index.js"), "module.exports = {}\n")

	// A single-file extension entry inside the package stages alone.
	entry := filepath.Join(pkg, "ext.ts")
	writeTs2goStagingFile(t, entry, "export default function factory() {}\n")

	workDir := t.TempDir()
	if err := stageTs2goSource(entry, workDir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(workDir, "node_modules")); !os.IsNotExist(err) {
		t.Fatalf("source staging unexpectedly carried node_modules: %v", err)
	}
	if err := ts2goMaterializeNodeModules(findPackageRoot(entry), workDir); err != nil {
		t.Fatalf("ts2goMaterializeNodeModules: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(workDir, "node_modules", "some-bare-dep", "index.js"))
	if err != nil {
		t.Fatalf("staged dep missing: %v", err)
	}
	if string(data) != "module.exports = {}\n" {
		t.Errorf("staged dep content = %q", data)
	}
}

// A directory entry whose staged tree already contains node_modules keeps it;
// materialization must not overwrite or duplicate the staged copy.
func TestTs2goMaterializeNodeModulesKeepsAlreadyStaged(t *testing.T) {
	pkg := t.TempDir()
	writeTs2goStagingFile(t, filepath.Join(pkg, "package.json"), `{"name":"pkg"}`)
	writeTs2goStagingFile(t, filepath.Join(pkg, "node_modules", "from-pkg", "index.js"), "pkg")

	workDir := t.TempDir()
	writeTs2goStagingFile(t, filepath.Join(workDir, "node_modules", "marker.txt"), "staged")

	if err := ts2goMaterializeNodeModules(pkg, workDir); err != nil {
		t.Fatalf("ts2goMaterializeNodeModules: %v", err)
	}
	if _, err := os.Stat(filepath.Join(workDir, "node_modules", "marker.txt")); err != nil {
		t.Errorf("already-staged node_modules was clobbered: %v", err)
	}
	if _, err := os.Stat(filepath.Join(workDir, "node_modules", "from-pkg")); !os.IsNotExist(err) {
		t.Errorf("package node_modules merged over the staged tree: %v", err)
	}
}

func TestTs2goMaterializeNodeModulesAbsentIsNoop(t *testing.T) {
	pkg := t.TempDir()
	writeTs2goStagingFile(t, filepath.Join(pkg, "package.json"), `{"name":"pkg"}`)
	workDir := t.TempDir()
	if err := ts2goMaterializeNodeModules(pkg, workDir); err != nil {
		t.Fatalf("ts2goMaterializeNodeModules without deps: %v", err)
	}
	if _, err := os.Stat(filepath.Join(workDir, "node_modules")); !os.IsNotExist(err) {
		t.Fatalf("node_modules materialized from nothing: %v", err)
	}
}

// pnpm-style layouts link each dependency into a store directory; the copy
// must materialize the linked content so the compiler sees real files.
func TestTs2goMaterializeNodeModulesFollowsSymlinkedDeps(t *testing.T) {
	pkg := t.TempDir()
	writeTs2goStagingFile(t, filepath.Join(pkg, "package.json"), `{"name":"pkg"}`)
	writeTs2goStagingFile(t, filepath.Join(pkg, ".pnpm", "dep@1.0.0", "node_modules", "dep", "index.js"), "module.exports = 1\n")
	if err := os.MkdirAll(filepath.Join(pkg, "node_modules"), 0o755); err != nil {
		t.Fatal(err)
	}
	symlinkTs2goDir(t,
		filepath.Join(pkg, ".pnpm", "dep@1.0.0", "node_modules", "dep"),
		filepath.Join(pkg, "node_modules", "dep"))

	workDir := t.TempDir()
	if err := ts2goMaterializeNodeModules(pkg, workDir); err != nil {
		t.Fatalf("ts2goMaterializeNodeModules: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(workDir, "node_modules", "dep", "index.js"))
	if err != nil {
		t.Fatalf("symlinked dep not materialized: %v", err)
	}
	if string(data) != "module.exports = 1\n" {
		t.Errorf("symlinked dep content = %q", data)
	}
}
