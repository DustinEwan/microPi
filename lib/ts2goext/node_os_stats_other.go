//go:build !linux && !darwin && !windows

package ts2goext

// Fallback implementation of the node:os platform statistics for platforms
// without a dedicated file (T14 batch 1). Values are zero/empty; the host
// surface still exists so generated code compiles everywhere.

import "runtime"

func osUptimeSeconds() float64 { return 0 }

func osLoadavg() [3]float64 { return [3]float64{} }

func osMem() (total, free uint64) { return 0, 0 }

func osReleaseType() (release, typ string) { return "", "" }

func osCpusJSON() string {
	n := runtime.NumCPU()
	if n < 1 {
		n = 1
	}
	models := make([]string, n)
	return nodeCpusJSON(models, nil)
}
