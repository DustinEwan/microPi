// Node child_process host bridges for the ts2go-generated Pi extensions. These
// implement the __ts2goHost_* declarations surfaced by the node:child_process
// shim in builder_ts2go_pi.go. Only the synchronous entry points are bridged;
// option arguments are accepted but not yet interpreted.
package ts2goext

import (
	"errors"
	"os/exec"

	"github.com/DustinEwan/ts2go/runtime/tsgo"
)

// ExecSync implements __ts2goHost_execSync: run a command through the shell and
// return its standard output. A non-zero exit yields an empty string, matching
// the tolerant behaviour of the surrounding shims.
func ExecSync(command, opts tsgo.Value) tsgo.Value {
	out, err := exec.Command("sh", "-c", txt(command)).Output()
	if err != nil {
		return strv("")
	}
	return strv(string(out))
}

// ExecFileSync implements __ts2goHost_execFileSync: run an executable directly
// (no shell) and return its standard output.
func ExecFileSync(file, args, opts tsgo.Value) tsgo.Value {
	out, err := exec.Command(txt(file), jsonStrings(args)...).Output()
	if err != nil {
		return strv("")
	}
	return strv(string(out))
}

// SpawnSync implements __ts2goHost_spawnSync: run an executable directly and
// return an object with status, stdout and stderr fields.
func SpawnSync(file, args, opts tsgo.Value) tsgo.Value {
	cmd := exec.Command(txt(file), jsonStrings(args)...)
	res := tsgo.NewObject()
	out, err := cmd.Output()
	tsgo.Set(res, tsgo.String("stdout"), strv(string(out)))
	stderr := ""
	status := float64(0)
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			stderr = string(ee.Stderr)
			status = float64(ee.ExitCode())
		} else {
			stderr = err.Error()
			status = -1
		}
	}
	tsgo.Set(res, tsgo.String("stderr"), strv(stderr))
	tsgo.Set(res, tsgo.String("status"), tsgo.Number(status))
	return res
}