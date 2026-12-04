package subagent

import (
	"context"
	"errors"
	"testing"

	v2 "github.com/emaharmony/prizm/internal/workflow/v2"
)

// D9a: a reviewer-tail refusal on a NON-reviewer surfaces as the routing
// code reviewer_tail_route; the reviewer itself keeps the plain
// budget_exhausted refusal (it cannot be routed anywhere).

type tailGate struct {
	pending bool
}

func (g *tailGate) Reserve(reason string) (func(Turn), func(), error) {
	return nil, nil, errors.New("refused")
}

func (g *tailGate) ReserveForRole(role string, reason string) (func(Turn), func(), error) {
	return nil, nil, errors.New("refused")
}

func (g *tailGate) RefusalReason() string { return "reviewer_token_reserve_needed" }

func (g *tailGate) ReviewerTailPending() bool { return g.pending }

func tailRunner(g BudgetGate) *LoopRunner {
	return NewLoopRunner(LoopRunnerConfig{
		Backend: GatedBackend{Inner: &tailBackend{}, Gate: g}, MaxIterations: 3,
	})
}

type tailBackend struct{}

func (b *tailBackend) Bind(rt AgentRuntime) (LLMFunc, Parser, ToolExec, error) {
	return func(ctx context.Context, msgs []v2.Message, a ReplyAllowance) (Turn, error) {
			return Turn{}, errors.New("should not call through")
		}, func(text string) Action { return Action{Final: true} }, func(ctx context.Context, tool string, input map[string]any) (string, error) {
			return "", nil
		}, nil
}

func TestD9aTailRefusalRoutesOnNonReviewer(t *testing.T) {
	g := &tailGate{pending: true}
	runner := tailRunner(g)
	rt := AgentRuntime{AgentID: "A1", Model: "m", Role: "tester"}
	_, err := runner.Run(context.Background(), v2.TaskPacket{TaskID: "t"}, rt)
	if err == nil {
		t.Fatal("expected refusal")
	}
	var safe *SafeFailureError
	if !errors.As(err, &safe) || safe.Code != "reviewer_tail_route" {
		t.Fatalf("expected reviewer_tail_route, got %v", err)
	}
}

func TestD9aReviewerRoleKeepsTerminalRefusal(t *testing.T) {
	g := &tailGate{pending: true}
	runner := tailRunner(g)
	rt := AgentRuntime{AgentID: "A1", Model: "m", Role: "reviewer"}
	_, err := runner.Run(context.Background(), v2.TaskPacket{TaskID: "t"}, rt)
	if err == nil {
		t.Fatal("expected refusal")
	}
	var safe *SafeFailureError
	if !errors.As(err, &safe) || safe.Code != "budget_exhausted" {
		t.Fatalf("expected budget_exhausted for reviewer, got %v", err)
	}
}

func TestD9aNoTailPendingMeansBlanketRefusal(t *testing.T) {
	g := &tailGate{pending: false}
	runner := tailRunner(g)
	rt := AgentRuntime{AgentID: "A1", Model: "m", Role: "tester"}
	_, err := runner.Run(context.Background(), v2.TaskPacket{TaskID: "t"}, rt)
	var safe *SafeFailureError
	if !errors.As(err, &safe) || safe.Code != "budget_exhausted" {
		t.Fatalf("expected budget_exhausted when tail not pending, got %v", err)
	}
}
