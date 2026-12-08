package tsgo

// Process exposes the Node.js process global as a closed runtime namespace.
// Members mirror the node:process shim: env is a snapshot of the process
// environment captured at initialization, platform normalizes Go's GOOS to
// Node's platform names, and cwd/exit/argv/pid read the real process.
import (
	"os"
	"runtime"
	"strings"
)

func processEnvValue() Value {
	o := NewObject()
	for _, kv := range os.Environ() {
		if i := strings.Index(kv, "="); i > 0 {
			Set(o, String(kv[:i]), String(kv[i+1:]))
		}
	}
	return o
}

// processPlatformName maps Go's GOOS onto Node's process.platform names.
func processPlatformName() string {
	switch runtime.GOOS {
	case "windows":
		return "win32"
	case "darwin":
		return "darwin"
	default:
		return runtime.GOOS
	}
}

func processArgvValue() Value {
	args := os.Args
	out := make([]Value, len(args))
	for i, a := range args {
		out[i] = String(a)
	}
	return NewArray(out...)
}

// Process is the ambient process global. env is captured once at package
// initialization, matching the snapshot semantics packages rely on.
var Process = namespaceValue(map[string]Value{
	"env":      processEnvValue(),
	"platform": String(processPlatformName()),
	"cwd":      Native(func(args ...Value) Value { wd, _ := os.Getwd(); return String(wd) }),
	"exit": Native(func(args ...Value) Value {
		code := 0
		if len(args) > 0 && !args[0].IsUndefined() {
			code = int(args[0].ToNumber())
		}
		os.Exit(code)
		return Undefined
	}),
	"argv":    processArgvValue(),
	"pid":     Number(float64(os.Getpid())),
	"version": String("v22.0.0-ts2go"),
})
