//go:generate sh -c "cd ts && ${TS2GO:-ts2go} library ."

// Package libts2go exposes TypeScript-authored extensions compiled to Go
// by ts2go as compiled-in extension factories.
package libts2go

import (
	"context"
	"time"

	"github.com/MichaelKinsy/PiG/ai"
	"github.com/MichaelKinsy/PiG/coding/extension"
	"github.com/MichaelKinsy/PiG/lib-ts2go/generated"
	"github.com/MichaelKinsy/PiG/lib-ts2go/host"
)

// Factories returns the compiled TypeScript example extensions as one inline factory.
func Factories() []extension.InlineExtension {
	return []extension.InlineExtension{
		extension.NamedInlineExtension{Name: "ts2go-examples", Factory: Factory},
	}
}

// Factory registers every generated extension on the host API. The generated
// code decides which handlers exist; names are unique across the four sources.
func Factory(api extension.API) error {
	host.SetFactory(func(ctx context.Context, name string) {
		switch name {
		case "tui":
			generated.TUI()
		case "ir":
			generated.IR()
		case "agent_start":
			host.MarkAgentStart()
		case "agent_end":
			generated.AgentEnd()
		case "before_agent_start", "session_start", "session_switch":
			generated.BeforeAgentStart()
		}
	})
	host.SetAPI(api)
	generated.RegisterRedraws()
	generated.RegisterTps()
	generated.RegisterPromptUrlWidget()
	generated.RegisterImportRepro()
	api.OnAgentStart(func(context.Context, extension.AgentStartEvent) error {
		host.Dispatch(context.Background(), "agent_start")
		return nil
	})
	api.OnAgentEnd(func(ctx context.Context, evt extension.AgentEndEvent) error {
		host.SetAgentState(ctx, time.Now(), usageOf(evt.Messages))
		host.Dispatch(ctx, "agent_end")
		return nil
	})
	api.OnBeforeAgentStart(func(ctx context.Context, evt extension.BeforeAgentStartEvent) (extension.BeforeAgentStartEventResult, error) {
		host.SetPrompt(ctx, evt.Prompt)
		host.Dispatch(ctx, "before_agent_start")
		return extension.BeforeAgentStartEventResult{}, nil
	})
	api.OnSessionStart(func(ctx context.Context, _ extension.SessionStartEvent) error {
		host.Dispatch(ctx, "session_start")
		return nil
	})
	return nil
}

func usageOf(messages []extension.AgentMessage) ai.Usage {
	var usage ai.Usage
	for _, msg := range messages {
		if msg.Assistant == nil {
			continue
		}
		if msg.Assistant.Usage == nil {
			continue
		}
		u := *msg.Assistant.Usage
		usage.Input += u.Input
		usage.Output += u.Output
		usage.CacheRead += u.CacheRead
		usage.CacheWrite += u.CacheWrite
		usage.TotalTokens += u.TotalTokens
	}
	return usage
}
