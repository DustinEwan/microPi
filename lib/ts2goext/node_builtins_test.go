package ts2goext

// Unit tests for the T14 batch 1 Node builtin host surface: path, os, url,
// util, events, process. These exercise the __ts2goHost_* Go implementations
// directly; the TS shim/stub layers are covered by the pisdk and builder
// packages.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/DustinEwan/ts2go/runtime/tsgo"
)

func mustThrow(t *testing.T, fn func()) {
	t.Helper()
	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("expected a JS throw, got none")
		}
		if _, ok := tsgo.RecoverThrown(r); !ok {
			t.Fatalf("expected a JS throw, got Go panic: %v", r)
		}
	}()
	fn()
}

func strOf(v tsgo.Value) string { return txt(v) }

// --- path -------------------------------------------------------------------

func TestNodePathNewMembers(t *testing.T) {
	if got := strOf(PathDirname(tsgo.String("/a/b/c.txt"))); got != filepath.Dir("/a/b/c.txt") {
		t.Fatalf("dirname = %q", got)
	}
	if got := strOf(PathDirname(tsgo.String("a"))); got != "." {
		t.Fatalf("dirname(a) = %q", got)
	}
	if got := strOf(PathNormalize(tsgo.String("a//b/./c"))); got != filepath.Clean("a//b/./c") {
		t.Fatalf("normalize = %q", got)
	}
	if got := strOf(PathNormalize(tsgo.String(""))); got != "." {
		t.Fatalf("normalize('') = %q", got)
	}
	wantRel, _ := filepath.Rel("/a/b", "/a/c/d")
	rel := strOf(PathRelative(tsgo.String("/a/b"), tsgo.String("/a/c/d")))
	if rel != wantRel {
		t.Fatalf("relative = %q, want %q", rel, wantRel)
	}
	if sep := strOf(PathSep()); sep != string(filepath.Separator) {
		t.Fatalf("sep = %q", sep)
	}
	if d := strOf(PathDelimiter()); d != string(os.PathListSeparator) {
		t.Fatalf("delimiter = %q", d)
	}
}

// TestNodePathExtname golden cases were captured from Node's path.extname.
func TestNodePathExtname(t *testing.T) {
	cases := map[string]string{
		"":              "",
		"a":             "",
		".":             "",
		"..":            "",
		"...":           ".",
		"a.":            ".",
		".gitignore":    "",
		".a.b":          ".b",
		"a.b.c":         ".c",
		"dir.d/file":    "",
		"a.js/":         ".js",
		"a/":            "",
		"..a":           ".a",
		"a..b":          ".b",
		".x.":           ".",
		"x.y.z/w":       "",
		"../":           "",
		"./a":           "",
		"/..":           "",
		"index.html":    ".html",
		"package.json":  ".json",
		".config/rc":    "",
		"a.b/c.d/e.txt": ".txt",
	}
	for in, want := range cases {
		if got := strOf(PathExtname(tsgo.String(in))); got != want {
			t.Errorf("extname(%q) = %q, want %q", in, got, want)
		}
	}
}

// --- os ---------------------------------------------------------------------

func TestNodeOSPortable(t *testing.T) {
	if h := strOf(OsHostname()); h == "" {
		t.Fatal("hostname is empty")
	}
	if d := strOf(OsTmpdir()); d == "" {
		t.Fatal("tmpdir is empty")
	}
	platform := strOf(OsPlatform())
	switch platform {
	case "linux", "darwin", "win32", "freebsd", "openbsd", "netbsd", "sunos", "android", "aix", "js":
	default:
		t.Fatalf("unexpected platform %q", platform)
	}
	if runtime.GOOS == "windows" && platform != "win32" {
		t.Fatalf("windows platform = %q, want win32", platform)
	}
	if a := strOf(OsArch()); a == "" {
		t.Fatal("arch is empty")
	}
	eol := strOf(OsEol())
	if runtime.GOOS == "windows" {
		if eol != "\r\n" {
			t.Fatalf("eol = %q", eol)
		}
	} else if eol != "\n" {
		t.Fatalf("eol = %q", eol)
	}
	if e := strOf(OsEndianness()); e != "LE" && e != "BE" {
		t.Fatalf("endianness = %q", e)
	}
	// userInfo must be a JSON object with the Node field names.
	var info map[string]any
	if err := json.Unmarshal([]byte(strOf(OsUserInfo())), &info); err != nil {
		t.Fatalf("userInfo is not JSON: %v", err)
	}
	for _, key := range []string{"uid", "gid", "username", "homedir"} {
		if _, ok := info[key]; !ok {
			t.Errorf("userInfo missing %q", key)
		}
	}
}

func TestNodeOSPlatformStats(t *testing.T) {
	// loadavg always returns three numbers.
	var avg []float64
	if err := json.Unmarshal([]byte(strOf(OsLoadavg())), &avg); err != nil || len(avg) != 3 {
		t.Fatalf("loadavg = %q (err %v)", strOf(OsLoadavg()), err)
	}
	// cpus always returns at least one entry with the Node shape.
	var cpus []map[string]any
	if err := json.Unmarshal([]byte(strOf(OsCpus())), &cpus); err != nil || len(cpus) < 1 {
		t.Fatalf("cpus = %q (err %v)", strOf(OsCpus()), err)
	}
	for _, cpu := range cpus {
		for _, key := range []string{"model", "speed", "times"} {
			if _, ok := cpu[key]; !ok {
				t.Errorf("cpus entry missing %q", key)
			}
		}
	}
	if runtime.GOOS != "linux" {
		return // /proc-based assertions are Linux-only.
	}
	if u := num(OsUptime()); u <= 0 {
		t.Fatalf("uptime = %v, want > 0", u)
	}
	if total := num(OsTotalmem()); total <= 0 {
		t.Fatalf("totalmem = %v, want > 0", total)
	}
	if free := num(OsFreemem()); free < 0 {
		t.Fatalf("freemem = %v", free)
	}
	if r := strOf(OsRelease()); r == "" {
		t.Fatal("release is empty on linux")
	}
	if ty := strOf(OsType()); ty != "Linux" {
		t.Fatalf("type = %q, want Linux", ty)
	}
}

// --- url --------------------------------------------------------------------

func TestNodeURLFileURLToPath(t *testing.T) {
	got := strOf(UrlFileURLToPath(tsgo.String("file:///usr/local/lib/x.txt")))
	if runtime.GOOS == "windows" {
		if got != `\usr\local\lib\x.txt` {
			t.Fatalf("fileURLToPath = %q", got)
		}
	} else if got != "/usr/local/lib/x.txt" {
		t.Fatalf("fileURLToPath = %q", got)
	}
	// Percent-encoding is decoded.
	if got := strOf(UrlFileURLToPath(tsgo.String("file:///a%20b/c.txt"))); got != "/a b/c.txt" {
		t.Fatalf("fileURLToPath decoded = %q", got)
	}
	// Non-file URLs throw TypeError like Node.
	mustThrow(t, func() { UrlFileURLToPath(tsgo.String("https://example.com/x")) })
	mustThrow(t, func() { UrlFileURLToPath(tsgo.String("not a url at all :::")) })
}

func TestNodeURLPathToFileURL(t *testing.T) {
	got := strOf(UrlPathToFileURL(tsgo.String("/usr/local/x.txt")))
	if !strings.HasPrefix(got, "file://") {
		t.Fatalf("pathToFileURL = %q", got)
	}
	// Round-trip.
	back := strOf(UrlFileURLToPath(tsgo.String(got)))
	if runtime.GOOS != "windows" && back != "/usr/local/x.txt" {
		t.Fatalf("round-trip = %q", back)
	}
}

func TestNodeURLParse(t *testing.T) {
	var comp urlComponents
	raw := strOf(UrlParse(tsgo.String("https://user:pw@example.com:8443/a/b?q=1#frag"), tsgo.String("")))
	if err := json.Unmarshal([]byte(raw), &comp); err != nil {
		t.Fatalf("urlParse JSON: %v (%q)", err, raw)
	}
	if comp.Protocol != "https:" {
		t.Errorf("protocol = %q", comp.Protocol)
	}
	if comp.Username != "user" || comp.Password != "pw" {
		t.Errorf("credentials = %q/%q", comp.Username, comp.Password)
	}
	if comp.Hostname != "example.com" || comp.Port != "8443" {
		t.Errorf("host = %q port = %q", comp.Hostname, comp.Port)
	}
	if comp.Pathname != "/a/b" {
		t.Errorf("pathname = %q", comp.Pathname)
	}
	if comp.Search != "?q=1" || comp.Hash != "#frag" {
		t.Errorf("search = %q hash = %q", comp.Search, comp.Hash)
	}
	if comp.Origin != "https://example.com:8443" {
		t.Errorf("origin = %q", comp.Origin)
	}
	// file: URLs have a null origin, like Node.
	raw = strOf(UrlParse(tsgo.String("file:///tmp/x"), tsgo.String("")))
	if err := json.Unmarshal([]byte(raw), &comp); err != nil {
		t.Fatalf("urlParse file JSON: %v", err)
	}
	if comp.Origin != "null" {
		t.Errorf("file origin = %q, want null", comp.Origin)
	}
	// Base resolution.
	raw = strOf(UrlParse(tsgo.String("b.txt"), tsgo.String("https://example.com/dir/a.html")))
	if err := json.Unmarshal([]byte(raw), &comp); err != nil {
		t.Fatalf("urlParse base JSON: %v", err)
	}
	if comp.Href != "https://example.com/dir/b.txt" {
		t.Errorf("resolved href = %q", comp.Href)
	}
	mustThrow(t, func() { UrlParse(tsgo.String("http://[::1"), tsgo.String("")) })
}

// --- util -------------------------------------------------------------------

func TestNodeUtilInspect(t *testing.T) {
	if got := strOf(UtilInspect(tsgo.Undefined)); got != "undefined" {
		t.Errorf("inspect(undefined) = %q", got)
	}
	if got := strOf(UtilInspect(tsgo.Null)); got != "null" {
		t.Errorf("inspect(null) = %q", got)
	}
	if got := strOf(UtilInspect(tsgo.Number(42))); got != "42" {
		t.Errorf("inspect(42) = %q", got)
	}
	if got := strOf(UtilInspect(tsgo.Number(4.5))); got != "4.5" {
		t.Errorf("inspect(4.5) = %q", got)
	}
	if got := strOf(UtilInspect(tsgo.Bool(true))); got != "true" {
		t.Errorf("inspect(true) = %q", got)
	}
	if got := strOf(UtilInspect(tsgo.String("hi"))); got != `"hi"` {
		t.Errorf("inspect(string) = %q", got)
	}
	if got := strOf(UtilInspect(tsgo.Func(func(this tsgo.Value, args ...tsgo.Value) tsgo.Value { return tsgo.Undefined }))); got != "[Function]" {
		t.Errorf("inspect(fn) = %q", got)
	}
	obj := tsgo.NewObject()
	tsgo.Set(obj, tsgo.String("a"), tsgo.Number(1))
	if got := strOf(UtilInspect(obj)); got != `{"a":1}` {
		t.Errorf("inspect(object) = %q", got)
	}
}

func TestNodeUtilFormat(t *testing.T) {
	args := func(vals ...tsgo.Value) tsgo.Value { return tsgo.NewArray(vals...) }
	cases := []struct {
		format string
		args   tsgo.Value
		want   string
	}{
		{"hello %s", args(tsgo.String("world")), "hello world"},
		{"%d-%i", args(tsgo.Number(3), tsgo.Number(4.7)), "3-4"},
		{"%f", args(tsgo.Number(1.5)), "1.500000"},
		{"%j", args(tsgo.Number(1)), "1"},
		{"100%%", args(), "100%"},
		{"no placeholders", args(tsgo.String("a"), tsgo.Number(2)), "no placeholders a 2"},
		{"missing %s arg", args(), "missing %s arg"},
		{"extra %s", args(tsgo.String("x"), tsgo.String("y")), "extra x y"},
		{"%s %s", args(tsgo.Number(1), tsgo.Number(2)), "1 2"},
	}
	for _, c := range cases {
		if got := strOf(UtilFormat(tsgo.String(c.format), c.args)); got != c.want {
			t.Errorf("format(%q, ...) = %q, want %q", c.format, got, c.want)
		}
	}
}

// --- events -----------------------------------------------------------------

func TestNodeEventsEmitter(t *testing.T) {
	self := tsgo.NewObject()
	tsgo.Set(self, tsgo.String("marker"), tsgo.String("yes"))
	handle := EventsEmitterCreate(self)

	var gotThis tsgo.Value
	var gotArgs []string
	seen := 0
	handler := tsgo.Func(func(this tsgo.Value, args ...tsgo.Value) tsgo.Value {
		seen++
		gotThis = this
		for _, a := range args {
			gotArgs = append(gotArgs, strOf(a))
		}
		return tsgo.Undefined
	})

	EventsOn(handle, tsgo.String("ping"), handler)
	if n := num(EventsListenerCount(handle, tsgo.String("ping"))); n != 1 {
		t.Fatalf("listenerCount = %v", n)
	}
	if had := EventsEmit(handle, tsgo.String("ping"), tsgo.NewArray(tsgo.String("x"), tsgo.String("y"))); !had.ToBoolean() {
		t.Fatal("emit reported no listeners")
	}
	if seen != 1 {
		t.Fatalf("handler ran %d times", seen)
	}
	if len(gotArgs) != 2 || gotArgs[0] != "x" || gotArgs[1] != "y" {
		t.Fatalf("args = %v", gotArgs)
	}
	// Listeners are invoked with the emitter instance as `this`.
	if marker := tsgo.Get(gotThis, tsgo.String("marker")); strOf(marker) != "yes" {
		t.Fatalf("listener this.marker = %q", strOf(marker))
	}
	// Emit with no listeners returns false.
	if had := EventsEmit(handle, tsgo.String("missing"), tsgo.NewArray()); had.ToBoolean() {
		t.Fatal("emit on empty event reported listeners")
	}
	// eventNames lists events with listeners.
	var names []string
	if err := json.Unmarshal([]byte(strOf(EventsEventNames(handle))), &names); err != nil || len(names) != 1 || names[0] != "ping" {
		t.Fatalf("eventNames = %q (err %v)", strOf(EventsEventNames(handle)), err)
	}
	// off removes by identity.
	EventsOff(handle, tsgo.String("ping"), handler)
	if n := num(EventsListenerCount(handle, tsgo.String("ping"))); n != 0 {
		t.Fatalf("listenerCount after off = %v", n)
	}
	// Non-function handlers throw.
	mustThrow(t, func() { EventsOn(handle, tsgo.String("x"), tsgo.String("nope")) })
}

func TestNodeEventsOnceAndRemoveAll(t *testing.T) {
	handle := EventsEmitterCreate(tsgo.NewObject())
	runs := 0
	once := tsgo.Func(func(this tsgo.Value, args ...tsgo.Value) tsgo.Value {
		runs++
		return tsgo.Undefined
	})
	EventsOnce(handle, tsgo.String("tick"), once)
	EventsEmit(handle, tsgo.String("tick"), tsgo.NewArray())
	EventsEmit(handle, tsgo.String("tick"), tsgo.NewArray())
	if runs != 1 {
		t.Fatalf("once handler ran %d times", runs)
	}
	// removeAllListeners with a name clears only that event.
	EventsOn(handle, tsgo.String("a"), once)
	EventsOn(handle, tsgo.String("b"), once)
	EventsRemoveAll(handle, tsgo.String("a"))
	if n := num(EventsListenerCount(handle, tsgo.String("b"))); n != 1 {
		t.Fatalf("listenerCount(b) after named removeAll = %v", n)
	}
	// Empty name clears everything.
	EventsRemoveAll(handle, tsgo.String(""))
	if n := num(EventsListenerCount(handle, tsgo.String("b"))); n != 0 {
		t.Fatalf("listenerCount(b) after removeAll = %v", n)
	}
}

// --- process ----------------------------------------------------------------

func TestNodeProcessSurface(t *testing.T) {
	var argv []string
	if err := json.Unmarshal([]byte(strOf(ProcessArgv())), &argv); err != nil || len(argv) == 0 {
		t.Fatalf("argv = %q (err %v)", strOf(ProcessArgv()), err)
	}
	if argv[0] != os.Args[0] {
		t.Errorf("argv[0] = %q, want %q", argv[0], os.Args[0])
	}
	if p := num(ProcessPid()); p != float64(os.Getpid()) {
		t.Fatalf("pid = %v", p)
	}
	if v := strOf(ProcessVersion()); v != "" {
		t.Fatalf("version = %q, want empty", v)
	}
	var env map[string]string
	if err := json.Unmarshal([]byte(strOf(ProcessEnv())), &env); err != nil {
		t.Fatalf("env JSON: %v", err)
	}
	if _, ok := env["PATH"]; !ok {
		t.Error("env missing PATH")
	}
	// hrtime returns [seconds, nanoseconds] and is monotonic.
	var hr [2]int64
	if err := json.Unmarshal([]byte(strOf(ProcessHrtime())), &hr); err != nil {
		t.Fatalf("hrtime JSON: %v", err)
	}
	first := strOf(ProcessHrtime())
	var hr2 [2]int64
	_ = json.Unmarshal([]byte(first), &hr2)
	if hr2[0] < hr[0] {
		t.Fatalf("hrtime went backwards: %v then %v", hr, hr2)
	}
	// nextTick defers the callback to the microtask queue.
	ran := false
	tick := tsgo.Func(func(this tsgo.Value, args ...tsgo.Value) tsgo.Value {
		ran = true
		return tsgo.Undefined
	})
	ProcessNextTick(tick)
	if ran {
		t.Fatal("nextTick ran synchronously")
	}
	tsgo.RunMicrotasks()
	if !ran {
		t.Fatal("nextTick callback never ran")
	}
	mustThrow(t, func() { ProcessNextTick(tsgo.String("nope")) })
}
