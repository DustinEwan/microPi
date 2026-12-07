package testenv

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// sweepDisableEnv turns the stale-root sweep off. The sweep only removes a root whose name names
// a pid the machine no longer knows about, so it should never touch a live run, but it does
// delete directories, and a run that loses a fixture it was sharing has a much worse day than a
// run that reclaimed a few hundred megabytes. Setting this to anything non-empty disables it.
const sweepDisableEnv = "PIG_TEST_TEMP_ROOT_NO_SWEEP"

var sweepOnce sync.Once

// ownerSeparator divides the owning pid from the random suffix MkdirTemp generates.
const ownerSeparator = "-"

// ownerPrefix returns the pattern MkdirShortTemp creates a root with: the caller's prefix, then
// the pid of the process making it, then the random suffix MkdirTemp appends.
//
// The pid goes in the name rather than in a marker file because callers are entitled to an empty
// directory - EmptyPath points PATH at a ShortTempDir and asserts it has no entries - so a root
// may not carry anything of our own. It also makes a leak readable by eye: `ls /tmp/pig-sp-*`
// shows which run left each one behind.
func ownerPrefix(prefix string) string {
	return prefix + strconv.Itoa(os.Getpid()) + ownerSeparator
}

// rootOwnerPid reads the pid encoded in a root's name. It reports false for a root this change
// did not make - one whose name has no pid segment - because such a root cannot be shown to be
// abandoned and must be left alone.
func rootOwnerPid(prefix, name string) (int, bool) {
	if !strings.HasPrefix(name, prefix) {
		return 0, false
	}
	rest := name[len(prefix):]
	cut := strings.Index(rest, ownerSeparator)
	if cut <= 0 {
		return 0, false
	}
	pid, err := strconv.Atoi(rest[:cut])
	if err != nil {
		return 0, false
	}
	return pid, true
}

// sweepStaleShortRoots removes the sibling roots a killed test binary left behind.
//
// MkdirShortTemp makes a root that only its own TestMain removes, after m.Run returns. Every
// early-exit path in a TestMain removes it too, but a test binary that is killed - `go test
// -timeout` panics and kills it, and so does SIGKILL - never reaches that code, and the root
// stays with whatever the tests wrote into it. Those runs are hundreds of megabytes each and
// they accumulate, which fills a small /tmp and makes the next run fail for a reason that has
// nothing to do with it.
//
// The sweep is liveness-based rather than age-based on purpose. An age threshold would delete a
// concurrent run's live root whenever that run simply started a while ago, which is the one
// mistake that turns a cleanup into data loss. A pid that is still alive is never touched,
// however old the directory is; only a root whose name names a pid the machine no longer knows
// about is removed. A root with no pid segment is left alone for the same reason.
func sweepStaleShortRoots(base, prefix string) {
	if os.Getenv(sweepDisableEnv) != "" {
		return
	}
	entries, err := os.ReadDir(base)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() {
			continue
		}
		pid, ok := rootOwnerPid(prefix, name)
		if !ok || processIsLive(pid) {
			continue
		}
		root := filepath.Join(base, name)
		if err := os.RemoveAll(root); err != nil {
			continue
		}
		// Say what went, so a run that notices a fixture is missing has somewhere to look.
		fmt.Fprintf(os.Stderr, "testenv: removed stale test root %s left by pid %d\n", root, pid)
	}
}

// sweepStaleShortRootsOnce runs the sweep at most once per process. ShortTempDir routes every
// call through MkdirShortTemp, so without this the sweep would rescan the base directory for
// every test in the binary.
func sweepStaleShortRootsOnce(base, prefix string) {
	sweepOnce.Do(func() { sweepStaleShortRoots(base, prefix) })
}

// resetSweepOnce lets a test drive MkdirShortTemp's sweep path more than once in one binary.
func resetSweepOnce() { sweepOnce = sync.Once{} }
