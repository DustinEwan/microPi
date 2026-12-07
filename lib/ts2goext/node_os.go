package ts2goext

// Node builtin host coverage: node:os (T14 batch 1).
//
// Portable members live here; uptime/loadavg/memory/release/cpus are
// platform-specific and implemented in node_os_stats_{linux,darwin,windows,
// other}.go behind build tags. Homedir already exists in ts2goext.go.
//
// Known divergences (documented for T13):
//   - userInfo omits the shell field (os/user does not expose it without cgo).
//   - On non-Linux hosts loadavg and cpus times/speed are best-effort or
//     zeroed; see the platform files.

import (
	"encoding/json"
	"os"
	"os/user"
	"runtime"
	"unsafe"

	"github.com/DustinEwan/ts2go/runtime/tsgo"
)

// OsHostname implements __ts2goHost_osHostname.
func OsHostname() tsgo.Value {
	host, err := os.Hostname()
	if err != nil {
		return strv("")
	}
	return strv(host)
}

// OsTmpdir implements __ts2goHost_osTmpdir.
func OsTmpdir() tsgo.Value {
	return strv(os.TempDir())
}

// OsPlatform implements __ts2goHost_osPlatform. Node reports "win32" for
// Windows where Go's runtime reports "windows".
func OsPlatform() tsgo.Value {
	goos := runtime.GOOS
	if goos == "windows" {
		goos = "win32"
	}
	return strv(goos)
}

// OsArch implements __ts2goHost_osArch.
func OsArch() tsgo.Value {
	return strv(runtime.GOARCH)
}

// OsEol implements __ts2goHost_osEol.
func OsEol() tsgo.Value {
	if runtime.GOOS == "windows" {
		return strv("\r\n")
	}
	return strv("\n")
}

// OsEndianness implements __ts2goHost_osEndianness ("LE" or "BE").
func OsEndianness() tsgo.Value {
	var probe uint16 = 1
	if *(*byte)(unsafe.Pointer(&probe)) == 1 {
		return strv("LE")
	}
	return strv("BE")
}

// osUserInfo is the JSON shape returned by OsUserInfo; key order matches
// Node's userInfo() field order.
type osUserInfo struct {
	UID      string `json:"uid"`
	GID      string `json:"gid"`
	Username string `json:"username"`
	Homedir  string `json:"homedir"`
}

// OsUserInfo implements __ts2goHost_osUserInfo. The shell field is omitted:
// the standard library does not expose it without cgo.
func OsUserInfo() tsgo.Value {
	u, err := user.Current()
	if err != nil {
		return strv("{}")
	}
	data, err := json.Marshal(osUserInfo{UID: u.Uid, GID: u.Gid, Username: u.Username, Homedir: u.HomeDir})
	if err != nil {
		return strv("{}")
	}
	return strv(string(data))
}

// OsUptime implements __ts2goHost_osUptime (seconds since boot).
func OsUptime() tsgo.Value {
	return tsgo.Number(osUptimeSeconds())
}

// OsLoadavg implements __ts2goHost_osLoadavg; returns a JSON array of the
// 1-, 5- and 15-minute load averages.
func OsLoadavg() tsgo.Value {
	avg := osLoadavg()
	data, err := json.Marshal([]float64{avg[0], avg[1], avg[2]})
	if err != nil {
		return strv("[0,0,0]")
	}
	return strv(string(data))
}

// OsTotalmem implements __ts2goHost_osTotalmem (bytes).
func OsTotalmem() tsgo.Value {
	total, _ := osMem()
	return tsgo.Number(float64(total))
}

// OsFreemem implements __ts2goHost_osFreemem (bytes).
func OsFreemem() tsgo.Value {
	_, free := osMem()
	return tsgo.Number(float64(free))
}

// OsCpus implements __ts2goHost_osCpus; returns a JSON array of CPU info
// objects shaped like Node's os.cpus() entries.
func OsCpus() tsgo.Value {
	return strv(osCpusJSON())
}

// nodeCpusJSON builds the os.cpus() JSON array. models holds one model name
// per CPU (may be shorter or nil); times holds per-CPU tick counts
// {user, nice, sys, idle, irq} (nil entries render as zeros).
func nodeCpusJSON(models []string, times [][5]float64) string {
	n := len(times)
	if n == 0 {
		n = len(models)
	}
	if n == 0 {
		n = 1
	}
	type cpuTimes struct {
		User float64 `json:"user"`
		Nice float64 `json:"nice"`
		Sys  float64 `json:"sys"`
		Idle float64 `json:"idle"`
		IRQ  float64 `json:"irq"`
	}
	type cpuInfo struct {
		Model string   `json:"model"`
		Speed float64  `json:"speed"`
		Times cpuTimes `json:"times"`
	}
	out := make([]cpuInfo, 0, n)
	for i := 0; i < n; i++ {
		info := cpuInfo{}
		if i < len(models) {
			info.Model = models[i]
		}
		if i < len(times) {
			t := times[i]
			info.Times = cpuTimes{User: t[0], Nice: t[1], Sys: t[2], Idle: t[3], IRQ: t[4]}
		}
		out = append(out, info)
	}
	data, err := json.Marshal(out)
	if err != nil {
		return "[]"
	}
	return string(data)
}

// OsRelease implements __ts2goHost_osRelease (kernel release).
func OsRelease() tsgo.Value {
	release, _ := osReleaseType()
	return strv(release)
}

// OsType implements __ts2goHost_osType (kernel name, e.g. "Linux", "Darwin").
func OsType() tsgo.Value {
	_, typ := osReleaseType()
	return strv(typ)
}
