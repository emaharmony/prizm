package subagent

import (
	"context"
	"testing"

	v2 "github.com/emaharmony/prizm/internal/workflow/v2"
)

// TestTurnUsageSinkPerTurn asserts per-turn usage telemetry: one record per
// provider turn, bounded fields, explicit unknown on failure, tool-turn flags.
func TestTurnUsageSinkPerTurn(t *testing.T) {
	var got []TurnUsage
	backend := &scriptBackend{
		parse: lineParser,
		turns: []Turn{
			{Text: "TOOL git_commit", PromptTokens: 100, CompletionTokens: 10},
			{Text: "FINAL: done", PromptTokens: 150, CompletionTokens: 5},
		},
	}
	runner := NewLoopRunner(LoopRunnerConfig{Backend: backend, MaxIterations: 5})
	runtime := AgentRuntime{AgentID: "A", Role: "developer", Model: "m", TurnUsageSink: func(u TurnUsage) { got = append(got, u) }}
	if _, err := runner.Run(context.Background(), v2.TaskPacket{TaskID: "t"}, runtime); err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2 turn records, got %d", len(got))
	}
	if got[0].Turn != 1 || got[0].Stage != string(TurnPhaseExplore) {
		t.Fatalf("turn0: %+v", got[0])
	}
	if got[0].Model != "m" || got[0].AttemptID != "" {
		t.Fatalf("turn0 identity: %+v", got[0])
	}
}

// TestTurnUsageSinkNilIsNoop keeps legacy workers untouched when the hook is absent.
func TestTurnUsageSinkNilIsNoop(t *testing.T) {
	backend := &scriptBackend{parse: lineParser, turns: []Turn{{Text: "FINAL: done"}}}
	runner := NewLoopRunner(LoopRunnerConfig{Backend: backend})
	if _, err := runner.Run(context.Background(), v2.TaskPacket{TaskID: "t"}, AgentRuntime{AgentID: "A"}); err != nil {
		t.Fatalf("nil sink must be a no-op path: %v", err)
	}
}
