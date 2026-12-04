package budgetsup

import (
	"errors"
	"testing"
)

// D8: the reviewer input-token tail reserve. A non-reviewer role whose
// admission would consume into the reviewer's reserved tail is refused
// role-locally BEFORE the global projection stop can poison the ledger; the
// reviewer stays able to enter and spend the tail.

// d8Consume admits one role-attributed invocation and completes it with an
// exact observed input total (Complete records the passed value, so the
// cumulative ledger is shaped deterministically regardless of the estimate
// used at admission).
func d8Consume(t *testing.T, sup *Supervisor, role string, observedIn int64) {
	t.Helper()
	id, err := sup.ReserveWithIDRole(role)
	if err != nil {
		t.Fatalf("admit %s: %v", role, err)
	}
	sup.Complete(id, Usage{InputTokens: observedIn})
}

// Estimator recap (no in-flight, headroom 25): est = max(2000, mean(observed
// inputs)) * 1.25; admission projects observed + est and refuses
// pre-ceiling when the projection would leave less than the reserve.

func TestD8ReviewerTokenReserveRefusesNonReviewerBeforeTail(t *testing.T) {
	sup := New(Limits{
		MaxAttempts:           10,
		MaxInputTokens:        14000,
		MaxOutputTokens:       -1,
		ReviewerReserveTokens: 2000,
	})
	// planner 2,217 observed → next estimate 2,771; projected 4,988; tail left 9,012 ≥ 2,000. Admits.
	d8Consume(t, sup, "planner", 2217)
	// After 7,417 observed → estimate mean(2217,5200)=3,708*1.25=4,635;
	// projected 12,052 leaves 1,948 < 2,000 → role-local reserve refusal.
	d8Consume(t, sup, "developer", 5200)
	err := sup.ReserveRole("developer")
	if !errors.Is(err, ErrReviewerReserveNeeded) {
		t.Fatalf("developer must hit reviewer token reserve, got %v", err)
	}
	if sup.lastRoleRefusal != "reviewer_token_reserve_needed" {
		t.Fatalf("refusal telemetry missing: %q", sup.lastRoleRefusal)
	}
	att, _, in, _, unk, stopped, _ := sup.Snapshot()
	if stopped || unk != 0 || in != 7417 || att != 2 {
		t.Fatalf("refusal must be free + ledger open: att=%d in=%d unk=%d stopped=%v", att, in, unk, stopped)
	}
	if err := sup.ReserveRole("reviewer"); err != nil {
		t.Fatalf("reviewer must admit into its reserved tail: %v", err)
	}
	att, _, _, _, _, _, _ = sup.Snapshot()
	if att != 3 {
		t.Fatalf("reviewer admission must bill exactly once: att=%d", att)
	}
}

func TestD8NonReviewerCannotEnterTheReservedTail(t *testing.T) {
	sup := New(Limits{
		MaxAttempts:           10,
		MaxInputTokens:        14000,
		MaxOutputTokens:       -1,
		ReviewerReserveTokens: 2000,
	})
	d8Consume(t, sup, "planner", 6000)
	// 6,000 observed → estimate 7,500; projected 13,500 leaves 500 < 2,000 →
	// tester refused role-locally; the reviewer keeps (and can spend) the tail.
	if err := sup.ReserveRole("tester"); !errors.Is(err, ErrReviewerReserveNeeded) {
		t.Fatalf("non-reviewer must refuse into reserve, got %v", err)
	}
	if err := sup.ReserveRole("reviewer"); err != nil {
		t.Fatalf("reviewer must admit to spend its tail: %v", err)
	}
}

func TestD8ReviewerTokenReserveRefusesEarlierThanLegacyCeiling(t *testing.T) {
	// The D8 property in the shape that matters: at 8,000 observed (the
	// planner consumed 4,000; tester consumed 4,000) the next non-reviewer
	// estimate lands the projection at 13,000 — legacy would ADMIT it
	// (13,000 < 14,000 ceiling) and c6run1-style over-consumption follows.
	// With the 2,000 reserve armed, the same admission is refused
	// role-locally so the reviewer keeps its tail; the reviewer itself still
	// fits (13,000 < 14,000) and can enter.
	sup := New(Limits{
		MaxAttempts:           10,
		MaxInputTokens:        14000,
		MaxOutputTokens:       -1,
		ReviewerReserveTokens: 2000,
	})
	d8Consume(t, sup, "planner", 4000)
	d8Consume(t, sup, "tester", 4000)
	err := sup.ReserveRole("developer")
	if !errors.Is(err, ErrReviewerReserveNeeded) {
		t.Fatalf("developer must refuse into the reviewer tail, got %v", err)
	}
	_, _, _, _, _, stopped, stopWhy := sup.Snapshot()
	if stopped || stopWhy != "" {
		t.Fatalf("ledger must NOT be poisoned: stopped=%v why=%q", stopped, stopWhy)
	}
	if err := sup.ReserveRole("reviewer"); err != nil {
		t.Fatalf("reviewer must still admit after non-reviewer refusal: %v", err)
	}
}

func TestD8ZeroReserveKeepsLegacyGlobalStop(t *testing.T) {
	// Zero reserve = legacy: over-ceiling non-reviewer admission still stops
	// the ledger globally (c6run1 behavior preserved when reserve disabled).
	sup := New(Limits{
		MaxAttempts:           10,
		MaxInputTokens:        14000,
		MaxOutputTokens:       -1,
		ReviewerReserveTokens: 0,
	})
	d8Consume(t, sup, "planner", 12538)
	err := sup.ReserveRole("tester")
	if !errors.Is(err, ErrBudgetExhausted) {
		t.Fatalf("legacy over-ceiling must globally stop, got %v", err)
	}
	_, _, _, _, _, stopped, stopWhy := sup.Snapshot()
	if !stopped || stopWhy != "max_input_tokens_projection" {
		t.Fatalf("legacy stop expected, got stopped=%v why=%q", stopped, stopWhy)
	}
}

func TestD8LegacyPathAdmitsWhileProjectionFits(t *testing.T) {
	sup := New(Limits{
		MaxAttempts:           10,
		MaxInputTokens:        14000,
		MaxOutputTokens:       -1,
		ReviewerReserveTokens: 0,
	})
	d8Consume(t, sup, "planner", 2217)
	d8Consume(t, sup, "developer", 5200)
	// 7,417 observed + est 4,635 = 12,052 < 14,000 → admits (no reserve).
	if err := sup.ReserveRole("tester"); err != nil {
		t.Fatalf("legacy path must admit while projection fits: %v", err)
	}
	att, _, _, _, _, _, _ := sup.Snapshot()
	if att != 3 {
		t.Fatalf("expected 3 admissions, got %d", att)
	}
}
