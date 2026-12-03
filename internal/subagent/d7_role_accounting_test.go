package subagent

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/emaharmony/prizm/internal/workflow/v2"
)

// roleBudgetGate mirrors the D7 ledger semantics deterministically at the
// gate seam: global invocation ceiling, independent per-role invocation
// bounds, reviewer tail reserve, exactly-once reconciliation per admission.
type roleBudgetGate struct {
	mu            sync.Mutex
	maxAttempts   int
	roleBudgets   map[string]int
	reviewerResv  int
	attempts      int
	roleAttempted map[string]int
	reconciled    int
	cancelled     int
	lastRefusal   string
}

func (g *roleBudgetGate) Reserve(reason string) (func(Turn), func(), error) {
	return g.ReserveForRole("", reason)
}

func (g *roleBudgetGate) ReserveForRole(role string, reason string) (func(Turn), func(), error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.maxAttempts >= 0 && g.attempts+1 > g.maxAttempts {
		g.lastRefusal = "max_attempts"
		return nil, nil, errors.New("refused: max_attempts")
	}
	if role != "" {
		if cap, ok := g.roleBudgets[role]; ok && cap > 0 {
			if g.roleAttempted[role]+1 > cap {
				g.lastRefusal = "role_attempt_ceiling:" + role
				return nil, nil, errors.New("refused: role budget")
			}
		}
		if g.reviewerResv > 0 && role != "" && role != "reviewer" && g.maxAttempts >= 0 {
			remaining := g.maxAttempts - (g.attempts + 1)
			if remaining < g.reviewerResv {
				g.lastRefusal = "reviewer_reserve_needed"
				return nil, nil, errors.New("refused: reviewer reserve")
			}
		}
	}
	g.attempts++
	if role != "" {
		if g.roleAttempted == nil {
			g.roleAttempted = map[string]int{}
		}
		g.roleAttempted[role]++
	}
	release := func(turn Turn) {
		g.mu.Lock()
		defer g.mu.Unlock()
		g.reconciled++
	}
	cancel := func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		g.cancelled++
	}
	return release, cancel, nil
}

func (g *roleBudgetGate) RefusalReason() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.lastRefusal
}

// The real test: scriptBackend serving a role-specific turn list through the
// gated backend; asserts role attribution + reviewer reserve behavior.
func TestD7ReviewerReserveKeptTailForReviewerWhileTesterExhaustsOwnBudget(t *testing.T) {
	gate := &roleBudgetGate{
		maxAttempts:  6,
		roleBudgets:  map[string]int{"tester": 2, "reviewer": 2},
		reviewerResv: 2,
	}
	// Tester already used its 2 invocations; the next tester turn must be
	// refused with budget_exhausted — and the reviewer must STILL admit
	// inside the reserve (the refusal consumed nothing).
	rt := AgentRuntime{AgentID: "A-tester", Role: "tester", Model: "fake"}
	llm, _, _, err := GatedBackend{
		Inner: &scriptBackend{parse: lineParser, turns: []Turn{{Text: "FINAL: x"}}},
		Gate:  gate,
	}.Bind(rt)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, err := llm(context.Background(), []v2.Message{{Role: "user", Content: "run the tests"}}, ReplyAllowance{}); err != nil {
			t.Fatalf("tester invocation %d must fit its role budget: %v", i+1, err)
		}
	}
	if _, err := llm(context.Background(), []v2.Message{{Role: "user", Content: "one more turn"}}, ReplyAllowance{}); err == nil {
		t.Fatal("third tester invocation must be refused by the role budget")
	}
	if gate.lastRefusal != "role_attempt_ceiling:tester" {
		t.Fatalf("role refusal telemetry wrong: %q", gate.lastRefusal)
	}
	// Reviewer still admits inside its reserve — the tester refusal consumed nothing.
	rtReviewer := AgentRuntime{AgentID: "A-reviewer", Role: "reviewer", Model: "fake"}
	llmR, _, _, err := GatedBackend{
		Inner: &scriptBackend{parse: lineParser, turns: []Turn{{Text: "FINAL: review approved"}}},
		Gate:  gate,
	}.Bind(rtReviewer)
	if err != nil {
		t.Fatal(err)
	}
	turn, err := llmR(context.Background(), []v2.Message{{Role: "user", Content: "review"}}, ReplyAllowance{})
	if err != nil {
		t.Fatalf("reviewer must reach its verdict after tester role exhaustion: %v", err)
	}
	if !strings.Contains(turn.Text, "review approved") {
		t.Fatalf("reviewer verdict missing: %q", turn.Text)
	}
	// Exactly-once: one refused-but-not-billed attempt, so reconcile count == 3 (2 tester + 1 reviewer).
	if gate.reconciled != 3 {
		t.Fatalf("exactly-once reconciliation broken: reconciled=%d", gate.reconciled)
	}
}
