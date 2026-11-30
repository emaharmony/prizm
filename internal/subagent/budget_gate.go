package subagent

import (
	"context"
	"sync"

	"github.com/emaharmony/prizm/internal/workflow/v2"
)

// BudgetGate is the admission-control boundary every provider attempt in the
// evaluated run path must cross: reserve before the call, reconcile usage
// exactly once after. Unknown usage must be charged conservatively, never
// zero. Implemented by budgetsup.Session; defined here to keep subagent
// dependency-free.
type BudgetGate interface {
	// Reserve blocks admission of one provider attempt, or refuses with an
	// error when any ceiling is reached. The returned release func MUST be
	// called exactly once, with actual usage or Unknown=true.
	Reserve(reason string) (release func(turn Turn), cancel func(), err error)
	// Reason describes why admission is currently refused (for telemetry).
	RefusalReason() string
}

// GatedBackend wraps any Backend so every llm invocation (first attempts,
// durable retries, resumes, tool-loop turns) passes the BudgetGate exactly
// once. Refusal surfaces as SafeFailureError{budget_exhausted}, which the
// durable retry classifier treats as terminal (not retryable).
type GatedBackend struct {
	Inner Backend
	Gate  BudgetGate
}

// guardedTurnSink reconciles exactly once per admitted attempt.
type guardedTurnSink struct {
	mu        sync.Mutex
	released  bool
	release   func(turn Turn)
	cancel    func()
	wallClock bool
}

func (g *guardedTurnSink) done(turn Turn) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.released {
		return
	}
	g.released = true
	g.release(turn)
}

// Bind implements Backend.
func (g GatedBackend) Bind(runtime AgentRuntime) (LLMFunc, Parser, ToolExec, error) {
	llm, parse, exec, err := g.Inner.Bind(runtime)
	if err != nil {
		return nil, nil, nil, err
	}
	gated := func(ctx context.Context, msgs []v2.Message, allowance ReplyAllowance) (Turn, error) {
		sink := &guardedTurnSink{}
		release, cancel, rerr := g.Gate.Reserve("llm_turn")
		if rerr != nil {
			return Turn{}, &SafeFailureError{Code: "budget_exhausted"}
		}
		sink.release = release
		sink.cancel = cancel
		turn, cerr := llm(ctx, msgs, allowance)
		if cerr != nil {
			// Transport/response-level failure: actual usage is unobservable
			// here, so reconcile conservatively at unknown floors — never zero.
			sink.done(Turn{})
			return Turn{}, cerr
		}
		sink.done(turn)
		return turn, nil
	}
	return gated, parse, exec, nil
}

// RefusalReason exposes the gate's current stop reason for diagnostics.
func (g GatedBackend) RefusalReason() string { return g.Gate.RefusalReason() }
