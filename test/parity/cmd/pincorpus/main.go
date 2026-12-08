// Command pincorpus measures the pinned real-world Pi extension corpus through
// the ts2go install path.
//
// It is the install-side companion to extensioncorpus: instead of validating
// bundled single-file examples, it drives `upi install <spec> --validate-only`
// for the pinned npm packages (test/parity/corpus/issues-65-71/packages.json)
// and the upstream-monorepo git subdirectory sources, then reports which
// extensions fetch, compile to Go, load and register. This is the Phase-0
// baseline harness for "install & run real npm/github Pi extensions natively".
//
// Each package runs in its own isolated agent home so a failed install can
// never touch the developer's real extensions. The npm fetch requires a working
// node/npm; -node-bin prepends a known-good Node distribution to PATH because
// the machine default can be incompatible with the installer's npm.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const defaultPackagesJSON = "test/parity/corpus/issues-65-71/packages.json"

// gitSources are the upstream-monorepo example directories that ship a
// package.json and are therefore installable as git: sources. They exercise
// TS-source compilation plus node_modules staging of real dependencies.
var gitSources = []string{
	"with-deps",
	"gondolin",
	"custom-provider-anthropic",
	"custom-provider-gitlab-duo",
}

const gitRepoBase = "https://github.com/earendil-works/pi.git"

type pinnedPackage struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type result struct {
	Kind       string   `json:"kind"`
	Source     string   `json:"source"`
	Valid      bool     `json:"valid"`
	Registered bool     `json:"registered"`
	Name       string   `json:"name,omitempty"`
	Error      string   `json:"error,omitempty"`
	Tools      []string `json:"tools,omitempty"`
	Commands   []string `json:"commands,omitempty"`
	DurationMS int64    `json:"duration_ms"`
}

func main() {
	pigBin := flag.String("pig-bin", "./upi", "built upi binary")
	out := flag.String("out", "", "write the JSON report here")
	packagesJSON := flag.String("packages", defaultPackagesJSON, "pinned npm packages.json")
	nodeBin := flag.String("node-bin", "", "prepend this Node bin dir to PATH for npm fetches")
	timeout := flag.Duration("timeout", 5*time.Minute, "per-package timeout")
	only := flag.String("only", "", "comma-separated substring filter on the source spec")
	flag.Parse()

	var specs []string
	pkgs, err := loadPackages(*packagesJSON)
	if err != nil {
		fmt.Fprintln(os.Stderr, "read pinned packages:", err)
		os.Exit(2)
	}
	for _, p := range pkgs {
		specs = append(specs, "npm:"+p.Name+"@"+p.Version)
	}
	for _, dir := range gitSources {
		specs = append(specs, "git:"+gitRepoBase+"#subdirectory=packages%2Fcoding-agent%2Fexamples%2Fextensions%2F"+dir)
	}
	if *only != "" {
		wants := strings.Split(*only, ",")
		var filtered []string
		for _, s := range specs {
			for _, w := range wants {
				if strings.Contains(s, strings.TrimSpace(w)) {
					filtered = append(filtered, s)
					break
				}
			}
		}
		specs = filtered
	}

	var results []result
	absPig, err := filepath.Abs(*pigBin)
	if err != nil {
		absPig = *pigBin
	}
	for _, spec := range specs {
		fmt.Fprintf(os.Stderr, "==> %s\n", spec)
		results = append(results, runOne(absPig, spec, *nodeBin, *timeout))
	}

	sort.Slice(results, func(i, j int) bool { return results[i].Source < results[j].Source })
	var valid, registered int
	for _, r := range results {
		if r.Valid {
			valid++
		}
		if r.Registered {
			registered++
		}
	}
	summary := map[string]any{
		"kind":       "pinned-corpus",
		"total":      len(results),
		"valid":      valid,
		"registered": registered,
	}
	report := map[string]any{"summary": summary, "results": results}
	enc, _ := json.MarshalIndent(report, "", "  ")
	if *out != "" {
		if err := os.WriteFile(*out, enc, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "write report:", err)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "pinned corpus: %d/%d valid, %d/%d registered; report: %s\n", valid, len(results), registered, len(results), *out)
	} else {
		os.Stdout.Write(enc)
		os.Stdout.WriteString("\n")
	}
	if registered < len(results) {
		os.Exit(1)
	}
}

func loadPackages(path string) ([]pinnedPackage, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var pkgs []pinnedPackage
	if err := json.Unmarshal(data, &pkgs); err != nil {
		return nil, err
	}
	return pkgs, nil
}

func runOne(pigBin, spec, nodeBin string, timeout time.Duration) result {
	start := time.Now()
	r := result{Kind: "pinned-corpus", Source: spec}

	home, err := os.MkdirTemp("", "pincorpus-home-*")
	if err != nil {
		r.Error = err.Error()
		r.DurationMS = time.Since(start).Milliseconds()
		return r
	}
	defer os.RemoveAll(home)

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, pigBin, "install", spec, "--validate-only", "--json")
	cmd.Dir = home
	env := os.Environ()
	setEnv := func(k, v string) {
		prefix := k + "="
		for i, e := range env {
			if strings.HasPrefix(e, prefix) {
				env[i] = prefix + v
				return
			}
		}
		env = append(env, prefix+v)
	}
	setEnv("HOME", home)
	setEnv("PI_CODING_AGENT_DIR", filepath.Join(home, ".pi", "agent"))
	setEnv("PIG_CODING_AGENT_DIR", filepath.Join(home, ".pig"))
	if nodeBin != "" {
		setEnv("PATH", nodeBin+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	cmd.Env = env
	out, err := cmd.Output()
	r.DurationMS = time.Since(start).Milliseconds()

	var report struct {
		Valid      bool     `json:"valid"`
		Name       string   `json:"name"`
		Registered bool     `json:"registered"`
		Error      string   `json:"error"`
		Tools      []string `json:"tools"`
		Commands   []string `json:"commands"`
	}
	if len(out) > 0 {
		if jerr := json.Unmarshal(out, &report); jerr == nil {
			r.Valid = report.Valid
			r.Registered = report.Registered
			r.Name = report.Name
			r.Error = report.Error
			r.Tools = report.Tools
			r.Commands = report.Commands
			return r
		}
	}
	if err != nil {
		r.Error = strings.TrimSpace(string(out))
		if r.Error == "" {
			r.Error = err.Error()
		}
	}
	return r
}
