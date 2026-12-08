// Command pigallery runs the PiG TypeScript extension gallery corpus:
// every manifest package is installed (npm or git source) into an isolated
// home, validated through `upi install --validate-only --json`, which stages
// the package, compiles it with ts2go, loads the resulting extension binary
// and probes the registration handshake. It writes a per-package diagnostic
// report (JSON + Markdown) classifying failures by phase and TSG code.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

type entry struct {
	Name     string   `json:"name"`
	Version  string   `json:"version,omitempty"`
	Source   string   `json:"source"`
	Features []string `json:"features,omitempty"`
	// ExpectedFailure marks packages whose residual failure is a documented
	// divergence; the gate ignores them but the report still records them.
	ExpectedFailure bool `json:"expectedFailure,omitempty"`
}

type manifest struct {
	Kind    string  `json:"kind"`
	Entries []entry `json:"entries"`
}

type report struct {
	Name      string   `json:"name"`
	Source    string   `json:"source"`
	Version   string   `json:"version,omitempty"`
	Valid     bool     `json:"valid"`
	Registered bool    `json:"registered"`
	Phase     string   `json:"phase,omitempty"`
	Code      string   `json:"code,omitempty"`
	Error     string   `json:"error,omitempty"`
	Tools     []string `json:"tools,omitempty"`
	Commands  []string `json:"commands,omitempty"`
	Handlers  []string `json:"handlers,omitempty"`
	Flags     []string `json:"flags,omitempty"`
	Shortcuts []string `json:"shortcuts,omitempty"`
	Providers []string `json:"providers,omitempty"`
	Duration  string   `json:"duration,omitempty"`
	Expected  bool     `json:"expectedFailure,omitempty"`
	// StderrTail keeps the last lines of build/load output for triage.
	StderrTail string `json:"stderrTail,omitempty"`
}

type summary struct {
	Total      int `json:"total"`
	Valid      int `json:"valid"`
	Registered int `json:"registered"`
	Failed     int `json:"failed"`
	Expected   int `json:"expectedFailures"`
}

type results struct {
	Kind     string    `json:"kind"`
	Summary  summary   `json:"summary"`
	Reports  []report  `json:"reports"`
	PhaseMap map[string]int `json:"phaseCounts"`
	CodeMap  map[string]int `json:"codeCounts"`
}

func main() {
	manifestPath := flag.String("manifest", "test/parity/corpus/gallery/manifest.json", "corpus manifest path")
	upiBin := flag.String("upi-bin", "/tmp/upi", "upi binary to validate with")
	outDir := flag.String("out", "", "write report.json and report.md here")
	timeout := flag.Duration("timeout", 240*time.Second, "per-package validation timeout")
	only := flag.String("only", "", "comma-separated package names to run (default: all)")
	gate := flag.Bool("gate", false, "exit non-zero when an unexpected package fails")
	flag.Parse()

	var man manifest
	data, err := os.ReadFile(*manifestPath)
	if err != nil {
		fatal(err)
	}
	if err := json.Unmarshal(data, &man); err != nil {
		fatal(err)
	}
	entries := man.Entries
	if *only != "" {
		want := map[string]bool{}
		for _, name := range strings.Split(*only, ",") {
			want[strings.TrimSpace(name)] = true
		}
		entries = slices.Clone(entries)
		entries = slices.DeleteFunc(entries, func(e entry) bool { return !want[e.Name] })
	}

	res := results{Kind: "pig-gallery-corpus", PhaseMap: map[string]int{}, CodeMap: map[string]int{}}
	for _, e := range entries {
		start := time.Now()
		rep := runPackage(context.Background(), *upiBin, e, *timeout)
		rep.Duration = time.Since(start).Round(time.Millisecond).String()
		res.Reports = append(res.Reports, rep)
		res.Summary.Total++
		if rep.Valid {
			res.Summary.Valid++
		}
		if rep.Registered {
			res.Summary.Registered++
		}
		if rep.Expected {
			res.Summary.Expected++
		}
		if !rep.Valid && !rep.Expected {
			res.Summary.Failed++
		}
		if rep.Phase != "" {
			res.PhaseMap[rep.Phase]++
		}
		if rep.Code != "" {
			res.CodeMap[rep.Code]++
		}
		fmt.Fprintf(os.Stderr, "%-40s valid=%-5v registered=%-5v phase=%s code=%s\n", e.Name, rep.Valid, rep.Registered, rep.Phase, rep.Code)
	}

	encoded, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		fatal(err)
	}
	if *outDir != "" {
		if err := os.MkdirAll(*outDir, 0o755); err != nil {
			fatal(err)
		}
		if err := os.WriteFile(filepath.Join(*outDir, "report.json"), append(encoded, '\n'), 0o644); err != nil {
			fatal(err)
		}
		if err := os.WriteFile(filepath.Join(*outDir, "report.md"), []byte(markdown(res)), 0o644); err != nil {
			fatal(err)
		}
		fmt.Fprintf(os.Stderr, "gallery corpus: %d/%d registered (%d unexpected failures); report: %s\n",
			res.Summary.Registered, res.Summary.Total, res.Summary.Failed, *outDir)
	} else {
		os.Stdout.Write(encoded)
		os.Stdout.Write([]byte("\n"))
	}
	if *gate && res.Summary.Failed > 0 {
		os.Exit(1)
	}
}

func runPackage(ctx context.Context, upiBin string, e entry, timeout time.Duration) report {
	home, err := os.MkdirTemp("", "pig-gallery-")
	if err != nil {
		fatal(err)
	}
	defer func() { _ = os.RemoveAll(home) }()

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	source := e.Source
	if source == "" {
		source = "npm:" + e.Name
	}
	if e.Version != "" && strings.HasPrefix(source, "npm:") && !strings.Contains(source, "@") {
		source += "@" + e.Version
	}
	cmd := exec.CommandContext(ctx, upiBin, "install", source, "--validate-only", "--json")
	cmd.Env = corpusEnvironment(home)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()

	rep := report{Name: e.Name, Source: source, Version: e.Version, Expected: e.ExpectedFailure}
	// The report is emitted on stdout even for invalid packages; stderr carries build noise.
	var payload struct {
		Valid      bool     `json:"valid"`
		Name       string   `json:"name"`
		Registered bool     `json:"registered"`
		Phase      string   `json:"phase"`
		Code       string   `json:"code"`
		Error      string   `json:"error"`
		Tools      []string `json:"tools"`
		Commands   []string `json:"commands"`
		Handlers   []string `json:"handlers"`
		Flags      []string `json:"flags"`
		Shortcuts  []string `json:"shortcuts"`
		Providers  []string `json:"providers"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil {
		rep.Phase = "output"
		rep.Error = fmt.Sprintf("decode validation output: %v: %s", err, truncate(stdout.String(), 500))
		rep.StderrTail = tail(stderr.String(), 40)
		if ctx.Err() != nil {
			rep.Phase = "timeout"
			rep.Code = "timeout"
			rep.Error = ctx.Err().Error()
		}
		return rep
	}
	rep.Valid = payload.Valid
	rep.Registered = payload.Registered
	rep.Phase = payload.Phase
	rep.Code = payload.Code
	rep.Error = payload.Error
	rep.Tools = payload.Tools
	rep.Commands = payload.Commands
	rep.Handlers = payload.Handlers
	rep.Flags = payload.Flags
	rep.Shortcuts = payload.Shortcuts
	rep.Providers = payload.Providers
	if rep.Error == "" && runErr != nil && ctx.Err() == nil {
		rep.Error = strings.TrimSpace(stderr.String())
		if rep.Error == "" {
			rep.Error = runErr.Error()
		}
	}
	rep.StderrTail = tail(stderr.String(), 40)
	return rep
}

func corpusEnvironment(home string) []string {
	blocked := []string{"ALL_PROXY=", "HTTPS_PROXY=", "HTTP_PROXY=", "all_proxy=", "https_proxy=", "http_proxy=", "HOME=", "PIG_HOME=", "MICROPI_HOME=", "XDG_CONFIG_HOME="}
	env := slices.DeleteFunc(append([]string(nil), os.Environ()...), func(value string) bool {
		return slices.ContainsFunc(blocked, func(prefix string) bool { return strings.HasPrefix(value, prefix) })
	})
	return append(env, "HOME="+home, "PIG_HOME="+filepath.Join(home, ".pig"))
}

func markdown(res results) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# PiG gallery corpus report\n\n")
	fmt.Fprintf(&b, "- total: %d\n- valid: %d\n- registered: %d\n- unexpected failures: %d\n- expected failures: %d\n\n",
		res.Summary.Total, res.Summary.Valid, res.Summary.Registered, res.Summary.Failed, res.Summary.Expected)
	if len(res.PhaseMap) > 0 {
		b.WriteString("## Failure phases\n\n| phase | count |\n|---|---|\n")
		for phase, count := range res.PhaseMap {
			fmt.Fprintf(&b, "| %s | %d |\n", phase, count)
		}
		b.WriteString("\n")
	}
	if len(res.CodeMap) > 0 {
		b.WriteString("## Diagnostic codes\n\n| code | count |\n|---|---|\n")
		for code, count := range res.CodeMap {
			fmt.Fprintf(&b, "| %s | %d |\n", code, count)
		}
		b.WriteString("\n")
	}
	b.WriteString("## Packages\n\n| package | valid | registered | phase | code | error |\n|---|---|---|---|---|---|\n")
	for _, rep := range res.Reports {
		errText := strings.ReplaceAll(truncate(rep.Error, 160), "|", "\\|")
		errText = strings.ReplaceAll(errText, "\n", " ")
		mark := ""
		if rep.Expected {
			mark = " (expected)"
		}
		fmt.Fprintf(&b, "| %s%s | %v | %v | %s | %s | %s |\n", rep.Name, mark, rep.Valid, rep.Registered, rep.Phase, rep.Code, errText)
	}
	return b.String()
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func tail(s string, lines int) string {
	parts := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(parts) > lines {
		parts = parts[len(parts)-lines:]
	}
	return strings.Join(parts, "\n")
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(2)
}

var _ = runtime.GOOS