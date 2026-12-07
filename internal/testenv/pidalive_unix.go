//go:build !windows

package testenv

import "syscall"

// processIsLive reports whether pid names a process this machine still knows about.
//
// Signal 0 performs the usual error checks without delivering a signal: ESRCH means no such
// process, and EPERM means the process exists but belongs to another user, which still counts
// as live. Anything else is reported as live, because a false "dead" makes the stale-root sweep
// delete a directory somebody is using and a false "alive" only leaves one behind.
func processIsLive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	if err == nil {
		return true
	}
	if errno, ok := err.(syscall.Errno); ok && errno == syscall.EPERM {
		return true
	}
	return false
}
