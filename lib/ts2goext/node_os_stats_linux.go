//go:build linux

package ts2goext

// Linux implementation of the node:os platform statistics (T14 batch 1).
// Everything is read from /proc, which is present on Linux and WSL.

import (
	"os"
	"strconv"
	"strings"
	"syscall"
)

func osUptimeSeconds() float64 {
	data, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(data))
	if len(fields) == 0 {
		return 0
	}
	v, _ := strconv.ParseFloat(fields[0], 64)
	return v
}

func osLoadavg() [3]float64 {
	var out [3]float64
	data, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return out
	}
	fields := strings.Fields(string(data))
	for i := 0; i < 3 && i < len(fields); i++ {
		out[i], _ = strconv.ParseFloat(fields[i], 64)
	}
	return out
}

func osMem() (total, free uint64) {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, 0
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		kb, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			continue
		}
		switch fields[0] {
		case "MemTotal:":
			total = kb * 1024
		case "MemAvailable:":
			free = kb * 1024
		}
	}
	return total, free
}

func osReleaseType() (release, typ string) {
	var u syscall.Utsname
	if err := syscall.Uname(&u); err != nil {
		return "", ""
	}
	return utsnameString(u.Release[:]), utsnameString(u.Sysname[:])
}

func utsnameString(raw []int8) string {
	out := make([]byte, 0, len(raw))
	for _, c := range raw {
		if c == 0 {
			break
		}
		out = append(out, byte(c))
	}
	return string(out)
}

// osCpusJSON mirrors Node's os.cpus() entry shape:
// {model, speed, times:{user, nice, sys, idle, irq}} in clock ticks.
// Node folds irq and softirq into irq; we do the same (libuv behaviour).
func osCpusJSON() string {
	return nodeCpusJSON(cpuInfoModels(), cpuInfoTimes())
}

// cpuInfoModels returns one "model name" per processor from /proc/cpuinfo.
func cpuInfoModels() []string {
	var models []string
	data, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return models
	}
	for _, line := range strings.Split(string(data), "\n") {
		if value, ok := strings.CutPrefix(line, "model name"); ok {
			if _, rest, found := strings.Cut(value, ":"); found {
				models = append(models, strings.TrimSpace(rest))
			}
		}
	}
	return models
}

// cpuInfoTimes returns per-CPU tick counts from /proc/stat:
// {user, nice, sys, idle, irq}. The aggregate "cpu" line is skipped; one
// entry is returned per "cpuN" line.
func cpuInfoTimes() [][5]float64 {
	data, err := os.ReadFile("/proc/stat")
	if err != nil {
		return nil
	}
	var out [][5]float64
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, "cpu") || len(line) < 4 || line[3] == ' ' {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		field := func(i int) float64 {
			if i < len(fields) {
				v, _ := strconv.ParseFloat(fields[i], 64)
				return v
			}
			return 0
		}
		var t [5]float64
		t[0] = field(1)            // user
		t[1] = field(2)            // nice
		t[2] = field(3)            // system
		t[3] = field(4)            // idle
		t[4] = field(6) + field(7) // irq + softirq; iowait (field 5) ignored as in libuv
		out = append(out, t)
	}
	return out
}
