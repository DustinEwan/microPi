//go:build windows

package ts2goext

// Windows implementation of the node:os platform statistics (T14 batch 1).
// Uses only the standard library syscall package (kernel32/ntdll via
// LazyDLL) so no cgo or extra module is required.

import (
	"runtime"
	"syscall"
	"unsafe"
)

var (
	kernel32DLL        = syscall.NewLazyDLL("kernel32.dll")
	procGetTickCount64 = kernel32DLL.NewProc("GetTickCount64")
	procGlobalMemoryEx = kernel32DLL.NewProc("GlobalMemoryStatusEx")
	ntdllDLL           = syscall.NewLazyDLL("ntdll.dll")
	procRtlGetVersion  = ntdllDLL.NewProc("RtlGetVersion")
)

func osUptimeSeconds() float64 {
	r1, _, _ := procGetTickCount64.Call()
	return float64(r1) / 1000.0
}

func osLoadavg() [3]float64 {
	// Windows has no load average concept; Node returns [0, 0, 0].
	return [3]float64{}
}

// memoryStatusEx mirrors the Windows MEMORYSTATUSEX layout used by
// GlobalMemoryStatusEx.
type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

func osMem() (total, free uint64) {
	var mem memoryStatusEx
	mem.Length = uint32(unsafe.Sizeof(mem))
	r1, _, _ := procGlobalMemoryEx.Call(uintptr(unsafe.Pointer(&mem)))
	if r1 == 0 {
		return 0, 0
	}
	return mem.TotalPhys, mem.AvailPhys
}

// osversioninfoexw mirrors the Windows OSVERSIONINFOEXW layout used by
// RtlGetVersion.
type osversioninfoexw struct {
	OSVersionInfoSize uint32
	MajorVersion      uint32
	MinorVersion      uint32
	BuildNumber       uint32
	PlatformID        uint32
	CSDVersion        [128]uint16
	ServicePackMajor  uint16
	ServicePackMinor  uint16
	SuiteMask         uint16
	ProductType       byte
	Reserved          byte
}

func osReleaseType() (release, typ string) {
	var vi osversioninfoexw
	vi.OSVersionInfoSize = uint32(unsafe.Sizeof(vi))
	r1, _, _ := procRtlGetVersion.Call(uintptr(unsafe.Pointer(&vi)))
	if r1 != 0 {
		return "", "Windows_NT"
	}
	// Node's os.release() on Windows 10/11 reports the full NT version,
	// e.g. "10.0.22631".
	return itoa(uint64(vi.MajorVersion)) + "." + itoa(uint64(vi.MinorVersion)) + "." + itoa(uint64(vi.BuildNumber)), "Windows_NT"
}

func itoa(v uint64) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}

// osCpusJSON mirrors Node's os.cpus() entry shape. Windows per-CPU tick
// counts require GetSystemTimes per processor; times are zeroed for now.
func osCpusJSON() string {
	n := runtime.NumCPU()
	if n < 1 {
		n = 1
	}
	models := make([]string, n)
	return nodeCpusJSON(models, nil)
}
