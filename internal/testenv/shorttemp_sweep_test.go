package testenv

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
)

// deadPid starts a process, waits for it to exit, and returns its pid. The pid is dead by the
// time it comes back, which is what a test binary killed by `go test -timeout` leaves behind.
func deadPid(t *testing.T) int {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("wait for the probe process: %v", err)
	}
	return cmd.Process.Pid
}

// makeRoot makes a sibling root whose name carries pid, the shape MkdirShortTemp produces.
// marked=false makes a root in the shape an older build produced, which carries no pid.
func makeRoot(t *testing.T, base, prefix string, pid int, marked bool) string {
	t.Helper()
	pattern := prefix
	if marked {
		// Spelled out rather than via ownerPrefix, which stamps the calling process's own pid.
		pattern = prefix + strconv.Itoa(pid) + ownerSeparator
	}
	root, err := os.MkdirTemp(base, pattern)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	return root
}

// A root whose marker names a pid the machine no longer knows about was abandoned by a test
// binary that was killed before its TestMain could remove it. The sweep takes it.
func TestSweepStaleShortRootsRemovesDeadOwner(t *testing.T) {
	base := t.TempDir()
	stale := makeRoot(t, base, "pig-sp-", deadPid(t), true)
	keep := makeRoot(t, base, "pig-sp-", os.Getpid(), true)

	sweepStaleShortRoots(base, "pig-sp-")

	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("a root marked with a dead pid survived the sweep (stat err = %v)", err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Errorf("the root marked with the live pid was removed: %v", err)
	}
}

// The sweep is liveness-based rather than age-based on purpose: a concurrent run that simply
// started a while ago is still a live run, and deleting it would turn a cleanup into data loss.
func TestSweepStaleShortRootsKeepsLiveOwner(t *testing.T) {
	base := t.TempDir()
	live := makeRoot(t, base, "pig-sp-", os.Getpid(), true)

	sweepStaleShortRoots(base, "pig-sp-")

	if _, err := os.Stat(live); err != nil {
		t.Errorf("a root marked with the live pid (%d) was removed: %v", os.Getpid(), err)
	}
}

// A root with no marker cannot be shown to be abandoned - it may be mid-creation, or made by a
// build that predates the marker - so the sweep leaves it alone rather than guess.
func TestSweepStaleShortRootsKeepsUnmarkedRoot(t *testing.T) {
	base := t.TempDir()
	unmarked := makeRoot(t, base, "pig-sp-", 0, false)

	sweepStaleShortRoots(base, "pig-sp-")

	if _, err := os.Stat(unmarked); err != nil {
		t.Errorf("an unmarked root was removed: %v", err)
	}
}

// The sweep is scoped to the prefix it was given: a sibling directory belonging to something
// else in the base directory is not this package's to remove.
func TestSweepStaleShortRootsIgnoresOtherPrefixes(t *testing.T) {
	base := t.TempDir()
	other := makeRoot(t, base, "pig-other-", deadPid(t), true)

	sweepStaleShortRoots(base, "pig-sp-")

	if _, err := os.Stat(other); err != nil {
		t.Errorf("a root with a different prefix was removed: %v", err)
	}
}

// PIG_TEST_TEMP_ROOT_NO_SWEEP turns the sweep off, so a run that would rather keep its
// directories than reclaim disk can say so.
func TestSweepStaleShortRootsHonoursDisable(t *testing.T) {
	base := t.TempDir()
	stale := makeRoot(t, base, "pig-sp-", deadPid(t), true)
	t.Setenv(sweepDisableEnv, "1")

	sweepStaleShortRoots(base, "pig-sp-")

	if _, err := os.Stat(stale); err != nil {
		t.Errorf("the sweep ran with %s set and removed %q: %v", sweepDisableEnv, stale, err)
	}
}

// MkdirShortTemp encodes the creating pid in the root's name, which is what lets a later run
// tell an abandoned root from one a concurrent run is using. The root itself stays empty,
// because callers such as EmptyPath point a directory at it and assert it has no entries.
func TestMkdirShortTempEncodesItsPidInTheName(t *testing.T) {
	t.Setenv(tempRootEnv, t.TempDir())
	root, err := MkdirShortTemp("pig-marked-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	pid, ok := rootOwnerPid("pig-marked-", filepath.Base(root))
	if !ok {
		t.Fatalf("MkdirShortTemp made %q, which carries no pid segment", root)
	}
	if pid != os.Getpid() {
		t.Errorf("name pid = %d, want the creating process %d", pid, os.Getpid())
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Errorf("MkdirShortTemp left %d entries in its own root, want an empty directory", len(entries))
	}
}

// The end-to-end shape of the leak: a test binary that is killed never reaches the RemoveAll at
// the end of its TestMain, so its root stays on disk holding whatever the tests wrote into it.
// This drives that for real - a child process makes a root and SIGKILLs itself, which no exit
// handler can catch - and then checks a later run clears it.
//
// It is a true gate: with sweepStaleShortRoots removed from MkdirShortTemp the killed child's
// root survives and this fails.
func TestKilledRunRootIsSweptByTheNextRun(t *testing.T) {
	if os.Getenv("PIG_TEST_KILLED_CHILD") == "1" {
		base := os.Getenv("PIG_TEST_KILLED_CHILD_BASE")
		root, err := MkdirShortTemp("pig-sp-")
		if err != nil {
			os.Exit(2)
		}
		// Stand in for the hundreds of megabytes a real killed run leaves behind.
		if err := os.WriteFile(filepath.Join(root, "payload"), []byte("leaked"), 0o600); err != nil {
			os.Exit(2)
		}
		_ = os.WriteFile(filepath.Join(base, "child-root-path"), []byte(root), 0o600)
		// SIGKILL: the TestMain cleanup never runs, which is the whole point.
		_ = syscall.Kill(os.Getpid(), syscall.SIGKILL)
		return
	}

	base := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestKilledRunRootIsSweptByTheNextRun$")
	// PIG_TEST_TEMP_ROOT, not TMPDIR: MkdirShortTemp deliberately keeps its roots in /tmp so
	// the temp path depth is the same on every machine, so this is the only way to point the
	// child's root somewhere the test can see and clean up.
	cmd.Env = append(os.Environ(),
		"PIG_TEST_KILLED_CHILD=1",
		"PIG_TEST_KILLED_CHILD_BASE="+base,
		tempRootEnv+"="+base,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		// A SIGKILLed child is expected; anything else is a broken harness.
		if _, ok := err.(*exec.ExitError); !ok {
			t.Fatalf("run the killed child: %v\n%s", err, out)
		}
	}

	raw, err := os.ReadFile(filepath.Join(base, "child-root-path"))
	if err != nil {
		t.Skipf("the child did not get as far as making a root: %v", err)
	}
	killed := string(raw)
	if _, err := os.Stat(killed); err != nil {
		t.Skipf("the child's root is already gone: %v", err)
	}

	// Drive the real entry point rather than the sweep directly, so this gates the wiring in
	// MkdirShortTemp as well as the sweep itself.
	resetSweepOnce()
	t.Setenv(tempRootEnv, base)
	if _, err := MkdirShortTemp("pig-sp-"); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(killed); !os.IsNotExist(err) {
		t.Errorf("the root a SIGKILLed test binary left at %q survived the next run (stat err = %v)", killed, err)
	}
}
