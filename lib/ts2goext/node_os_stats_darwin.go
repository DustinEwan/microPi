//go:build darwin

package ts2goext

// Darwin implementation of the node:os platform statistics (T14 batch 1).
// Uses golang.org/x/sys/unix sysctl helpers; freemem reports the free page
// count scaled by the page size (vm.stats.vm.v_free_count).

import (
	"encoding/binary"
	"math"
	"runtime"
	"time"

	"golang.org/x/sys/unix"
)

func osUptimeSeconds() float64 {
	tv, err := unix.SysctlTimeval("kern.boottime")
	if err != nil {
		return 0
	}
	boot := time.Unix(tv.Sec, int64(tv.Usec)*1000)
	return time.Since(boot).Seconds()
}

func osLoadavg() [3]float64 {
	var out [3]float64
	raw, err := unix.SysctlRaw("vm.loadavg")
	if err != nil {
		return out
	}
	for i := 0; i < 3 && (i+1)*8 <= len(raw); i++ {
		out[i] = math.Float64frombits(binary.LittleEndian.Uint64(raw[i*8 : (i+1)*8]))
	}
	return out
}

func osMem() (total, free uint64) {
	total, _ = unix.SysctlUint64("hw.memsize")
	if freePages, err := unix.SysctlUint64("vm.stats.vm.v_free_count"); err == nil {
		free = freePages * uint64(unix.Getpagesize())
	}
	return total, free
}

func osReleaseType() (release, typ string) {
	var u unix.Utsname
	if err := unix.Uname(&u); err != nil {
		return "", ""
	}
	return utsnameBytes(u.Release[:]), utsnameBytes(u.Sysname[:])
}

func utsnameBytes(raw []byte) string {
	for i, c := range raw {
		if c == 0 {
			return string(raw[:i])
		}
	}
	return string(raw)
}

// osCpusJSON mirrors Node's os.cpus() entry shape. Darwin does not expose
// per-CPU tick counts without Mach host statistics, so times are zeroed and
// speed unknown; the model name comes from sysctl.
func osCpusJSON() string {
	model := ""
	if s, err := unix.Sysctl("machdep.cpu.brand_string"); err == nil {
		model = s
	}
	n := runtime.NumCPU()
	if n < 1 {
		n = 1
	}
	models := make([]string, n)
	for i := range models {
		models[i] = model
	}
	return nodeCpusJSON(models, nil)
}
