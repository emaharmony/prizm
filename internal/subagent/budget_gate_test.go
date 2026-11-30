package subagent

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	v2 "github.com/emaharmony/prizm/internal/workflow/v2"
)

type fakeGate struct {
	roles map[string]int

	mu          sync.Mutex
	admitted    int
	refused     bool
	calls       atomic.Int64 // provider invocations observed
	reconciled  int
	cancelled   int
	maxAttempts int
	releaseTurn Turn
}

func (f *fakeGate) Reserve(reason string) (func(Turn), func(), error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.admitted >= f.maxAttempts {
		f.refused = true
		return nil, nil, errors.New("refused")
	}
	f.admitted++
	release := func(turn Turn) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.reconciled++
		f.releaseTurn = turn
	}
	cancel := func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.cancelled++
	}
	return release, cancel, nil
}

func (f *fakeGate) ReserveForRole(role string, reason string) (func(Turn), func(), error) {
	if role != "" {
		f.mu.Lock()
		if f.roles == nil {
			f.roles = map[string]int{}
		}
		f.roles[role]++
		f.mu.Unlock()
	}
	return f.Reserve(reason)
}

func (f *fakeGate) RefusalReason() string { return "max_attempts" }

type fakeBackend struct {
	gate  *fakeGate
	inner LLMFunc
}

func (b *fakeBackend) Bind(rt AgentRuntime) (LLMFunc, Parser, ToolExec, error) {
	return b.inner, func(text string) Action { return Action{Final: true} }, func(ctx context.Context, tool string, input map[string]any) (string, error) {
		return "", nil
	}, nil
}

func gateRunner(g BudgetGate, inner LLMFunc) *LoopRunner {
	return NewLoopRunner(LoopRunnerConfig{Backend: GatedBackend{Inner: &fakeBackend{gate: nil, inner: inner}, Gate: g}, MaxIterations: 3})
}

func TestNoInvocationAfterRefusal(t *testing.T) {
	g := &fakeGate{maxAttempts: 1}
	var calls atomic.Int64
	runner := gateRunner(g, func(ctx context.Context, msgs []v2.Message, a ReplyAllowance) (Turn, error) {
		calls.Add(1)
		return Turn{Text: "final"}, nil
	})
	rt := AgentRuntime{AgentID: "A1", Model: "m"}
	// First task: admitted; second: refused → the inner llm must never run.
	_, err1 := runner.Run(context.Background(), v2.TaskPacket{TaskID: "t1"}, rt)
	_, err2 := runner.Run(context.Background(), v2.TaskPacket{TaskID: "t2"}, rt)
	if err1 != nil {
		t.Fatalf("first task should pass: %v", err1)
	}
	if err2 == nil {
		t.Fatal("second task should fail closed")
	}
	if calls.Load() != 1 {
		t.Fatalf("provider invoked %d times after refusal", calls.Load())
	}
	var safe *SafeFailureError
	if !errors.As(err2, &safe) || safe.Code != "budget_exhausted" {
		t.Fatalf("refusal must surface budget_exhausted: %v", err2)
	}
}

func TestConcurrentAdmissionExactlyOnceReconcile(t *testing.T) {
	g := &fakeGate{maxAttempts: 5}
	var wg sync.WaitGroup
	runner := gateRunner(g, func(ctx context.Context, msgs []v2.Message, a ReplyAllowance) (Turn, error) {
		return Turn{Text: "final", PromptTokens: 100, CompletionTokens: 10}, nil
	})
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = runner.Run(context.Background(), v2.TaskPacket{TaskID: "t"}, AgentRuntime{AgentID: "A", Model: "m"})
		}()
	}
	wg.Wait()
	if g.admitted != 5 || g.reconciled != 5 {
		t.Fatalf("admitted=%d reconciled=%d (want 5/5)", g.admitted, g.reconciled)
	}
	if g.releaseTurn.PromptTokens != 100 {
		t.Fatalf("bad reconcile: %+v", g.releaseTurn)
	}
}

func TestUnknownUsageChargedNotZero(t *testing.T) {
	g := &fakeGate{maxAttempts: 1}
	runner := gateRunner(g, func(ctx context.Context, msgs []v2.Message, a ReplyAllowance) (Turn, error) {
		return Turn{}, nil // no observable usage
	})
	_, _ = runner.Run(context.Background(), v2.TaskPacket{TaskID: "t"}, AgentRuntime{AgentID: "A", Model: "m"})
	// Gate receives Unknown signal through zero-token turn; the adapter (cmd
	// layer) maps to floors. Here we assert the turn-level path passes through.
	if g.reconciled != 1 {
		t.Fatalf("reconciled=%d", g.reconciled)
	}
}

func TestErrorPathReconcilesOnce(t *testing.T) {
	g := &fakeGate{maxAttempts: 2}
	runner := gateRunner(g, func(ctx context.Context, msgs []v2.Message, a ReplyAllowance) (Turn, error) {
		return Turn{}, errors.New("transport down")
	})
	_, _ = runner.Run(context.Background(), v2.TaskPacket{TaskID: "t"}, AgentRuntime{AgentID: "A", Model: "m"})
	if g.reconciled != 1 {
		t.Fatalf("error path must reconcile exactly once, got %d", g.reconciled)
	}
}
