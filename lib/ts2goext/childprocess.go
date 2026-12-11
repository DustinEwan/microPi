// Node child_process host bridges for the ts2go-generated Pi extensions. These
// implement the __ts2goHost_* declarations surfaced by the node:child_process
// shim in builder_ts2go_pi.go. The synchronous entry points are bridged in
// full; the async spawn bridges a real process launch (pid, kill, unref, ref)
// but not the stream surface: the tsgo runtime has no stream bridge, so a
// child's stdout/stderr are not exposed to the extension.
package ts2goext

import (
	"errors"
	"os"
	"os/exec"
	"syscall"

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

// Spawn implements __ts2goHost_spawn: start an executable without a shell and
// return a ChildProcess-like object. Node's stream surface (stdout/stderr as
// readable streams, the data/end events) has no conformant representation in
// the tsgo runtime, so the bridge exposes what packed extensions in this tree
// use: pid, kill, unref and ref. Option handling follows Node where it is
// cheap: cwd sets the working directory, an env object replaces the whole
// environment, stdio "inherit" wires the child to the parent's streams and
// every other stdio form discards output. A failed launch throws, because a
// silent pid-less child would make every caller misreport success.
func Spawn(file, args, opts tsgo.Value) tsgo.Value {
	cmd := exec.Command(txt(file), jsonStrings(args)...)
	if opts.Kind() == tsgo.KindObject {
		if cwd := tsgo.Get(opts, strv("cwd")); !cwd.IsUndefined() {
			cmd.Dir = txt(cwd)
		}
		if env := tsgo.Get(opts, strv("env")); env.Kind() == tsgo.KindObject {
			for _, key := range env.Object().Keys() {
				cmd.Env = append(cmd.Env, txt(key)+"="+txt(tsgo.Get(env, key)))
			}
		}
		if stdio := tsgo.Get(opts, strv("stdio")); txt(stdio) == "inherit" {
			cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		}
	}
	if err := cmd.Start(); err != nil {
		tsgo.Throw(tsgo.Error("spawn " + txt(file) + ": " + err.Error()))
		return tsgo.Undefined
	}
	proc := cmd.Process
	// Reap the child so a finished extension does not leave a zombie behind.
	// The wait touches no JS heap, so it stays off the runtime's single thread.
	go func() { _ = cmd.Wait() }()
	res := tsgo.NewObject()
	tsgo.Set(res, tsgo.String("pid"), tsgo.Number(float64(proc.Pid)))
	tsgo.Set(res, tsgo.String("kill"), tsgo.Native(func(args ...tsgo.Value) tsgo.Value {
		sig := syscall.SIGTERM
		if len(args) > 0 {
			a := args[0]
			switch {
			case a.Kind() == tsgo.KindNumber:
				sig = syscall.Signal(int(a.ToNumber()))
			case txt(a) != "":
				sig = namedSignal(txt(a))
			}
		}
		if err := proc.Signal(sig); err != nil {
			// Node resolves kill() with false for a process that already exited.
			return boolv(false)
		}
		return boolv(true)
	}))
	// unref/ref keep a Go child off no event loop; they exist so extensions
	// that call them do not crash on a missing member.
	tsgo.Set(res, tsgo.String("unref"), tsgo.Native(func(...tsgo.Value) tsgo.Value { return tsgo.Undefined }))
	tsgo.Set(res, tsgo.String("ref"), tsgo.Native(func(...tsgo.Value) tsgo.Value { return tsgo.Undefined }))
	return res
}

// namedSignal maps the signal names Node accepts on child.kill to their
// syscall values. An unknown name falls back to SIGTERM, the signal Node's
// own kill() uses when it is given none.
func namedSignal(name string) syscall.Signal {
	switch name {
	case "SIGINT", "2":
		return syscall.SIGINT
	case "SIGKILL", "9":
		return syscall.SIGKILL
	case "SIGHUP", "1":
		return syscall.SIGHUP
	case "SIGQUIT", "3":
		return syscall.SIGQUIT
	default:
		return syscall.SIGTERM
	}
}
