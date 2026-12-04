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
	// ReserveForRole blocks admission of one provider invocation attributed
	// to a role (D7 separated accounting: global invocation ceiling unchanged;
	// independent per-role bounds + reviewer reserve checked atomically).
	// Default semantics when unimplemented: same as Reserve.
	ReserveForRole(role string, reason string) (release func(turn Turn), cancel func(), err error)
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
	mu       sync.Mutex
	released bool
	release  func(turn Turn)
	cancel   func()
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
	role := runtime.Role
	gated := func(ctx context.Context, msgs []v2.Message, allowance ReplyAllowance) (Turn, error) {
		sink := &guardedTurnSink{}
		var release func(turn Turn)
		var cancel func()
		var rerr error
		if rg, ok := g.Gate.(interface {
			ReserveForRole(role string, reason string) (func(turn Turn), func(), error)
		}); ok {
			release, cancel, rerr = rg.ReserveForRole(role, "llm_turn")
		} else {
			release, cancel, rerr = g.Gate.Reserve("llm_turn")
		}
		if rerr != nil {
			// D9a: a reviewer-tail refusal is a routing signal, not a dead
			// budget — the ledger was left open so the reviewer could spend
			// its protected allowance. Surface a distinguishable code; the
			// multiagent runtime routes tester → reviewer on it.
			if role != "reviewer" {
				if tailRouter, ok := g.Gate.(interface {
					ReviewerTailPending() bool
				}); ok && tailRouter.ReviewerTailPending() {
					return Turn{}, &SafeFailureError{
						Code:     "reviewer_tail_route",
						DiagRule: "reviewer_tail_reserve",
					}
				}
			}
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

// FinalizationProjection lets a runner verify BEFORE a mutating prerequisite
// tool that the authorized budget still admits the bounded finalization call
// that follows it (Batch 12 §2). The check is advisory: it holds nothing.
// The subsequent final attempt still passes full admission control, so
// accounting remains exactly-once. Implementations must treat projections as
// estimates: provider behavior is never guaranteed.
type FinalizationProjection interface {
	// FinalizationAdmitted reports whether a final call consuming
	// finalInputTokens (projected prompt growth) and finalOutputTokens
	// (reply allowance) would still fit the authorized budget, given
	// in-flight reservations. Refusals carry an actionable reason.
	FinalizationAdmitted(finalInputTokens, finalOutputTokens int64) (bool, string)
}

// FinalizationCheck exposes the budget projection when the composite backend
// carries a gate. Runners use this to stop BEFORE a mutation when the
// finalization that must follow cannot be admitted.
func (g *GatedBackend) FinalizationCheck() func(finalInputTokens, finalOutputTokens int64) (bool, string) {
	if p, ok := g.Gate.(FinalizationProjection); ok {
		return p.FinalizationAdmitted
	}
	return nil
}
