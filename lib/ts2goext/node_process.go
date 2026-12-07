package ts2goext

// Node builtin host coverage: node:process (T14 batch 1).
//
// process.cwd() reuses the existing __ts2goHost_cwd declaration and
// process.platform reuses __ts2goHost_osPlatform (Node's win32 mapping);
// everything else is new here.
//
// Divergences (documented for T13):
//   - process.version is "" (the host has no Node version to report).
//   - process.argv mirrors os.Args of the generated extension binary rather
//     than Node's [execPath, scriptPath, ...] triple.
//   - process.env is a snapshot taken at module init; later mutations are
//     not observed.
//   - stdout/stderr streams and memoryUsage are not covered yet.

import (
	"encoding/json"
	"os"
	"strings"
	"time"

	"github.com/DustinEwan/ts2go/runtime/tsgo"
)

var processStart = time.Now()

// ProcessArgv implements __ts2goHost_processArgv; returns a JSON array.
func ProcessArgv() tsgo.Value {
	return strv(mustJSON(os.Args))
}

// ProcessPid implements __ts2goHost_processPid.
func ProcessPid() tsgo.Value {
	return tsgo.Number(float64(os.Getpid()))
}

// ProcessExit implements __ts2goHost_processExit. Like Node, it terminates
// the process immediately without unwinding.
func ProcessExit(code tsgo.Value) tsgo.Value {
	os.Exit(int(code.ToNumber()))
	return tsgo.Undefined
}

// ProcessHrtime implements __ts2goHost_processHrtime; returns a JSON
// [seconds, nanoseconds] pair monotonic since process start. The shim
// computes hrtime(prev) differences in TypeScript.
func ProcessHrtime() tsgo.Value {
	d := time.Since(processStart)
	sec := d.Nanoseconds() / int64(time.Second)
	nsec := d.Nanoseconds() - sec*int64(time.Second)
	return strv(mustJSON([2]int64{sec, nsec}))
}

// ProcessNextTick implements __ts2goHost_processNextTick. The callback runs
// on the next microtask drain, matching Node's nextTick ordering closely
// enough for extension code.
func ProcessNextTick(handler tsgo.Value) tsgo.Value {
	if handler.Kind() != tsgo.KindFunction {
		tsgo.Throw(tsgo.TypeError("callback must be a function"))
	}
	tsgo.QueueMicrotask(func() tsgo.Value {
		tsgo.Call(handler)
		return tsgo.Undefined
	})
	return tsgo.Undefined
}

// ProcessVersion implements __ts2goHost_processVersion. The ts2go host has
// no Node version; "" keeps version checks from silently passing.
func ProcessVersion() tsgo.Value {
	return strv("")
}

// ProcessEnv implements __ts2goHost_processEnv; returns a JSON object
// snapshot of the environment.
func ProcessEnv() tsgo.Value {
	env := make(map[string]string, len(os.Environ()))
	for _, kv := range os.Environ() {
		if i := strings.IndexByte(kv, '='); i > 0 {
			env[kv[:i]] = kv[i+1:]
		}
	}
	return strv(mustJSON(env))
}

// mustJSON marshals v, falling back to "{}" on error (unreachable for the
// shapes used here, but keeps host calls total).
func mustJSON(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(data)
}
