//go:build windows

package testenv

// processIsLive reports whether pid names a live process. Windows has no signal-0 probe, so
// this reports every pid as live: the stale-root sweep then removes nothing on Windows rather
// than risk deleting a directory a concurrent test binary is using. The leak it leaves is the
// pre-existing behaviour; the risk of a wrong deletion is not worth closing it.
func processIsLive(int) bool { return true }
