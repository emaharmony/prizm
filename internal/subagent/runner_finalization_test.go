package subagent

import (
	"context"
	"errors"
	"testing"

	v2 "github.com/emaharmony/prizm/internal/workflow/v2"
)

// gatedProjectionBackend wraps a scriptBackend with a FinalizationProjection
// that refuses every finalization (deterministic refusal, zero provider I/O).
type gatedProjectionBackend struct {
	inner   Backend
	refuse  bool
	checked []int64
}

func (b *gatedProjectionBackend) Bind(rt AgentRuntime) (LLMFunc, Parser, ToolExec, error) {
	return b.inner.Bind(rt)
}

func (b *gatedProjectionBackend) FinalizationAdmitted(finalIn, finalOut int64) (bool, string) {
	b.checked = append(b.checked, finalIn, finalOut)
	if b.refuse {
		return false, "input ceiling with finalization reserve"
	}
	return true, ""
}

// §2 gate: BEFORE a mutating prerequisite tool, the runner asks the gate to
// project the bounded finalization; refusal must stop the run BEFORE the
// mutation executes (no tool exec, budget-exhausted classification).
func TestFinalizationProjectionRefusalStopsBeforeMutation(t *testing.T) {
	inner := &scriptBackend{
		parse: lineParser,
		turns: []Turn{{Text: "TOOL apply_patch_proposal"}},
	}
	gated := &gatedProjectionBackend{inner: inner, refuse: true}
	runner := NewLoopRunner(LoopRunnerConfig{Backend: gated, FinalReplyReserveTokens: 1500})
	_, err := runner.Run(context.Background(), v2.TaskPacket{
		TaskID:                       "t",
		FinalizationPrerequisiteTool: "apply_patch_proposal",
	}, AgentRuntime{AgentID: "A"})
	var sfe *SafeFailureError
	if !errors.As(err, &sfe) || sfe.Code != "budget_exhausted" {
		t.Fatalf("want budget_exhausted stop, got %v", err)
	}
	if len(gated.checked) == 0 {
		t.Fatal("projection must be consulted before the mutation")
	}
	if len(inner.toolCalls) != 0 {
		t.Fatalf("no tool exec expected, got %v", inner.toolCalls)
	}
}

// §2 gate: admitted projection lets the mutation run (advisory check only).
func TestFinalizationProjectionAdmissionAllowsMutation(t *testing.T) {
	inner := &scriptBackend{
		parse:      lineParser,
		turns:      []Turn{{Text: "TOOL apply_patch_proposal"}, {Text: "FINAL: done"}},
		toolResult: "applied",
	}
	gated := &gatedProjectionBackend{inner: inner, refuse: false}
	runner := NewLoopRunner(LoopRunnerConfig{Backend: gated, FinalReplyReserveTokens: 1500})
	if _, err := runner.Run(context.Background(), v2.TaskPacket{
		TaskID:                       "t",
		FinalizationPrerequisiteTool: "apply_patch_proposal",
	}, AgentRuntime{AgentID: "A"}); err != nil {
		t.Fatalf("admitted projection must not stop the run: %v", err)
	}
}
