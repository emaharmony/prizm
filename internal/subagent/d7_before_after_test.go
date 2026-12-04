package subagent

import (
	"context"
	"testing"

	"github.com/emaharmony/prizm/internal/workflow/v2"
)

// TestD7BeforeAfterFixture reproduces the run5 stop shape and its fix with
// the SAME fixture: a tester that consumes tool-loop turns against a shared
// 6-invocation envelope, then releases the reviewer.
// BEFORE (global-only, run5's actual ledger semantics): tester tool turns
// exhaust the 6-invocation ceiling; the reviewer cannot be admitted —
// the run5 max_attempts stop.
// AFTER (D7 separated accounting): the same tester consumption is bounded by
// the tester's OWN budget; the reviewer reserve keeps the envelope tail; the
// reviewer delivers its verdict. Counters reported for both.
func TestD7BeforeAfterSameFixture(t *testing.T) {
	// scriptBackend: tester consumes 2 tool turns + final per session; the
	// harness replays the tester twice then the reviewer (run5's shape).
	newTesterBackend := func() *scriptBackend {
		return &scriptBackend{
			parse: lineParser,
			turns: []Turn{
				{Text: "TOOL run_tests", PromptTokens: 2384, CompletionTokens: 408},
				{Text: "TOOL search_files", PromptTokens: 2420, CompletionTokens: 69},
				{Text: "FINAL: tests passed", PromptTokens: 2522, CompletionTokens: 173},
			},
		}
	}
	newReviewerBackend := func() *scriptBackend {
		return &scriptBackend{
			parse: lineParser,
			turns: []Turn{{Text: "FINAL: review approved", PromptTokens: 1500, CompletionTokens: 400}},
		}
	}
	runTester := func(gate *roleBudgetGate) int {
		llm, _, _, err := GatedBackend{Inner: newTesterBackend(), Gate: gate}.Bind(AgentRuntime{AgentID: "t1", Role: "tester", Model: "fake"})
		if err != nil {
			t.Fatal(err)
		}
		calls := 0
		for calls < 10 {
			_, err := llm(context.Background(), []v2.Message{{Role: "user", Content: "continue validating"}}, ReplyAllowance{})
			if err != nil {
				break
			}
			calls++
		}
		return calls
	}
	runReviewer := func(gate *roleBudgetGate) (string, error) {
		llm, _, _, err := GatedBackend{Inner: newReviewerBackend(), Gate: gate}.Bind(AgentRuntime{AgentID: "r1", Role: "reviewer", Model: "fake"})
		if err != nil {
			return "", err
		}
		turn, err := llm(context.Background(), []v2.Message{{Role: "user", Content: "review"}}, ReplyAllowance{})
		if err != nil {
			return "", err
		}
		return turn.Text, nil
	}

	// BEFORE: global-only (legacy semantics — MaxAttempts 6, no role bounds).
	before := &roleBudgetGate{maxAttempts: 6, roleBudgets: map[string]int{}, reviewerResv: 0}
	testerCalls := runTester(before)
	// Tool-loop: 3 scripted turns consume 3; loop continues while turns last:
	// after the script is exhausted the LoopRunner finalizes; in this fixture
	// the tester re-binds per session, so run the tester role twice (2 sessions
	// x 3 turns = 5 calls) and try the reviewer with 1 remaining allowance.
	testerCalls += runTester(before)
	_, reviewerErr := runReviewer(before)
	if reviewerErr == nil {
		t.Fatalf("BEFORE fixture must refuse the reviewer (run5 shape): calls=%d", testerCalls)
	}
	if before.attempts != 6 || before.lastRefusal != "max_attempts" {
		t.Fatalf("BEFORE counters wrong: attempts=%d refusal=%q", before.attempts, before.lastRefusal)
	}
	t.Logf("BEFORE (legacy global-only): tester invocations=%d reviewer=REFUSED (%s) reviewer_verdict=absent", testerCalls, before.lastRefusal)

	// AFTER: same fixture, D7 accounting (tester own-budget 4, reviewer reserve 2 of 8).
	after := &roleBudgetGate{
		maxAttempts:   8,
		roleBudgets:   map[string]int{"tester": 4, "reviewer": 2},
		reviewerResv:  2,
		roleAttempted: map[string]int{},
	}
	testerCallsAfter := runTester(after)
	testerCallsAfter += runTester(after)
	verdict, reviewerErr := runReviewer(after)
	if reviewerErr != nil {
		t.Fatalf("AFTER fixture must admit the reviewer: %v", reviewerErr)
	}
	if after.roleAttempted["tester"] != 4 || after.roleAttempted["reviewer"] != 1 {
		t.Fatalf("AFTER role counters wrong: %+v", after.roleAttempted)
	}
	if verdict == "" {
		// verdict must carry the reviewer's final content
		t.Fatal("empty reviewer verdict")
	}
	if verdict != "FINAL: review approved" && verdict != "review approved" {
		t.Fatalf("reviewer verdict wrong: %q", verdict)
	}
	remainingForTail := after.maxAttempts - after.attempts
	t.Logf("AFTER (D7 separated): tester invocations=%d reviewer=ADMITTED verdict=%q global_left=%d", testerCallsAfter, verdict, remainingForTail)
}
