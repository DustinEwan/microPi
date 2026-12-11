package subprocess

// T12 corpus conformance: compile every Pi example extension through both the
// regex pipeline (default) and the pisdk shim path (TS2GO_PI_SDK_SHIM) and
// diff the outcomes. The shim path must not regress an entry the regex
// pipeline compiles; entries the regex pipeline fails but the shim compiles
// are reported as improvements, and shared failures are recorded for T13.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/MichaelKinsy/PiG/internal/linkerexec"
	"github.com/MichaelKinsy/PiG/lib/ts2goext/pisdk"
)

const corpusPiExamplesRoot = "runtime-node/shims/pi-dist/pi-coding-agent/examples/extensions"

type corpusEntry struct {
	name string
	src  string
	dir  bool
}

func ts2goPiCorpusEntries(t *testing.T) []corpusEntry {
	t.Helper()
	root, err := filepath.Abs(corpusPiExamplesRoot)
	if err != nil {
		t.Fatal(err)
	}
	var entries []corpusEntry
	top, err := os.ReadDir(root)
	if err != nil {
		t.Skipf("pi-dist corpus not present under %s (fresh checkout or CI); regenerate it with: make vendor-pi-dist && make node-runtime", root)
	}
	for _, info := range top {
		name := info.Name()
		if info.IsDir() {
			if _, err := os.Stat(filepath.Join(root, name, "index.ts")); err == nil {
				entries = append(entries, corpusEntry{name: name, src: filepath.Join(root, name), dir: true})
			}
			continue
		}
		if strings.HasSuffix(name, ".ts") {
			entries = append(entries, corpusEntry{name: name, src: filepath.Join(root, name)})
		}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].name < entries[j].name })
	if len(entries) == 0 {
		t.Skipf("no corpus entries found under %s; regenerate the vendored pi-dist with: make vendor-pi-dist && make node-runtime", root)
	}
	return entries
}

// stageCorpusEntry copies one corpus entry into a fresh work dir the way
// buildTs2go stages it: single files land at the work dir root, directory
// entries copy their whole tree.
func stageCorpusEntry(t *testing.T, workDir string, entry corpusEntry) string {
	t.Helper()
	if !entry.dir {
		data, err := os.ReadFile(entry.src)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(workDir, filepath.Base(entry.src)), data, 0o644); err != nil {
			t.Fatal(err)
		}
		return filepath.Base(entry.src)
	}
	if err := copyCorpusTree(entry.src, workDir); err != nil {
		t.Fatal(err)
	}
	return "index.ts"
}

func copyCorpusTree(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.Create(target)
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, in)
		return err
	})
}

type corpusOutcome struct {
	ok        bool
	first     string
	generated string
}

// TestSynthesizePiSDKBridgeConfig pins the shim-path ts2go.json: module
// aliases resolved into the staged _pisdk directory, the hostDeclarations
// contract, and the entry wrapper. No compiler runs here; the corpus test
// covers compilation.
func TestSynthesizePiSDKBridgeConfig(t *testing.T) {
	workDir := t.TempDir()
	entry := "ext.ts"
	source := "import { Type } from \"@earendil-works/pi-ai\";\n" +
		"import * as fs from \"node:fs\";\n" +
		"export default function (pi: any) {\n" +
		"  pi.registerCommand(" + "\"demo\"" + ", { description: \"d\", handler: () => {} });\n" +
		"  fs.readFileSync(\"x\");\n" +
		"}\n"
	if err := os.WriteFile(filepath.Join(workDir, entry), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(piSDKShimEnv, "1")
	if err := synthesizePiAPIBridge(workDir, entry); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(filepath.Join(workDir, "ts2go.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Entry            string            `json:"entry"`
		HostABI          string            `json:"hostABI"`
		ModuleAliases    map[string]string `json:"moduleAliases"`
		HostDeclarations map[string]any    `json:"hostDeclarations"`
		Include          []string          `json:"include"`
		CompilerOptions  map[string]any    `json:"compilerOptions"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Entry != "ext.ts" || cfg.HostABI != "micropi/v1" {
		t.Errorf("entry/hostABI = %q/%q, want ext.ts/micropi/v1", cfg.Entry, cfg.HostABI)
	}
	for spec, target := range cfg.ModuleAliases {
		if !strings.HasPrefix(target, piSDKShimDir+"/") {
			t.Errorf("alias %s targets %q, want a %s path", spec, target, piSDKShimDir)
			continue
		}
		if _, err := os.Stat(filepath.Join(workDir, filepath.FromSlash(target))); err != nil {
			t.Errorf("alias target %s is not staged: %v", target, err)
		}
	}
	if len(cfg.ModuleAliases) != len(pisdk.ModuleAliases()) {
		t.Errorf("moduleAliases = %d, want %d", len(cfg.ModuleAliases), len(pisdk.ModuleAliases()))
	}
	if len(cfg.HostDeclarations) == 0 {
		t.Error("hostDeclarations is empty")
	}
	if _, ok := cfg.HostDeclarations["notify"]; !ok {
		t.Error("hostDeclarations is missing the notify contract")
	}
	if _, ok := cfg.HostDeclarations["dispatchCommand"]; !ok {
		t.Error("hostDeclarations is missing the dispatchCommand contract")
	}
	foundInclude := false
	for _, include := range cfg.Include {
		if include == piSDKShimDir+"/pi_coding_agent.ts" {
			foundInclude = true
		}
	}
	if !foundInclude {
		t.Error("include list is missing the staged shim modules")
	}

	bridged, err := os.ReadFile(filepath.Join(workDir, entry))
	if err != nil {
		t.Fatal(err)
	}
	text := string(bridged)
	for _, want := range []string{"__pi_extension", "export function Register()", "export function Command()", "export function Event()", "fs_readFileSync"} {
		if !strings.Contains(text, want) {
			t.Errorf("bridged entry is missing %q", want)
		}
	}
	if strings.Contains(text, "import * as fs") {
		t.Error("bridged entry kept the node namespace import")
	}
}

// TestRewritePiSDKNodeImportsBareSpecifiers pins the bare-specifier
// namespace imports pisdk.NodeModules admits ("fs", "os", "path", "crypto",
// "child_process"): they normalize to the node: form and flatten through its
// member table instead of being silently stripped with the binding left
// undefined.
func TestRewritePiSDKNodeImportsBareSpecifiers(t *testing.T) {
	for _, spec := range []string{"fs", "os", "path", "crypto", "child_process"} {
		if _, ok := pisdk.NodeModules[spec]; !ok {
			t.Fatalf("bare specifier %q is no longer admitted by pisdk.NodeModules", spec)
		}
		members := piNodeMembers["node:"+spec]
		if len(members) == 0 {
			t.Fatalf("node:%s has no flattening member table", spec)
		}
		member := members[0]
		source := fmt.Sprintf("import * as ns from %q;\nns.%s();\n", spec, member)
		got := rewritePiSDKNodeImports(source)
		if strings.Contains(got, "import * as") {
			t.Errorf("bare %q namespace import not flattened: %q", spec, got)
		}
		if !strings.Contains(got, "ns_"+member) {
			t.Errorf("bare %q member %q not flattened: %q", spec, member, got)
		}
		wantImport := fmt.Sprintf("import { %s as ns_%s } from \"node:%s\";\n", member, member, spec)
		if !strings.Contains(got, wantImport) {
			t.Errorf("bare %q missing flattened import %q; got %q", spec, wantImport, got)
		}
	}
}

// TestRewritePiSDKNodeImportsCoverage checks every specifier
// pisdk.NodeModules admits has flattening coverage: piSDKNodeSpecifier
// resolves it to a node: form with a piNodeMembers table, so no admitted
// import can be stripped with the binding left undefined.
func TestRewritePiSDKNodeImportsCoverage(t *testing.T) {
	for spec := range pisdk.NodeModules {
		resolved, ok := piSDKNodeSpecifier(spec)
		if !ok {
			t.Errorf("pisdk.NodeModules admits %q but it has no flattening coverage", spec)
			continue
		}
		if len(piNodeMembers[resolved]) == 0 {
			t.Errorf("resolved specifier %q has an empty member table", resolved)
		}
	}
}

// TestRewritePiSDKNodeImportsKeepsUnknownSpecifiers pins that a namespace
// import from a non-Node specifier is left untouched (never stripped) and
// that the node:-prefixed forms still flatten.
func TestRewritePiSDKNodeImportsKeepsUnknownSpecifiers(t *testing.T) {
	other := "import * as util from \"some-other-module\";\nutil.thing();\n"
	if got := rewritePiSDKNodeImports(other); got != other {
		t.Errorf("unknown specifier import was rewritten:\n%s", got)
	}
	source := "import * as cp from \"node:child_process\";\ncp.execSync(\"ls\");\n"
	got := rewritePiSDKNodeImports(source)
	if strings.Contains(got, "import * as") || !strings.Contains(got, "cp_execSync") {
		t.Errorf("node:child_process namespace import not flattened: %q", got)
	}
}

// TestHashWithTs2goShimsFoldsModulesDigest pins that the ts2go module
// versions the generated go.mod requires are part of the extension-binary
// cache key: the key is deterministic, equals the fold of base hash + shim
// fingerprint + required versions, and moves when the versions change (a ts2go
// or PiG/SDK version bump must not serve stale cached binaries).
func TestHashWithTs2goShimsFoldsModulesDigest(t *testing.T) {
	base := "base-hash"
	first := hashWithTs2goShims(base)
	if second := hashWithTs2goShims(base); second != first {
		t.Fatalf("hashWithTs2goShims is not deterministic: %q vs %q", first, second)
	}
	h := sha256.New()
	_, _ = io.WriteString(h, base)
	_, _ = io.WriteString(h, "\x00ts2go-shims\x00"+ts2goShimFingerprint())
	_, _ = io.WriteString(h, "\x00ts2go-modules\x00"+ts2goShimDigest())
	if want := hex.EncodeToString(h.Sum(nil)); first != want {
		t.Errorf("cache key does not fold the ts2go require versions: got %q, want %q", first, want)
	}
	// Simulate a version bump: the key must move with the versions.
	saved := ts2goShimDigest
	ts2goShimDigest = func() string { return strings.Repeat("0", 64) }
	t.Cleanup(func() { ts2goShimDigest = saved })
	if changed := hashWithTs2goShims(base); changed == first {
		t.Error("cache key did not change when the ts2go require versions changed")
	}
}

// runCorpusPipeline stages + synthesizes + compiles one entry through the
// selected pipeline and reports the compiler outcome.
func runCorpusPipeline(t *testing.T, cacheRoot, ts2go string, compilerEnv []string, entry corpusEntry, shim bool) corpusOutcome {
	t.Helper()
	workDir := t.TempDir()
	entryRel := stageCorpusEntry(t, workDir, entry)
	t.Setenv(piSDKShimEnv, "0")
	if shim {
		t.Setenv(piSDKShimEnv, "1")
	}
	if err := synthesizePiAPIBridge(workDir, entryRel); err != nil {
		return corpusOutcome{first: "synthesize: " + err.Error()}
	}
	cmd := linkerexec.CommandContext(context.Background(), ts2go,
		"library", workDir, "-o", filepath.Join(workDir, "generated"), "--entry", entryRel)
	cmd.Env = compilerEnv
	out, err := cmd.CombinedOutput()
	genPath := filepath.Join(workDir, "generated", "generated.go")
	gen, _ := os.ReadFile(genPath)
	if err != nil {
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		first := strings.TrimSpace(lines[0])
		if len(lines) > 1 {
			first = first + " | " + strings.TrimSpace(lines[1])
		}
		return corpusOutcome{first: first}
	}
	return corpusOutcome{ok: true, generated: string(gen)}
}

func TestTs2goPiSDKShimCorpus(t *testing.T) {
	if testing.Short() {
		t.Skip("corpus compilation is slow; run without -short")
	}
	// Read the corpus first so a checkout without the vendored pi-dist skips
	// before the slow toolchain extraction.
	entries := ts2goPiCorpusEntries(t)
	cacheRoot := t.TempDir()
	ts2go, err := embeddedTs2goToolchain(cacheRoot)
	if err != nil {
		t.Fatal(err)
	}
	compilerEnv := ts2goCompilerEnvironment(ts2go)

	var regressions, improvements, sharedFailures []string
	for _, entry := range entries {
		t.Run(entry.name, func(t *testing.T) {
			regex := runCorpusPipeline(t, cacheRoot, ts2go, compilerEnv, entry, false)
			shim := runCorpusPipeline(t, cacheRoot, ts2go, compilerEnv, entry, true)
			switch {
			case regex.ok && shim.ok:
				t.Logf("both compile")
			case regex.ok && !shim.ok:
				regressions = append(regressions, fmt.Sprintf("%s: regex ok, shim fails: %s", entry.name, shim.first))
				t.Errorf("shim path regresses %s: %s", entry.name, shim.first)
			case !regex.ok && shim.ok:
				improvements = append(improvements, fmt.Sprintf("%s: regex fails (%s), shim compiles", entry.name, regex.first))
				t.Logf("improvement: %s", improvements[len(improvements)-1])
			default:
				sharedFailures = append(sharedFailures, fmt.Sprintf("%s: both fail (regex: %s; shim: %s)", entry.name, regex.first, shim.first))
				t.Logf("shared failure: %s", sharedFailures[len(sharedFailures)-1])
			}
		})
	}
	t.Logf("corpus summary: %d entries, %d regressions, %d improvements, %d shared failures",
		len(entries), len(regressions), len(improvements), len(sharedFailures))
	for _, line := range regressions {
		t.Errorf("regression: %s", line)
	}
	if len(sharedFailures) > 0 {
		// Not fatal for T12 (the regex pipeline's own failures stay T13 work),
		// but the matrix must stay visible.
		t.Logf("shared failures recorded for T13:\n%s", strings.Join(sharedFailures, "\n"))
	}
}
