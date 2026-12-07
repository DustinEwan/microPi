package pisdk

import (
	"strings"
	"testing"
)

func TestModuleAliasesCoverCanonicalLegacyAndNode(t *testing.T) {
	aliases := ModuleAliases()
	for spec, target := range PiModules {
		if aliases[spec] != target {
			t.Errorf("canonical alias %q = %q, want %q", spec, aliases[spec], target)
		}
	}
	for spec, canonical := range LegacyScopes {
		want := PiModules[canonical]
		if aliases[spec] != want {
			t.Errorf("legacy alias %q = %q, want %q", spec, aliases[spec], want)
		}
	}
	for spec, target := range NodeModules {
		if aliases[spec] != target {
			t.Errorf("node alias %q = %q, want %q", spec, aliases[spec], target)
		}
	}
	if len(aliases) != len(PiModules)+len(LegacyScopes)+len(NodeModules) {
		t.Errorf("alias count = %d, want %d", len(aliases), len(PiModules)+len(LegacyScopes)+len(NodeModules))
	}
}

func TestCanonicalResolvesLegacyScopes(t *testing.T) {
	for spec, canonical := range LegacyScopes {
		if got := Canonical(spec); got != canonical {
			t.Errorf("Canonical(%q) = %q, want %q", spec, got, canonical)
		}
	}
	if got := Canonical("@earendil-works/pi-tui"); got != "@earendil-works/pi-tui" {
		t.Errorf("Canonical pass-through broken: %q", got)
	}
}

func TestSourcesEmbeddedForEveryAliasTarget(t *testing.T) {
	sources := Sources()
	if len(sources) != len(ShimFiles()) {
		t.Fatalf("Sources() returned %d files, want %d", len(sources), len(ShimFiles()))
	}
	for _, file := range ShimFiles() {
		source := sources[file]
		if strings.TrimSpace(source) == "" {
			t.Errorf("shim %s is empty", file)
		}
		if !strings.Contains(source, "export") {
			t.Errorf("shim %s exports nothing", file)
		}
	}
}

func TestHostDeclarationsExtractedWithCallbackOwner(t *testing.T) {
	decls := HostDeclarations()
	for _, name := range []string{"registerCommand", "registerToolJSON", "onEvent", "fileExists", "fetchText"} {
		entry, ok := decls[name].(map[string]any)
		if !ok {
			t.Fatalf("host declaration %q missing from shim contract", name)
		}
		ts, _ := entry["ts"].(string)
		if !strings.HasPrefix(ts, "declare function __ts2goHost_"+name+"(") {
			t.Errorf("declaration %q has wrong ts line: %q", name, ts)
		}
	}
	// Declarations taking a callback must carry the caller-owned contract.
	for name, entry := range decls {
		m, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		ts, _ := m["ts"].(string)
		if strings.Contains(ts, "=> void") && m["callbackOwner"] != "caller" {
			t.Errorf("callback declaration %q missing callbackOwner=caller: %q", name, ts)
		}
		if !strings.Contains(ts, "=> void") && m["callbackOwner"] != nil {
			t.Errorf("non-callback declaration %q has callbackOwner: %q", name, ts)
		}
	}
}

func TestConfigFragmentShape(t *testing.T) {
	fragment := ConfigFragment()
	if _, ok := fragment["moduleAliases"].(map[string]string); !ok {
		t.Errorf("fragment moduleAliases has wrong type %T", fragment["moduleAliases"])
	}
	if _, ok := fragment["hostDeclarations"].(map[string]any); !ok {
		t.Errorf("fragment hostDeclarations has wrong type %T", fragment["hostDeclarations"])
	}
	files, ok := fragment["shimFiles"].([]string)
	if !ok || len(files) == 0 {
		t.Fatalf("fragment shimFiles has wrong type or is empty: %T", fragment["shimFiles"])
	}
	// Every alias target must be listed in the include set.
	for _, target := range ModuleAliases() {
		found := false
		for _, file := range files {
			if file == target {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("alias target %q missing from shimFiles", target)
		}
	}
}
