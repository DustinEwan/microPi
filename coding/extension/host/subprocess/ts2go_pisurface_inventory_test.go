//go:build !pig_strip_node_extensions

// The execution-measured Pi surface inventory (Track 2 deliverable (a)).
//
// Grep and code-reading disagreed about how much of the Pi.* / UI.* surface
// the ts2go shim leaves unsupported, so this test MEASURES by execution: it
// builds probe extensions that touch every dispatchable member of the shim
// surface, runs them through the real host, and classifies each member by
// what actually happens at runtime:
//
//   SERVED      — the call reached a real bridge and returned.
//   ERRORED     — the call reached the host and failed with a non-unsupported
//                 error (the member is dispatched; the failure is runtime,
//                 e.g. a missing model or a headless UI).
//   UNSUPPORTED — the shim routed the member to __ts2goHost_unsupported.
//
// Three delivery channels, because the surfaces do not all travel the same
// way:
//
//   1. direct members: the probe runs them in a session_start handler and
//      hands the aggregated JSON to ui.notify, which the test UI captures.
//      (Throwing out of a handler PANICS the Go dispatcher and the throw
//      message is lost — measured, not assumed — so the probe never throws.)
//   2. theme.*: the theme proxy only exists inside a registered renderer, so
//      the probe registers one whose body probes all ten members and returns
//      them as render lines; the test invokes it through the loaded
//      extension's MessageRendererFor and renders it.
//   3. shutdown: probed in its own extension because a served shutdown can
//      tear the connection down before the aggregate can be delivered.
//
// NOTE on arrow bodies: every probe callback is function-bodied on purpose.
// The pinned ts2go compiler mis-generates expression-bodied arrows passed as
// arguments inside an event handler (it emits `return tsgo.Completion{...}`
// inside a function declared to return tsgo.Value), which fails the build of
// the generated extension with ten "cannot use tsgo.Completion" errors. That
// is a compiler defect observed while building this probe, not something the
// bridge can fix.
package subprocess

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/MichaelKinsy/PiG/coding/extension"
	"github.com/MichaelKinsy/PiG/coding/extension/host/inproc"
	"github.com/MichaelKinsy/PiG/internal/testbudget"
)

// probeSource exercises the whole shim surface. Members that need arguments
// get the smallest plausible ones; members that mutate host state mutate a
// throwaway test extension's state only. Signatures mirror pi_coding_agent.ts.
const probeSource = `
const DEBUG_STATIC = false;
import { fg, Text, Container, DynamicBorder } from "@mariozechner/pi-coding-agent";

export default function (pi: any): void {
  const out: Record<string, string> = {};
  const probe = (name: string, fn: () => any): void => {
    try {
      const v = fn();
      out[name] = "SERVED" + (v === undefined ? ":undefined" : ":" + typeof v);
    } catch (e: any) {
      const m = e && e.message !== undefined ? String(e.message) : String(e);
      if (m.indexOf("host method unsupported") !== -1) {
        out[name] = "UNSUPPORTED|" + m;
      } else {
        out[name] = "ERRORED|" + m.slice(0, 200);
      }
    }
  };

  // Value stubs: no dispatch path at all. They must not throw; whatever they
  // return is a silent zero value by design (category iii in the inventory).
  probe("stub:fg", function () { return fg("error", "x"); });
  probe("stub:Text", function () { return new Text("x").toString(); });
  probe("stub:Container", function () { const c = new Container(); c.addChild(new Text("x")); return String(c.render(10).length); });
  probe("stub:DynamicBorder", function () { return String(new DynamicBorder().render(10).length); });

  pi.registerMessageRenderer("probe-theme", function (message: any, options: any, theme: any, width: any) {
    const t: Record<string, string> = {};
    const tp = (name: string, fn: () => any): void => {
      try {
        const v = fn();
        t[name] = "SERVED:" + String(v).slice(0, 60);
      } catch (e: any) {
        const m = e && e.message !== undefined ? String(e.message) : String(e);
        t[name] = (m.indexOf("host method unsupported") !== -1 ? "UNSUPPORTED|" : "ERRORED|") + m.slice(0, 200);
      }
    };
    tp("theme.fg", function () { return theme.fg("error", "x"); });
    tp("theme.bg", function () { return theme.bg("userMessageBg", "x"); });
    tp("theme.bold", function () { return theme.bold("x"); });
    tp("theme.italic", function () { return theme.italic("x"); });
    tp("theme.underline", function () { return theme.underline("x"); });
    tp("theme.inverse", function () { return theme.inverse("x"); });
    tp("theme.strikethrough", function () { return theme.strikethrough("x"); });
    tp("theme.style", function () { return theme.style("bold", { bold: true }); });
    tp("theme.getFgAnsi", function () { return theme.getFgAnsi("error"); });
    tp("theme.getBgAnsi", function () { return theme.getBgAnsi("userMessageBg"); });
    try { pi.notify("THEME-BODY-RAN"); } catch (e: any) { }
    if (DEBUG_STATIC) { return ["THEMEPROBE-STATIC"]; }
    return ["THEMEPROBE " + JSON.stringify(t)];
  });
  pi.registerEntryRenderer("probe-entry", function (entry: any, options: any, theme: any, width: any) {
    return ["entry-renderer-reached"];
  });

  pi.on("session_start", function (_event: any, ctx: any) {
    const ui = ctx.ui;
    const sm = ctx.sessionManager;
    const mr = ctx.modelRegistry;
    const fakeModel = { provider: "probe-nonexistent", id: "probe-nonexistent", baseUrl: "", reasoning: false, input: ["text"], cost: { input: 0, output: 0 }, contextWindow: 1, maxTokens: 1 };
    // deliver pushes the aggregate back to the host through a member the test
    // UI captures, because throwing out of a handler panics the dispatcher.
    const deliver = (msg: string): void => {
      try { ui.notify(msg); } catch (e: any) {
        try { ui.setStatus(msg.slice(0, 300)); } catch (e2: any) { }
      }
    };

    // --- UIContext surface ---
    probe("ui.notify", function () { return ui.notify("probe", "info"); });
    probe("ui.setSessionName", function () { return ui.setSessionName("probe-session"); });
    probe("ui.getSessionName", function () { return ui.getSessionName(); });
    probe("ui.elapsedMs", function () { return ui.elapsedMs(); });
    probe("ui.usage", function () { return ui.usage(); });
    probe("ui.setWidget", function () { return ui.setWidget("probe", ["x"]); });
    probe("ui.confirm", function () { return ui.confirm("probe", "probe"); });
    probe("ui.select", function () { return ui.select("probe", ["a", "b"]); });
    probe("ui.custom", function () { return ui.custom(function () { return {}; }, {}); });
    probe("ui.setStatus(key,text)", function () { return ui.setStatus("probe", "x"); });
    probe("ui.setStatus(text)", function () { return ui.setStatus("x"); });
    probe("ui.setEditorText", function () { return ui.setEditorText("probe"); });
    probe("ui.setTitle", function () { return ui.setTitle("probe"); });
    probe("ui.setHiddenThinkingLabel", function () { return ui.setHiddenThinkingLabel("probe"); });
    probe("ui.setWorkingVisible", function () { return ui.setWorkingVisible(true); });
    probe("ui.setWorkingMessage", function () { return ui.setWorkingMessage("probe"); });
    probe("ui.setWorkingIndicator", function () { return ui.setWorkingIndicator({}); });
    probe("ui.setTheme", function () { return ui.setTheme("probe-nonexistent"); });
    probe("ui.setFooter", function () { return ui.setFooter(function (tui: any, theme: any, footerData: any) { return { render: function (width: number) { return [theme.fg("dim", "footer:" + width)]; }, invalidate: function () {} }; }); });
    probe("ui.setHeader", function () { return ui.setHeader(function (tui: any, theme: any) { return { render: function (width: number) { return [theme.fg("accent", "header:" + width)]; }, invalidate: function () {} }; }); });
    probe("ui.setEditorComponent", function () { return ui.setEditorComponent(function () { return { render: function () { return []; }, handleInput: function () { return undefined; } }; }); });
    probe("ui.addAutocompleteProvider", function () { return ui.addAutocompleteProvider(function (current: any) { return {
      triggerCharacters: ["@"],
      getSuggestions: function (lines: string[], line: number, col: number, options: any) { return null; },
      applyCompletion: function (lines: string[], line: number, col: number, item: any, prefix: string) { return { lines: [], cursorLine: line, cursorCol: col }; },
    }; }); });
    probe("ui.editor", function () { return ui.editor("probe", "probe"); });
    probe("ui.input", function () { return ui.input("probe"); });

    // --- Pi (ExtensionAPI) surface ---
    probe("pi.exec", function () { return pi.exec("true", []); });
    probe("pi.sendUserMessage", function () { return pi.sendUserMessage("probe"); });
    probe("pi.sendMessage", function () { return pi.sendMessage({ customType: "probe", content: "probe" }); });
    probe("pi.registerCommand", function () { return pi.registerCommand("probe-cmd", { description: "probe", handler: async function () { return undefined; } }); });
    probe("pi.registerTool", function () { return pi.registerTool({ name: "probe-tool", description: "probe", parameters: {}, execute: async function () { return { content: [] }; } }); });
    probe("pi.unregisterTool", function () { return pi.unregisterTool("probe-tool"); });
    probe("pi.on", function () { return pi.on("probe_event", function () { return undefined; }); });
    probe("pi.notify", function () { return pi.notify("probe"); });
    probe("pi.setWidget", function () { return pi.setWidget("probe", ["x"]); });
    probe("pi.setStatus", function () { return pi.setStatus("probe", "x"); });
    probe("pi.setTitle", function () { return pi.setTitle("probe"); });
    probe("pi.setTheme", function () { return pi.setTheme("probe-nonexistent"); });
    probe("pi.setWorkingIndicator", function () { return pi.setWorkingIndicator({}); });
    probe("pi.setWorkingMessage", function () { return pi.setWorkingMessage("probe"); });
    probe("pi.setWorkingVisible", function () { return pi.setWorkingVisible(true); });
    probe("pi.setThinkingLevel", function () { return pi.setThinkingLevel("off"); });
    probe("pi.getThinkingLevel", function () { return pi.getThinkingLevel(); });
    probe("pi.setLabel", function () { return pi.setLabel("probe-missing-entry", "probe"); });
    probe("pi.getFlag", function () { return pi.getFlag("probe-flag"); });
    probe("pi.getAllTools", function () { return pi.getAllTools(); });
    probe("pi.getActiveTools", function () { return pi.getActiveTools(); });
    probe("pi.setActiveTools", function () { return pi.setActiveTools(["probe-tool"]); });
    probe("pi.getCommands", function () { return pi.getCommands(); });
    probe("pi.getContextUsage", function () { return pi.getContextUsage(); });
    probe("pi.appendEntry", function () { return pi.appendEntry("probe-entry", {}); });
    probe("pi.setModel", function () { return pi.setModel(fakeModel); });
    probe("pi.registerFlag", function () { return pi.registerFlag("probe-flag", { description: "probe", type: "boolean" }); });
    probe("pi.registerShortcut", function () { return pi.registerShortcut("ctrl+shift+f13", { description: "probe", handler: function () { return undefined; } }); });
    probe("pi.registerMessageRenderer", function () { return pi.registerMessageRenderer("probe-msg-2", function (m: any, o: any, t: any, w: any) { return ["x"]; }); });
    probe("pi.registerEntryRenderer", function () { return pi.registerEntryRenderer("probe-entry-2", function (e: any, o: any, t: any, w: any) { return ["x"]; }); });

    // --- Context surface ---
    probe("ctx.hasUI", function () { return ctx.hasUI(); });
    probe("ctx.cwd", function () { return ctx.cwd(); });
    probe("ctx.isIdle", function () { return ctx.isIdle(); });
    probe("ctx.getContextUsage", function () { return ctx.getContextUsage(); });

    // --- SessionManager surface ---
    probe("sm.getCwd", function () { return sm.getCwd(); });
    probe("sm.getSessionDir", function () { return sm.getSessionDir(); });
    probe("sm.getEntries", function () { return sm.getEntries(); });
    probe("sm.getLabel", function () { return sm.getLabel("probe-missing-entry"); });
    probe("sm.getBranch", function () { return sm.getBranch(); });
    probe("sm.getSessionFile", function () { return sm.getSessionFile(); });

    // --- ModelRegistry surface ---
    probe("mr.find", function () { return mr.find("probe-nonexistent", "probe-nonexistent"); });
    probe("mr.streamSimple", function () { return mr.streamSimple(fakeModel, { messages: [{ role: "user", content: "probe" }] }, {}); });
    probe("mr.complete", function () { return mr.complete(fakeModel, { messages: [{ role: "user", content: "probe" }] }, {}); });
    probe("mr.hasConfiguredAuth", function () { return mr.hasConfiguredAuth(fakeModel); });
    probe("mr.getApiKeyAndHeaders", function () { return mr.getApiKeyAndHeaders(fakeModel); });
    probe("mr.refresh", function () { return mr.refresh(); });
    probe("mr.getError", function () { return mr.getError(); });
    probe("mr.getAvailable", function () { return mr.getAvailable(); });

    deliver("PIPROBE " + JSON.stringify(out));
  });
}
`

// shutdownSource probes ctx.shutdown in isolation: a served shutdown may tear
// the connection down, so it cannot share a probe with anything else.
const shutdownSource = `
export default function (pi: any): void {
  pi.on("session_start", function (_event: any, ctx: any) {
    let result = "";
    try {
      ctx.shutdown();
      result = "SHUTDOWNPROBE served:shutdown-returned";
    } catch (e: any) {
      const m = e && e.message !== undefined ? String(e.message) : String(e);
      result = "SHUTDOWNPROBE errored|" + m.slice(0, 200);
    }
    try { ctx.ui.notify(result); } catch (e: any) { }
  });
}
`

// classifyProbeEntry splits one "STATUS|detail" (or "SERVED:kind") entry.
func classifyProbeEntry(name, entry string) (string, string) {
	if i := strings.Index(entry, "|"); i != -1 {
		return entry[:i], entry[i+1:]
	}
	if strings.HasPrefix(entry, "SERVED") {
		if i := strings.Index(entry, ":"); i != -1 {
			return "SERVED", entry[i+1:]
		}
		return "SERVED", ""
	}
	return entry, ""
}

func parseProbeJSON(t *testing.T, text, marker string) map[string]string {
	t.Helper()
	i := strings.Index(text, marker)
	if i == -1 {
		return nil
	}
	rest := text[i+len(marker):]
	if j := strings.IndexAny(rest, "\n"); j != -1 {
		rest = rest[:j]
	}
	var out map[string]string
	if err := json.Unmarshal([]byte(strings.TrimSpace(rest)), &out); err != nil {
		return nil
	}
	return out
}

// loadProbe writes source to disk, loads it through the real host with the
// test UI bridge attached, and returns the loaded extension plus the channel
// that captures ui.notify messages.
func loadProbe(t *testing.T, source string) (*Host, *extension.Extension, *[]string) {
	t.Helper()
	dir := t.TempDir()
	file := dir + "/probe.ts"
	if err := os.WriteFile(file, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	host := NewHost(t.TempDir())
	t.Cleanup(func() { host.Shutdown("test done") })
	ui := newTestUIContext()
	var notified []string
	ui.onNotify = func(msg, level string) { notified = append(notified, msg) }
	bridge := NewUIBridge(func() {})
	bridge.SetUIContext(ui)
	host.SetUIBridge(bridge)
	ext, err := host.Load(testbudget.Context(t), ExtConfig{Name: "surface-probe", Source: file, Enabled: true})
	if err != nil {
		t.Fatalf("loading the ts2go probe extension: %v", err)
	}
	return host, ext, &notified
}

func emitSessionStartCapturingErrors(t *testing.T, ext *extension.Extension) []string {
	t.Helper()
	runner := inproc.NewRunner([]extension.Extension{*ext}, t.TempDir())
	var captured []string
	unsub := runner.AddErrorListener(func(err *extension.ExtensionError) {
		captured = append(captured, err.Error)
	})
	defer unsub()
	_, _ = runner.Emit(testbudget.Context(t), extension.SessionStartEvent{Type: "session_start", Reason: "startup"})
	return captured
}

// TestTs2goPiSurfaceMeasuredInventory is deliverable (a): the measured, not
// estimated, inventory of what the shim surface does at runtime.
func TestTs2goPiSurfaceMeasuredInventory(t *testing.T) {
	_, ext, notified := loadProbe(t, probeSource)
	captured := emitSessionStartCapturingErrors(t, ext)

	var raw string
	for _, c := range *notified {
		if strings.Contains(c, "PIPROBE") {
			raw = c
		}
	}
	if raw == "" {
		for _, c := range captured {
			if strings.Contains(c, "PIPROBE") {
				raw = c
			}
		}
	}
	if raw == "" {
		t.Fatalf("the probe's aggregated result never arrived; notified=%d captured=%d errors: %v", len(*notified), len(captured), captured)
	}
	measured := parseProbeJSON(t, raw, "PIPROBE ")
	if measured == nil {
		limit := len(raw)
		if limit > 2000 {
			limit = 2000
		}
		t.Fatalf("could not parse the probe aggregate from %q", raw[:limit])
	}

	// Members the static map says are unsupported. The measurement must agree;
	// any deviation is a reconciliation finding the inventory reports.
	wantUnsupported := []string{
		"pi.unregisterTool",
	}
	// Members that measure ERRORED with a context-artifact error: they reach a
	// REAL host implementation (the error text proves it — "not_ready: agent
	// session not initialized" comes from the host session state machine, not
	// from the shim), but the headless test harness has no initialized agent
	// session for them. Dispatched, not unsupported.
	wantContextError := map[string]string{
		"pi.sendMessage": "not_ready: agent session not initialized",
		"pi.setModel":    "not ready",
	}
	// Members a faithful implementation exists for or that are pure reads.
	// Everything here must measure SERVED; an ERRORED result means the member
	// is dispatched but fails at runtime, which the inventory records and the
	// wiring phase must judge.
	wantServed := []string{
		"ui.setEditorComponent", "ui.addAutocompleteProvider",
		"ui.setFooter", "ui.setHeader",
		"pi.registerMessageRenderer", "pi.registerEntryRenderer",
		"pi.registerShortcut",
		"pi.exec", "pi.sendUserMessage", "pi.registerCommand", "pi.registerTool", "pi.on", "pi.notify",
		"pi.setWidget", "pi.setStatus", "pi.setTitle", "pi.setTheme",
		"pi.setWorkingIndicator", "pi.setWorkingMessage", "pi.setWorkingVisible",
		"pi.setThinkingLevel", "pi.getThinkingLevel", "pi.getFlag", "pi.getAllTools",
		"pi.getActiveTools", "pi.setActiveTools", "pi.getCommands", "pi.getContextUsage",
		"pi.appendEntry", "pi.registerFlag",
		"ctx.hasUI", "ctx.cwd", "ctx.isIdle", "ctx.getContextUsage",
		"sm.getCwd", "sm.getSessionDir", "sm.getEntries", "sm.getLabel",
		"sm.getBranch", "sm.getSessionFile",
		"mr.find", "mr.hasConfiguredAuth", "mr.getApiKeyAndHeaders", "mr.refresh",
		"mr.getError", "mr.getAvailable",
		"ui.notify", "ui.setSessionName", "ui.getSessionName", "ui.elapsedMs",
		"ui.usage", "ui.setWidget", "ui.confirm", "ui.custom",
		"ui.setEditorText", "ui.setTitle", "ui.setHiddenThinkingLabel",
		"ui.setWorkingVisible", "ui.setWorkingMessage", "ui.setWorkingIndicator",
		"stub:fg", "stub:Text", "stub:Container", "stub:DynamicBorder",
	}

	type row struct{ name, status, detail string }
	rows := make([]row, 0, len(measured))
	for name, entry := range measured {
		status, detail := classifyProbeEntry(name, entry)
		rows = append(rows, row{name, status, detail})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].name < rows[j].name })

	counts := map[string]int{}
	var report strings.Builder
	fmt.Fprintf(&report, "\n=== EXECUTION-MEASURED Pi surface inventory (%d members probed) ===\n", len(rows))
	for _, r := range rows {
		counts[r.status]++
		fmt.Fprintf(&report, "%-32s %-12s %s\n", r.name, r.status, truncateStr(r.detail, 110))
	}
	fmt.Fprintf(&report, "--- direct totals: SERVED=%d ERRORED=%d UNSUPPORTED=%d ---\n",
		counts["SERVED"], counts["ERRORED"], counts["UNSUPPORTED"])

	// Reconcile against the static map.
	var gaps []string
	for _, name := range wantUnsupported {
		entry, ok := measured[name]
		if !ok {
			gaps = append(gaps, fmt.Sprintf("static-unsupported member %q was never probed", name))
			continue
		}
		if status, _ := classifyProbeEntry(name, entry); status != "UNSUPPORTED" {
			gaps = append(gaps, fmt.Sprintf("static-unsupported member %q measured %s", name, entry))
		}
	}
	for _, name := range wantServed {
		entry, ok := measured[name]
		if !ok {
			gaps = append(gaps, fmt.Sprintf("expected-served member %q was never probed", name))
			continue
		}
		if status, _ := classifyProbeEntry(name, entry); status != "SERVED" {
			gaps = append(gaps, fmt.Sprintf("expected-served member %q measured %s", name, entry))
		}
	}
	for name, wantErr := range wantContextError {
		entry, ok := measured[name]
		if !ok {
			gaps = append(gaps, fmt.Sprintf("context-error member %q was never probed", name))
			continue
		}
		status, detail := classifyProbeEntry(name, entry)
		if status != "ERRORED" || !strings.Contains(detail, wantErr) {
			gaps = append(gaps, fmt.Sprintf("context-error member %q measured %s (expected ERRORED containing %q)", name, entry, wantErr))
		}
	}

	// theme.* rides the renderer channel.
	themeRaw := renderProbeTheme(t, ext)
	theme := parseProbeJSON(t, themeRaw, "THEMEPROBE ")
	if theme == nil {
		t.Logf("WARNING: theme proxy probe produced no parseable result: %q (renderer channel problem, recorded as a gap)", truncateStr(themeRaw, 500))
		t.Logf("renderer-channel diagnosis: notified messages seen during the session: %d; entries: %v", len(*notified), truncateList(*notified, 6))
		theme = map[string]string{}
		for _, name := range []string{"theme.fg", "theme.bg", "theme.bold", "theme.italic", "theme.underline", "theme.inverse", "theme.strikethrough", "theme.style", "theme.getFgAnsi", "theme.getBgAnsi"} {
			gaps = append(gaps, fmt.Sprintf("theme member %q never produced a result (renderer returned %q)", name, truncateStr(themeRaw, 80)))
		}
	}
	themeNames := []string{"theme.fg", "theme.bg", "theme.bold", "theme.italic", "theme.underline", "theme.inverse", "theme.strikethrough", "theme.style", "theme.getFgAnsi", "theme.getBgAnsi"}
	fmt.Fprintf(&report, "\n=== EXECUTION-MEASURED theme proxy (%d members) ===\n", len(themeNames))
	themeUnsupported := 0
	// Reconciliation: the static map at probe-authoring time routed ALL 10 theme
	// members to __pi_themeUnsupported -> __ts2goHost_unsupported. Deliverable
	// (b) wired them to __ts2goHost_themeCall -> sdk.Context.UITheme, so the
	// measured expectation is now ZERO unsupported. getFgAnsi/getBgAnsi accept
	// SERVED (a palette is installed) or ERRORED "Unknown theme color" (the
	// headless harness installs no theme loader - host_helpers.go "the host has
	// no theme to load" - and that error IS upstream's own, proving dispatch to
	// the real UITheme.GetFgAnsi/GetBgAnsi); anything else is a gap.
	themeServedWant := map[string]bool{"theme.fg": true, "theme.bg": true, "theme.bold": true, "theme.italic": true, "theme.underline": true, "theme.inverse": true, "theme.strikethrough": true, "theme.style": true}
	for _, name := range themeNames {
		entry, ok := theme[name]
		if !ok {
			gaps = append(gaps, fmt.Sprintf("theme member %q never ran", name))
			continue
		}
		status, detail := classifyProbeEntry(name, entry)
		counts[status]++
		fmt.Fprintf(&report, "%-32s %-12s %s\n", name, status, truncateStr(detail, 110))
		if status == "UNSUPPORTED" {
			themeUnsupported++
			gaps = append(gaps, fmt.Sprintf("theme member %q still routes to unsupported: %s", name, truncateStr(detail, 80)))
			continue
		}
		if themeServedWant[name] {
			if status != "SERVED" {
				gaps = append(gaps, fmt.Sprintf("theme member %q measured %s (expected SERVED): %s", name, status, truncateStr(detail, 80)))
			}
			continue
		}
		// getFgAnsi/getBgAnsi: SERVED or the faithful no-palette error only.
		if status != "SERVED" && !(status == "ERRORED" && strings.Contains(detail, "Unknown theme color")) {
			gaps = append(gaps, fmt.Sprintf("theme member %q measured %s (expected SERVED or 'Unknown theme color'): %s", name, status, truncateStr(detail, 80)))
		}
	}
	fmt.Fprintf(&report, "--- theme totals: UNSUPPORTED=%d/%d ---\n", themeUnsupported, len(themeNames))
	fmt.Fprintf(&report, "=== GRAND TOTALS: SERVED=%d ERRORED=%d UNSUPPORTED=%d (of %d probed) ===\n",
		counts["SERVED"], counts["ERRORED"], counts["UNSUPPORTED"], len(rows)+len(themeNames))
	t.Log("\n" + report.String())

	if len(gaps) > 0 {
		t.Errorf("static/execution reconciliation gaps:\n  %s", strings.Join(gaps, "\n  "))
	}
	if themeUnsupported != 0 {
		t.Errorf("static map at probe-authoring time had all %d theme members unsupported; the theme wiring must serve them, measured %d still unsupported", len(themeNames), themeUnsupported)
	}
	fmt.Printf("FINAL-INVENTORY totals: SERVED=%d ERRORED=%d UNSUPPORTED=%d (of %d probed, theme included)\n",
		counts["SERVED"], counts["ERRORED"], counts["UNSUPPORTED"], len(rows)+len(themeNames))
}

// renderProbeTheme invokes the probe's registered message renderer and returns
// its rendered lines joined, which carry the theme proxy's measured behaviour.
func renderProbeTheme(t *testing.T, ext *extension.Extension) string {
	t.Helper()
	renderer, ok := ext.MessageRendererFor("probe-theme")
	if !ok {
		t.Fatal("the probe's message renderer was never registered")
	}
	comp := renderer(
		extension.CustomMessage{CustomType: "probe-theme", Content: "probe", Display: true},
		extension.MessageRenderOptions{},
		nil, // makeMessageRenderer ignores the Go-side theme; the shim builds its own proxy.
	)
	if comp == nil {
		t.Fatal("MessageRendererFor returned no component")
	}
	// The host hands back a lazy render proxy: Render returns the placeholder
	// on the first frame and the real lines arrive asynchronously over the
	// extension connection (render_proxy.go D647). Poll for the answer.
	fallback := "[probe-theme]"
	deadline := time.Now().Add(8 * time.Second)
	for {
		lines := comp.Render(80)
		if len(lines) > 0 && strings.Join(lines, "\n") != fallback {
			return strings.Join(lines, "\n")
		}
		if time.Now().After(deadline) {
			return strings.Join(lines, "\n")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// TestTs2goShutdownMemberMeasured probes ctx.shutdown in isolation.
func TestTs2goShutdownMemberMeasured(t *testing.T) {
	_, ext, notified := loadProbe(t, shutdownSource)
	captured := emitSessionStartCapturingErrors(t, ext)

	for _, c := range *notified {
		if strings.Contains(c, "SHUTDOWNPROBE") {
			t.Logf("SHUTDOWN member measured: %s", truncateStr(c, 300))
			return
		}
	}
	for _, c := range captured {
		if strings.Contains(c, "SHUTDOWNPROBE") {
			t.Logf("SHUTDOWN member measured: %s", truncateStr(c, 300))
			return
		}
	}
	// No marker: the connection was torn down by the shutdown itself, which is
	// the member working as designed. Distinguish that from "never delivered".
	t.Logf("no SHUTDOWNPROBE marker in %d captured error(s); shutdown likely tore the connection down: %v", len(captured), captured)
}

func truncateStr(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
func truncateList(items []string, n int) []string {
	if len(items) <= n {
		return items
	}
	out := append([]string{}, items[:n]...)
	return append(out, fmt.Sprintf("...(+%d more)", len(items)-n))
}
