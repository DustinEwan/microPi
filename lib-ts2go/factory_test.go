package libts2go

import (
	"reflect"
	"sort"
	"testing"

	"github.com/MichaelKinsy/PiG/coding/extension"
	"github.com/MichaelKinsy/PiG/coding/extension/extensiontest"
)

func TestFactoriesRegisterCompiledCommandsAndEvents(t *testing.T) {
	factories := Factories()
	if len(factories) != 1 {
		t.Fatalf("factories = %d, want 1", len(factories))
	}
	named, ok := factories[0].(extension.NamedInlineExtension)
	if !ok {
		t.Fatalf("factory type = %T, want NamedInlineExtension", factories[0])
	}
	if named.Name != "ts2go-examples" {
		t.Fatalf("factory name = %q, want %q", named.Name, "ts2go-examples")
	}

	api := extensiontest.NewFake()
	if err := named.Factory(api); err != nil {
		t.Fatalf("factory: %v", err)
	}

	commands := make([]string, 0, len(api.RegisterCommandCalls))
	for _, call := range api.RegisterCommandCalls {
		commands = append(commands, call.Name)
	}
	sort.Strings(commands)
	if want := []string{"IR", "TUI"}; !reflect.DeepEqual(commands, want) {
		t.Fatalf("commands = %v, want %v", commands, want)
	}

	if len(api.OnAgentStartHandlers) != 1 {
		t.Fatalf("agent_start handlers = %d, want 1", len(api.OnAgentStartHandlers))
	}
	if len(api.OnAgentEndHandlers) != 1 {
		t.Fatalf("agent_end handlers = %d, want 1", len(api.OnAgentEndHandlers))
	}
	if len(api.OnBeforeAgentStartHandlers) != 1 {
		t.Fatalf("before_agent_start handlers = %d, want 1", len(api.OnBeforeAgentStartHandlers))
	}
	if len(api.OnSessionStartHandlers) != 1 {
		t.Fatalf("session_start handlers = %d, want 1", len(api.OnSessionStartHandlers))
	}
}
