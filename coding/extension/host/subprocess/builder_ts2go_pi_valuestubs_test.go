package subprocess

import (
	"strings"
	"testing"
)

// TestTs2goBridgeValueStubsDerivedFromImports exercises the T31
// derive-from-parsed-imports mechanism. The ambient modules' value exports must
// be derived from the fixture's import list (via piWriteValueStubs / the
// piValueStubs registry), not a hardcoded per-specifier list. It also pins the
// typebox ambient registration and the generic `any` fallback.
func TestTs2goBridgeValueStubsDerivedFromImports(t *testing.T) {
	dir := t.TempDir()
	entry := "index.ts"
	source := `import { buildSessionContext } from "@earendil-works/pi-coding-agent";
import { complete } from "@earendil-works/pi-ai";
import { someHelper } from "@earendil-works/pi-coding-agent";
import { Type } from "typebox";
export default function (pi: any): void {
  const ctx = buildSessionContext([], "");
  const res = complete({} as any, {} as any, {} as any);
  someHelper();
  const schema = Type.Object({});
}
`
	writeBridgeSource(t, dir, entry, source)
	if err := synthesizePiAPIBridge(dir, entry); err != nil {
		t.Fatalf("synthesizePiAPIBridge: %v", err)
	}

	// buildSessionContext + the generic `any` fallback land in the coding-agent
	// module, derived from the parsed value imports.
	agent := readBridgeFile(t, dir, "__pi_coding_agent.ts")
	if !strings.Contains(agent, "export function buildSessionContext") {
		t.Errorf("coding-agent module missing buildSessionContext stub:\n%s", agent)
	}
	if !strings.Contains(agent, "export declare const someHelper: any;") {
		t.Errorf("coding-agent module missing generic any fallback for someHelper:\n%s", agent)
	}

	// complete lands in the pi-ai module.
	ai := readBridgeFile(t, dir, "__pi_ai.ts")
	if !strings.Contains(ai, "export function complete(") {
		t.Errorf("pi-ai module missing complete stub:\n%s", ai)
	}

	// typebox is now an ambient specifier: the Type import is stripped and every
	// Type reference is renamed to the global __pi_schema.
	staged := readBridgeFile(t, dir, entry)
	if strings.Contains(staged, `from "typebox"`) {
		t.Errorf("staged source still imports typebox:\n%s", staged)
	}
	if !strings.Contains(staged, "__pi_schema.Object") {
		t.Errorf("Type was not rewritten to __pi_schema:\n%s", staged)
	}
}
