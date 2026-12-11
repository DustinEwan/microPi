package subprocess

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTs2goBridgeRewritesNamedAsyncDefaultExport(t *testing.T) {
	dir := t.TempDir()
	entry := "index.ts"
	source := `import type { ExtensionAPI, SlashCommandInfo } from "@earendil-works/pi-coding-agent";
export default async function myExtension(pi: ExtensionAPI): Promise<void> {
  let info: SlashCommandInfo | null = null;
  pi.registerCommand("ping", { description: "ping", handler: async (args, ctx) => { ctx.ui.notify(args, "info"); } });
}
`
	if err := os.WriteFile(filepath.Join(dir, entry), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := synthesizePiAPIBridge(dir, entry); err != nil {
		t.Fatalf("synthesizePiAPIBridge: %v", err)
	}

	staged := readBridgeFile(t, dir, entry)
	if strings.Contains(staged, "export default") {
		t.Fatalf("staged source still has a default export:\n%s", staged)
	}
	if !strings.Contains(staged, "const __pi_extension = async function myExtension(") {
		t.Fatalf("named async factory was not bound:\n%s", staged)
	}
	if !strings.HasSuffix(strings.TrimSpace(staged), "export function Event(): void { __ts2goHost_dispatchEvent(); }") {
		t.Fatalf("staged source does not end with Register/Command/Event exports")
	}

	cfg := readBridgeConfig(t, dir)
	if cfg["register"] != "Register" {
		t.Fatalf("register = %v, want Register", cfg["register"])
	}
	aliases, ok := cfg["moduleAliases"].(map[string]any)
	if !ok || aliases["@earendil-works/pi-coding-agent"] != "__pi_coding_agent.ts" {
		t.Fatalf("moduleAliases = %v", cfg["moduleAliases"])
	}
	decls, ok := cfg["hostDeclarations"].(map[string]any)
	if !ok {
		t.Fatalf("hostDeclarations missing: %v", cfg)
	}
	for _, name := range []string{"registerCommandHandler", "registerToolHandler", "registerEventHandler", "notify", "sessionEntries", "agentUsage", "setSessionName"} {
		if _, ok := decls[name]; !ok {
			t.Errorf("hostDeclarations missing %q", name)
		}
	}
	for _, name := range []string{"registerCommandHandler", "registerToolHandler", "registerEventHandler"} {
		decl, ok := decls[name].(map[string]any)
		if !ok || decl["callbackOwner"] != "caller" {
			t.Errorf("hostDeclarations[%q] = %v, want caller-owned callback", name, decls[name])
		}
	}

	if strings.Count(staged, "__ts2goHost_") > len(decls)*2 {
		t.Fatalf("staged source uses more host calls than the config declares: %d calls, %d declarations", strings.Count(staged, "__ts2goHost_"), len(decls))
	}
}

func TestTs2goBridgeTypeImportsWithAliasesAndValueStubs(t *testing.T) {
	dir := t.TempDir()
	entry := "index.ts"
	source := `import type { ExtensionAPI, SlashCommandInfo as Info } from "@earendil-works/pi-coding-agent";
import type { Component } from "@earendil-works/pi-tui";
import type { Model } from "@earendil-works/pi-ai";
import { getAgentDir, truncateHead, createBashTool, Text } from "@earendil-works/pi-coding-agent";

export default function (pi: ExtensionAPI): void {
  let info: Info | null = null;
  let component: Component | null = null;
  let model: Model | null = null;
  const dir = getAgentDir();
  const text = truncateHead(dir, 5);
  const tool = createBashTool(dir, {});
  const widget = new Text(text);
}
`
	if err := os.WriteFile(filepath.Join(dir, entry), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := synthesizePiAPIBridge(dir, entry); err != nil {
		t.Fatalf("synthesizePiAPIBridge: %v", err)
	}

	staged := readBridgeFile(t, dir, entry)
	for _, spec := range []string{"@earendil-works/pi-coding-agent", "@earendil-works/pi-tui", "@earendil-works/pi-ai"} {
		if strings.Contains(staged, spec) {
			t.Errorf("staged source still imports %q", spec)
		}
	}
	cfg := readBridgeConfig(t, dir)
	aliases, ok := cfg["moduleAliases"].(map[string]any)
	if !ok {
		t.Fatalf("moduleAliases missing: %v", cfg)
	}
	want := map[string]string{
		"@earendil-works/pi-coding-agent": "__pi_coding_agent.ts",
		"@earendil-works/pi-tui":          "__pi_tui.ts",
		"@earendil-works/pi-ai":           "__pi_ai.ts",
	}
	for spec, target := range want {
		if aliases[spec] != target {
			t.Errorf("moduleAliases[%q] = %v, want %q", spec, aliases[spec], target)
		}
	}
	agentStub := readBridgeFile(t, dir, "__pi_coding_agent.ts")
	for _, want := range []string{"export interface ExtensionAPI", "export type SlashCommandInfo = any;", "__ts2goHost_homedir", "export function truncateHead", "export function createBashTool", "export function __pi_Text"} {
		if !strings.Contains(agentStub, want) {
			t.Errorf("ambient coding-agent stub missing %q", want)
		}
	}
	tuiStub := readBridgeFile(t, dir, "__pi_tui.ts")
	if !strings.Contains(tuiStub, "export type Component = any;") {
		t.Errorf("ambient tui stub missing Component type: %s", tuiStub)
	}
	aiStub := readBridgeFile(t, dir, "__pi_ai.ts")
	if !strings.Contains(aiStub, "export type Model<T = any, R = any, S = any> = any;") {
		t.Errorf("ambient ai stub missing Model type: %s", aiStub)
	}
	decls, ok := cfg["hostDeclarations"].(map[string]any)
	if !ok {
		t.Fatalf("hostDeclarations missing: %v", cfg)
	}
	for _, name := range []string{"homedir", "fetchText", "readFile"} {
		if _, ok := decls[name]; !ok {
			t.Errorf("hostDeclarations missing %q used by ambient value stubs", name)
		}
	}
}

func TestTs2goBridgeShimMethodCallsDeclaredHostFunction(t *testing.T) {
	dir := t.TempDir()
	entry := "index.ts"
	if err := os.WriteFile(filepath.Join(dir, entry), []byte("export default function (pi: any): void {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := synthesizePiAPIBridge(dir, entry); err != nil {
		t.Fatalf("synthesizePiAPIBridge: %v", err)
	}

	staged := readBridgeFile(t, dir, entry)
	if !strings.Contains(staged, "getEntries(): any[] { return JSON.parse(__ts2goHost_sessionEntries()); }") {
		t.Fatalf("session manager shim does not call host sessionEntries")
	}
	if !strings.Contains(staged, "setSessionName(name: string): void { __ts2goHost_setSessionName(name); }") {
		t.Fatalf("UI shim does not call host setSessionName")
	}
	if !strings.Contains(staged, "declare const performance: { now(): number };") {
		t.Fatalf("staged source does not declare ambient performance")
	}
	cfg := readBridgeConfig(t, dir)
	decls, ok := cfg["hostDeclarations"].(map[string]any)
	if !ok {
		t.Fatalf("hostDeclarations missing: %v", cfg)
	}
	for _, name := range []string{"sessionEntries", "setSessionName", "getSessionName", "confirm", "customTui", "hasUI", "agentElapsedMs", "agentUsage", "exec", "fetchText", "pathResolve", "performanceNow"} {
		decl, ok := decls[name].(map[string]any)
		if !ok || !strings.HasPrefix(decl["ts"].(string), "declare function __ts2goHost_"+name+"(") {
			t.Errorf("hostDeclarations[%q] = %v", name, decls[name])
		}
	}
}

// TestTs2goBridgeHostMethodBridges covers the T32 bucket-A shim: the host
// methods added to the piAPIShim classes must (a) appear in the staged source
// and (b) be extracted into hostDeclarations so the compiler resolves them.
func TestTs2goBridgeHostMethodBridges(t *testing.T) {
	dir := t.TempDir()
	entry := "index.ts"
	if err := os.WriteFile(filepath.Join(dir, entry), []byte("export default function (pi: any): void {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := synthesizePiAPIBridge(dir, entry); err != nil {
		t.Fatalf("synthesizePiAPIBridge: %v", err)
	}

	staged := readBridgeFile(t, dir, entry)
	for _, want := range []string{
		"setStatus(key: string, text?: string): void",
		"setEditorText(text: string): void",
		"setTitle(title: string): void",
		"setHiddenThinkingLabel(label: string): void",
		"setWorkingVisible(visible: boolean): void",
		"setWorkingMessage(message: string): void",
		"setWorkingIndicator(options: any): void",
		"setTheme(theme: string): boolean",
		"isIdle(): boolean",
		"shutdown(): void",
		"getContextUsage(): any",
		"getBranch(): any[]",
		"getSessionFile(): string",
		"setThinkingLevel(level: string): void",
		"getThinkingLevel(): string",
		"setLabel(entryID: string, label: string): void",
		"getFlag(name: string): any",
		"getAllTools(): any[]",
		"getActiveTools(): any[]",
		"getCommands(): any[]",
		"appendEntry(customType: string, data?: any): void",
		"setActiveTools(tools: string[]): void",
		"setModel(model: any): boolean",
		"complete(model: any, request: any, options?: any): any",
		"hasConfiguredAuth(model: any): boolean",
	} {
		if !strings.Contains(staged, want) {
			t.Errorf("staged shim missing method %q", want)
		}
	}

	cfg := readBridgeConfig(t, dir)
	decls, ok := cfg["hostDeclarations"].(map[string]any)
	if !ok {
		t.Fatalf("hostDeclarations missing: %v", cfg)
	}
	for _, name := range []string{
		"setStatus", "clearStatus", "setEditorText", "setTitle", "setHiddenThinkingLabel",
		"setWorkingVisible", "setWorkingMessage", "setWorkingIndicator", "setTheme",
		"isIdle", "shutdown", "getContextUsage", "sessionBranch", "sessionFile",
		"setThinkingLevel", "getThinkingLevel", "setLabel", "getFlag", "getAllTools",
		"getActiveTools", "getCommands", "appendEntry", "setActiveTools", "setModel",
		"modelComplete", "hasConfiguredAuth", "unsupported",
	} {
		decl, ok := decls[name].(map[string]any)
		if !ok || !strings.HasPrefix(decl["ts"].(string), "declare function __ts2goHost_"+name+"(") {
			t.Errorf("hostDeclarations[%q] = %v", name, decls[name])
		}
	}
}

func TestTs2goBridgeGenericToolDefinitionIsTypeOnly(t *testing.T) {
	dir := t.TempDir()
	entry := "index.ts"
	source := `import type { ExtensionAPI, ToolDefinition } from "@earendil-works/pi-coding-agent";
export default function (pi: ExtensionAPI): void {
  const tool: ToolDefinition<any, string> = { name: "t", description: "d", parameters: {}, execute: () => ({}) };
  pi.registerTool(tool);
}
`
	writeBridgeSource(t, dir, entry, source)
	if err := synthesizePiAPIBridge(dir, entry); err != nil {
		t.Fatalf("synthesizePiAPIBridge: %v", err)
	}
	staged := readBridgeFile(t, dir, entry)
	if !strings.Contains(staged, "ToolDefinition<any, string>") {
		t.Errorf("staged source dropped the generic tool annotation:\n%s", staged)
	}
	stub := readBridgeFile(t, dir, "__pi_coding_agent.ts")
	if !strings.Contains(stub, "export type ToolDefinition<T = any, R = any, S = any> = any;") {
		t.Errorf("generic ToolDefinition alias missing from stub:\n%s", stub)
	}
	for _, forbidden := range []string{"class ToolDefinition", "function ToolDefinition", "const ToolDefinition"} {
		if strings.Contains(stub, forbidden) {
			t.Errorf("type-only alias synthesized a runtime value %q", forbidden)
		}
	}
}

func TestTs2goBridgeTypeValueImportYieldsSchema(t *testing.T) {
	dir := t.TempDir()
	entry := "index.ts"
	source := `import { Type } from "@earendil-works/pi-ai";
import type { ExtensionAPI } from "@earendil-works/pi-coding-agent";
export default function (pi: ExtensionAPI): void {
  pi.registerTool({ name: "hello", description: "hi", parameters: Type.Object({ name: Type.String({ description: "who" }) }), execute: () => ({}) });
}
`
	writeBridgeSource(t, dir, entry, source)
	if err := synthesizePiAPIBridge(dir, entry); err != nil {
		t.Fatalf("synthesizePiAPIBridge: %v", err)
	}
	staged := readBridgeFile(t, dir, entry)
	if !strings.Contains(staged, "__pi_schema.Object({ name: __pi_schema.String(") {
		t.Errorf("Type value import was not rewritten:\n%s", staged)
	}
	if !strings.Contains(staged, "__pi_schema.Object({ name: __pi_schema.String(") {
		t.Errorf("schema calls were not rewritten:\n%s", staged)
	}
	stub := readBridgeFile(t, dir, "__pi_ai.ts")
	for _, want := range []string{"export const __pi_schema", "Object(x: any): any { return x; }", `type: "string"`} {
		if !strings.Contains(stub, want) {
			t.Errorf("Type stub missing %q:\n%s", want, stub)
		}
	}
}

func TestTs2goBridgeNodeBuiltinImportsUseHostShims(t *testing.T) {
	dir := t.TempDir()
	entry := "index.ts"
	source := `import { readFile, writeFile } from "node:fs/promises";
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import { homedir } from "node:os";
import * as path from "node:path";
import { Buffer } from "node:buffer";
export default function (pi: any): void {
  pi.registerCommand("fs", { description: "fs", handler: () => {
    readFile("/a"); writeFile("/a", "b");
    existsSync("/a"); readFileSync("/a"); writeFileSync("/a", "b");
    homedir(); path.basename("/a/b"); path.join("/a", "b"); path.resolve("/a", "b"); path.isAbsolute("/a");
    Buffer.from("hi", "base64").toString("utf8");
}
`
	writeBridgeSource(t, dir, entry, source)
	if err := synthesizePiAPIBridge(dir, entry); err != nil {
		t.Fatalf("synthesizePiAPIBridge: %v", err)
	}
	staged := readBridgeFile(t, dir, entry)
	for _, spec := range []string{"node:fs", "node:fs/promises", "node:os", "node:path", "node:buffer"} {
		if strings.Contains(staged, `from "`+spec+`"`) {
			t.Errorf("staged source still imports %q", spec)
		}
	}
	if !strings.Contains(staged, "__pi_bufferFromBase64(\"hi\")") {
		t.Errorf("Buffer base64 call was not redirected:\n%s", staged)
	}
	cfg := readBridgeConfig(t, dir)
	aliases, ok := cfg["moduleAliases"].(map[string]any)
	if !ok {
		t.Fatalf("moduleAliases missing: %v", cfg)
	}
	for spec, target := range map[string]string{
		"node:fs": "__pi_node_fs.ts", "node:fs/promises": "__pi_node_fs_promises.ts",
		"node:os": "__pi_node_os.ts", "node:path": "__pi_node_path.ts", "node:buffer": "__pi_node_buffer.ts",
	} {
		if aliases[spec] != target {
			t.Errorf("moduleAliases[%q] = %v, want %q", spec, aliases[spec], target)
		}
	}
	for name, stubFile := range map[string]string{
		"__ts2goHost_fileExists": "__pi_node_fs.ts", "__ts2goHost_homedir": "__pi_node_os.ts",
		"__ts2goHost_pathResolve": "__pi_node_path.ts", "__ts2goHost_writeFile": "__pi_node_fs_promises.ts",
	} {
		if !strings.Contains(readBridgeFile(t, dir, stubFile), name) {
			t.Errorf("node stub %s does not use %s", stubFile, name)
		}
	}
	if !strings.Contains(readBridgeFile(t, dir, "__pi_node_buffer.ts"), "export function toBase64") {
		t.Errorf("buffer shim does not provide Base64 encoding")
	}
	decls, ok := cfg["hostDeclarations"].(map[string]any)
	if !ok {
		t.Fatalf("hostDeclarations missing: %v", cfg)
	}
	for _, name := range []string{"readFile", "writeFile", "fileExists", "homedir", "basename", "join", "pathResolve", "pathIsAbsolute"} {
		if _, ok := decls[name]; !ok {
			t.Errorf("hostDeclarations missing node shim call %q", name)
		}
	}
}

func TestTs2goBridgeChildProcessBuiltinImportUseHostShim(t *testing.T) {
	dir := t.TempDir()
	entry := "index.ts"
	source := `import { execSync, execFileSync, spawnSync } from "node:child_process";
export default function (pi: any): void {
  pi.registerCommand("cp", { description: "cp", handler: () => {
    execSync("echo hi"); execFileSync("echo", ["hi"]); spawnSync("echo", ["hi"]);
  } });
}
`
	writeBridgeSource(t, dir, entry, source)
	if err := synthesizePiAPIBridge(dir, entry); err != nil {
		t.Fatalf("synthesizePiAPIBridge: %v", err)
	}
	staged := readBridgeFile(t, dir, entry)
	if strings.Contains(staged, `from "node:child_process"`) {
		t.Errorf("staged source still imports node:child_process")
	}
	cfg := readBridgeConfig(t, dir)
	aliases, ok := cfg["moduleAliases"].(map[string]any)
	if !ok {
		t.Fatalf("moduleAliases missing: %v", cfg)
	}
	if aliases["node:child_process"] != "__pi_node_child_process.ts" {
		t.Errorf("moduleAliases[node:child_process] = %v, want __pi_node_child_process.ts", aliases["node:child_process"])
	}
	for _, name := range []string{"__ts2goHost_execSync", "__ts2goHost_execFileSync", "__ts2goHost_spawnSync"} {
		if !strings.Contains(readBridgeFile(t, dir, "__pi_node_child_process.ts"), name) {
			t.Errorf("child_process stub does not use %s", name)
		}
	}
}

func TestTs2goBridgeCryptoBuiltinImportUseHostShim(t *testing.T) {
	dir := t.TempDir()
	entry := "index.ts"
	source := `import { createHash, createHmac, randomUUID, randomBytes, randomInt, timingSafeEqual } from "node:crypto";
export default function (pi: any): void {
  pi.registerCommand("cx", { description: "cx", handler: () => {
    createHash("sha256").update("x").digest("hex");
    createHmac("sha256", "k").update("x").digest("hex");
    randomUUID(); randomBytes(8).toString("hex"); randomInt(1, 9); timingSafeEqual("a", "a");
  } });
}
`
	writeBridgeSource(t, dir, entry, source)
	if err := synthesizePiAPIBridge(dir, entry); err != nil {
		t.Fatalf("synthesizePiAPIBridge: %v", err)
	}
	staged := readBridgeFile(t, dir, entry)
	if strings.Contains(staged, `from "node:crypto"`) {
		t.Errorf("staged source still imports node:crypto")
	}
	cfg := readBridgeConfig(t, dir)
	aliases, ok := cfg["moduleAliases"].(map[string]any)
	if !ok {
		t.Fatalf("moduleAliases missing: %v", cfg)
	}
	if aliases["node:crypto"] != "__pi_node_crypto.ts" {
		t.Errorf("moduleAliases[node:crypto] = %v, want __pi_node_crypto.ts", aliases["node:crypto"])
	}
	stub := readBridgeFile(t, dir, "__pi_node_crypto.ts")
	for _, name := range []string{"__ts2goHost_hash", "__ts2goHost_hmac", "__ts2goHost_randomUUID", "__ts2goHost_randomBytesHex", "__ts2goHost_randomInt", "__ts2goHost_timingSafeEqual"} {
		if !strings.Contains(stub, name) {
			t.Errorf("crypto stub does not use %s", name)
		}
	}
}

func TestTs2goBridgeBareNodeBuiltinAlias(t *testing.T) {
	dir := t.TempDir()
	entry := "index.ts"
	source := `import * as fs from "fs";
import * as path from "path";
import { createHash } from "crypto";
export default function (pi: any): void {
  pi.registerCommand("bare", { description: "bare", handler: () => {
    fs.existsSync("/tmp");
    path.join("a", "b");
    createHash("sha256").update("x").digest("hex");
  } });
}
`
	writeBridgeSource(t, dir, entry, source)
	if err := synthesizePiAPIBridge(dir, entry); err != nil {
		t.Fatalf("synthesizePiAPIBridge: %v", err)
	}
	staged := readBridgeFile(t, dir, entry)
	if strings.Contains(staged, `from "fs"`) || strings.Contains(staged, `from "crypto"`) || strings.Contains(staged, `from "path"`) {
		t.Errorf("staged source still imports bare fs/path/crypto")
	}
	cfg := readBridgeConfig(t, dir)
	aliases, ok := cfg["moduleAliases"].(map[string]any)
	if !ok {
		t.Fatalf("moduleAliases missing: %v", cfg)
	}
	for spec, want := range map[string]string{"fs": "__pi_node_fs.ts", "path": "__pi_node_path.ts", "crypto": "__pi_node_crypto.ts"} {
		if aliases[spec] != want {
			t.Errorf("moduleAliases[%q] = %v, want %q", spec, aliases[spec], want)
		}
	}
}

func TestTs2goBridgeSchemaStubHasTypeBoxMethods(t *testing.T) {
	// The TypeBox builder surface pi extensions rely on (Type.Object/String/
	// Optional/...). Each method must exist on both the ambient __pi_Schema and
	// the pi-ai __pi_SchemaImpl or ts2go reports TSG3002 for the member.
	methods := []string{
		"Optional(x: any): any",
		"Nullable(x: any): any",
		"Number(x?: any): any",
		"Integer(x?: any): any",
		"Boolean(x?: any): any",
		"Array(x: any): any",
		"Union(...args: any[]): any",
		"Intersect(...args: any[]): any",
		"Record(...args: any[]): any",
		"Literal(...args: any[]): any",
		"Enum(x: any): any",
		"Tuple(...args: any[]): any",
		"Partial(x: any): any",
		"Pick(x: any, ...args: any[]): any",
		"Omit(x: any, ...args: any[]): any",
	}
	for _, m := range methods {
		if !strings.Contains(piAPIShim, m) {
			t.Errorf("piAPIShim __pi_Schema missing method %q", m)
		}
		if !strings.Contains(piTypeStub, m) {
			t.Errorf("piTypeStub __pi_SchemaImpl missing method %q", m)
		}
	}
}

func TestTs2goBridgePerformanceNowAlias(t *testing.T) {
	dir := t.TempDir()
	entry := "index.ts"
	source := `export default function (pi: any): void {
  pi.registerTool({ name: "clock", description: "clock", execute: () => performance.now() });
}
`
	writeBridgeSource(t, dir, entry, source)
	if err := synthesizePiAPIBridge(dir, entry); err != nil {
		t.Fatalf("synthesizePiAPIBridge: %v", err)
	}
	staged := readBridgeFile(t, dir, entry)
	if !strings.Contains(staged, "declare const performance: { now(): number };") {
		t.Errorf("performance is not a declared ambient global:\n%s", staged)
	}
	if strings.Contains(staged, "performance.now()") {
		t.Errorf("performance.now call was not rewritten to host alias:\n%s", staged)
	}
	if !strings.Contains(staged, "__ts2goHost_performanceNow()") {
		t.Errorf("host performanceNow call missing:\n%s", staged)
	}
	decls, ok := readBridgeConfig(t, dir)["hostDeclarations"].(map[string]any)
	if !ok {
		t.Fatal("hostDeclarations missing")
	}
	if _, ok := decls["performanceNow"]; !ok {
		t.Error("hostDeclarations missing performanceNow")
	}
}

func TestTs2goBridgeRewritesToolObjectExecuteMethod(t *testing.T) {
	dir := t.TempDir()
	entry := "index.ts"
	source := `export default function (pi: any): void {
  pi.registerTool({
    name: "greet", description: "greet", parameters: {},
    async execute(id, params) { return { content: [{ type: "text", text: id + params.name }] }; },
  });
}
`
	writeBridgeSource(t, dir, entry, source)
	if err := synthesizePiAPIBridge(dir, entry); err != nil {
		t.Fatalf("synthesizePiAPIBridge: %v", err)
	}
	staged := readBridgeFile(t, dir, entry)
	if !strings.Contains(staged, "execute: async (id, params) => {") {
		t.Errorf("object method was not rewritten to a property assignment:\n%s", staged)
	}
	if strings.Contains(staged, "async execute(id, params)") {
		t.Errorf("staged source still has object method syntax:\n%s", staged)
	}
}

func TestTs2goBridgeGenericUICustomReturnsAny(t *testing.T) {
	dir := t.TempDir()
	entry := "index.ts"
	source := `export default function (pi: any): void {
  pi.registerCommand("pick", { description: "pick", handler: (args, ctx) => {
    ctx.ui.custom<string>((tui, theme, kb, done) => ({ render: () => {}, handleInput: () => {} }), { overlay: true });
  } });
}
`
	writeBridgeSource(t, dir, entry, source)
	if err := synthesizePiAPIBridge(dir, entry); err != nil {
		t.Fatalf("synthesizePiAPIBridge: %v", err)
	}
	staged := readBridgeFile(t, dir, entry)
	if strings.Contains(staged, "custom<T = any>") {
		t.Errorf("shim UI.custom is still generic:\n%s", staged)
	}
	if !strings.Contains(staged, "custom(factory: (...args: any[]) => any, opts?: any): any") {
		t.Errorf("shim UI.custom does not accept untyped calls:\n%s", staged)
	}
	if !strings.Contains(staged, "ctx.ui.custom((") || strings.Contains(staged, "ctx.ui.custom<") {
		t.Errorf("generic ui.custom call was not lowered:\n%s", staged)
	}
}

func TestTs2goBridgeShimAvoidsToolDefinitionCollision(t *testing.T) {
	dir := t.TempDir()
	source := `import type { ExtensionAPI, ToolDefinition } from "@earendil-works/pi-coding-agent";
export default function (pi: ExtensionAPI): void {
  const tool: ToolDefinition<any, string> = { name: "t", description: "d", parameters: {}, execute: () => ({}) };
  pi.registerTool(tool);
}
`
	writeBridgeSource(t, dir, "index.ts", source)
	if err := synthesizePiAPIBridge(dir, "index.ts"); err != nil {
		t.Fatalf("synthesizePiAPIBridge: %v", err)
	}
	staged := readBridgeFile(t, dir, "index.ts")
	if strings.Contains(staged, "type ToolDefinition =") {
		t.Errorf("shim still declares a local ToolDefinition:\n%s", staged)
	}
	if !strings.Contains(staged, "registerTool(tool: { name?: string; description: string; parameters?: any; execute: (...args: any[]) => any }): void") {
		t.Errorf("registerTool does not accept generic tool shapes:\n%s", staged)
	}
	stub := readBridgeFile(t, dir, "__pi_coding_agent.ts")
	if !strings.Contains(stub, "export type ToolDefinition<T = any, R = any, S = any> = any;") {
		t.Errorf("generic imported alias missing:\n%s", stub)
	}
}

func TestTs2goBridgeErasesUICustomTypeArguments(t *testing.T) {
	dir := t.TempDir()
	source := `export default function (pi: any): void {
  pi.registerCommand("pick", { description: "pick", handler: (args, ctx) => {
    ctx.ui.custom<void>(() => ({ render: () => {}, handleInput: () => {} }));
    ctx.ui.custom<string>(() => ({ render: () => {} }), { overlay: true });
  } });
}
`
	writeBridgeSource(t, dir, "index.ts", source)
	if err := synthesizePiAPIBridge(dir, "index.ts"); err != nil {
		t.Fatalf("synthesizePiAPIBridge: %v", err)
	}
	staged := readBridgeFile(t, dir, "index.ts")
	if strings.Contains(staged, "ui.custom<") {
		t.Errorf("staged source still has generic ui.custom calls:\n%s", staged)
	}
	if strings.Count(staged, "ctx.ui.custom(") != 2 {
		t.Errorf("expected two erased ui.custom calls:\n%s", staged)
	}
}

func TestTs2goBridgeSynthesizesTUIBundledValues(t *testing.T) {
	dir := t.TempDir()
	source := `import { DynamicBorder, type ExtensionAPI } from "@earendil-works/pi-coding-agent";
import { Container, hyperlink, Text } from "@earendil-works/pi-tui";
export default function (pi: ExtensionAPI): void {
  const border = new DynamicBorder((s: string) => s);
  const container = new Container();
  container.addChild(border);
  container.addChild(new Text(hyperlink("x", "y"), 1, 0));
}
`
	writeBridgeSource(t, dir, "index.ts", source)
	if err := synthesizePiAPIBridge(dir, "index.ts"); err != nil {
		t.Fatalf("synthesizePiAPIBridge: %v", err)
	}
	staged := readBridgeFile(t, dir, "index.ts")
	for _, want := range []string{`__pi_DynamicBorder(`, `__pi_Container()`, `__pi_Text(`} {
		if !strings.Contains(staged, want) {
			t.Errorf("staged source missing factory call %q:\n%s", want, staged)
		}
	}
	agent := readBridgeFile(t, dir, "__pi_coding_agent.ts")
	if !strings.Contains(agent, "export function __pi_DynamicBorder(format?: (s: string) => string): any") {
		t.Errorf("DynamicBorder factory missing from coding-agent module:\n%s", agent)
	}
	if strings.Contains(agent, "export type DynamicBorder = any;") {
		t.Errorf("imported DynamicBorder was synthesized as a type only:\n%s", agent)
	}
	tui := readBridgeFile(t, dir, "__pi_tui.ts")
	for _, want := range []string{"export function __pi_Text(", "export function __pi_Container(", "export function hyperlink("} {
		if !strings.Contains(tui, want) {
			t.Errorf("tui stub missing %q:\n%s", want, tui)
		}
	}
}

func TestTs2goBridgeRewritesErrorConstruction(t *testing.T) {
	dir := t.TempDir()
	source := `export default function (pi: any): void {
  pi.registerCommand("fail", { description: "fail", handler: () => {
    throw new Error("boom");
    throw new Error(` + "`bad ${1}`" + `);
  } });
}
`
	writeBridgeSource(t, dir, "index.ts", source)
	if err := synthesizePiAPIBridge(dir, "index.ts"); err != nil {
		t.Fatalf("synthesizePiAPIBridge: %v", err)
	}
	staged := readBridgeFile(t, dir, "index.ts")
	if !strings.Contains(staged, "class __PiError {\n  message: string;\n  constructor(message: string) { this.message = message; }\n}") {
		t.Errorf("shim does not declare a plain local error class that keeps its message:\n%s", staged)
	}
	if !strings.Contains(staged, "new __PiError(\"boom\")") {
		t.Errorf("Error construction was not rewritten:\n%s", staged)
	}
	if strings.Contains(staged, "new Error(") {
		t.Errorf("staged source still constructs Error:\n%s", staged)
	}
}

func TestTs2goBridgeFsReadStubsAcceptEncoding(t *testing.T) {
	dir := t.TempDir()
	source := `import { readFile, writeFile } from "node:fs/promises";
import { readFileSync } from "node:fs";
export default function (pi: any): void {
  pi.registerCommand("fs", { description: "fs", handler: () => {
    readFile("/a", "utf8"); writeFile("/a", "b");
    readFileSync("/b", "utf8");
  } });
}
`
	writeBridgeSource(t, dir, "index.ts", source)
	if err := synthesizePiAPIBridge(dir, "index.ts"); err != nil {
		t.Fatalf("synthesizePiAPIBridge: %v", err)
	}
	for file, want := range map[string]string{
		"__pi_node_fs.ts":          "export function readFileSync(path: string, encoding?: string): string",
		"__pi_node_fs_promises.ts": "export function readFile(path: string, encoding?: string): string",
	} {
		stub := readBridgeFile(t, dir, file)
		if !strings.Contains(stub, want) {
			t.Errorf("%s missing %q:\n%s", file, want, stub)
		}
	}
	staged := readBridgeFile(t, dir, "index.ts")
	if !strings.Contains(staged, `readFile("/a", "utf8")`) {
		t.Error("two-argument readFile call was dropped")
	}
	if !strings.Contains(staged, `readFileSync("/b", "utf8")`) {
		t.Error("two-argument readFileSync call was dropped")
	}
}

func TestTs2goBridgeUsesCompilerSafeNamespaceShims(t *testing.T) {
	dir := t.TempDir()
	source := `import { Type } from "@earendil-works/pi-ai";
import { Text, Container, DynamicBorder } from "@earendil-works/pi-tui";
export default async function (pi: any): Promise<void> {
  const schema = Type.Object({ name: Type.String({ description: "who" }) });
  const text = new Text("hi", 1, 0);
  const box = new Container();
  box.addChild(new DynamicBorder((s: string) => theme.fg("accent", s)));
  const result = await pi.exec("echo", ["hi"]);
  void schema; void text; void box; void result.stdout;
}
`
	writeBridgeSource(t, dir, "index.ts", source)
	if err := synthesizePiAPIBridge(dir, "index.ts"); err != nil {
		t.Fatalf("synthesizePiAPIBridge: %v", err)
	}
	staged := readBridgeFile(t, dir, "index.ts")
	for _, forbidden := range []string{`from "./__pi_ai.ts"`, `from "./__pi_tui.ts"`, "Type.Object", "new Text(", "new Container(", "new DynamicBorder(", "theme.fg("} {
		if strings.Contains(staged, forbidden) {
			t.Errorf("staged source still contains namespace-sensitive %q:\n%s", forbidden, staged)
		}
	}
	for _, want := range []string{"__pi_schema.Object(", "__pi_schema.String(", "__pi_Text(\"hi\", 1, 0)", "__pi_Container()", "__pi_DynamicBorder(", "__pi_fg(\"accent\", s)", "async exec(command: string, args: string[]): Promise<any> { return JSON.parse(__ts2goHost_execJSON(command, JSON.stringify(args))); }"} {
		if !strings.Contains(staged, want) {
			t.Errorf("staged source missing %q:\n%s", want, staged)
		}
	}
	ai := readBridgeFile(t, dir, "__pi_ai.ts")
	if !strings.Contains(ai, "export const __pi_schema = new __pi_SchemaImpl();") {
		t.Errorf("pi-ai shim does not declare __pi_schema:\n%s", ai)
	}
	tui := readBridgeFile(t, dir, "__pi_tui.ts")
	for _, want := range []string{"export function __pi_Text(", "export function __pi_Container(", "export function __pi_DynamicBorder("} {
		if !strings.Contains(tui, want) {
			t.Errorf("pi-tui shim missing %q:\n%s", want, tui)
		}
	}
}

func writeBridgeSource(t *testing.T, dir, name, source string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readBridgeFile(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func readBridgeConfig(t *testing.T, dir string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "ts2go.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestSynthesizePiAPIBridgeRewritesPublishedRelativeModules(t *testing.T) {
	dir := t.TempDir()
	entry := "src/index.ts"
	if err := os.MkdirAll(filepath.Join(dir, "src", "settings"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"src/index.ts": `import type { Helper } from "./helper.js";
import { helper } from "./helper.js";
import type { Settings } from "./settings/types.js";
export default function (pi: Pi): void { pi.registerCommand("ping", { description: "ping", handler: () => helper() }); }
`,
		"src/helper.ts":         `export function helper(): number { return 1; }`,
		"src/settings/types.ts": `export type Settings = { value: number };`,
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := synthesizePiAPIBridge(dir, entry); err != nil {
		t.Fatalf("synthesizePiAPIBridge: %v", err)
	}
	staged, err := os.ReadFile(filepath.Join(dir, "src", "index.ts"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"./helper.ts"`, `"./settings/types.ts"`} {
		if !strings.Contains(string(staged), want) {
			t.Errorf("staged source missing %q:\n%s", want, staged)
		}
	}
	config := readBridgeConfig(t, dir)
	include, ok := config["include"].([]any)
	if !ok {
		t.Fatalf("include = %#v, want staged sources", config["include"])
	}
	joined := strings.Join(makeStrings(include), ",")
	for _, want := range []string{"src/index.ts", "src/helper.ts", "src/settings/types.ts"} {
		if !strings.Contains(joined, want) {
			t.Errorf("include %q omits %q", joined, want)
		}
	}
	if config["entry"] != "src/index.ts" {
		t.Fatalf("entry = %v, want src/index.ts", config["entry"])
	}
	options, ok := config["compilerOptions"].(map[string]any)
	if !ok || options["allowImportingTsExtensions"] != true {
		t.Fatalf("compilerOptions = %#v, want allowImportingTsExtensions", config["compilerOptions"])
	}
}

func makeStrings(values []any) []string {
	out := make([]string, len(values))
	for i, value := range values {
		out[i], _ = value.(string)
	}
	return out
}

func TestRewritePiDefaultExportKeepsTSLocalSpecifier(t *testing.T) {
	dir := t.TempDir()
	entry := "index.ts"
	dep := filepath.Join(dir, "impl.ts")
	source := `import impl from "./impl.js";
export default impl;
`
	if err := os.WriteFile(filepath.Join(dir, entry), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dep, []byte("export default function (pi: Pi): void {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := synthesizePiAPIBridge(dir, entry); err != nil {
		t.Fatalf("synthesizePiAPIBridge: %v", err)
	}
	staged := readBridgeFile(t, dir, entry)
	if !strings.Contains(staged, `__pi_extension as impl } from "./impl.ts"`) {
		t.Fatalf("staged local import lost .ts extension:\n%s", staged)
	}
}

func TestTs2goBridgeDefaultReExportFromLocalFactory(t *testing.T) {
	dir := t.TempDir()
	entry := "index.ts"
	if err := os.WriteFile(filepath.Join(dir, "index.ts"), []byte("export * from \"./src/helpers.ts\";\nexport { default } from \"./src/extension.ts\";\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "src", "extension.ts"), []byte("export default function factory(pi: ExtensionAPI): void {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := synthesizePiAPIBridge(dir, entry); err != nil {
		t.Fatalf("synthesizePiAPIBridge: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dir, entry))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "import { __pi_extension } from \"./src/extension.ts\";") {
		t.Fatalf("entry did not bind re-exported factory: %s", string(got))
	}
	dep, err := os.ReadFile(filepath.Join(dir, "src", "extension.ts"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(dep), "export const __pi_extension =") {
		t.Fatalf("dependency factory was not rewritten: %s", string(dep))
	}
}

func TestPiRewriteThemeCallsLeavesMemberAccessIntact(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "standalone theme receiver is rewritten",
			in:   `box.addChild(new DynamicBorder((s: string) => theme.fg("accent", s)));`,
			want: `box.addChild(new DynamicBorder((s: string) => __pi_fg("accent", s)));`,
		},
		{
			name: "member access ctx.ui.theme is left intact",
			in:   `ctx.ui.theme.fg("accent", s);`,
			want: `ctx.ui.theme.fg("accent", s);`,
		},
		{
			name: "thm shorthand is rewritten",
			in:   `thm.fg("dim", s);`,
			want: `__pi_fg("dim", s);`,
		},
		{
			name: "unrelated identifier is not rewritten",
			in:   `mytheme.fg("accent", s);`,
			want: `mytheme.fg("accent", s);`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := piRewriteThemeCalls(tc.in); got != tc.want {
				t.Errorf("piRewriteThemeCalls(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
