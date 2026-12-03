package budgetsup

import (
	"testing"
)

// D9b: the reviewer's admission projection uses the compact-package estimate
// (ReviewerEstimateInput) instead of the compounding session mean, so the
// reviewer can enter and spend its protected tail.

func d9Consume(t *testing.T, sup *Supervisor, role string, observedIn int64) {
	t.Helper()
	id, err := sup.ReserveWithIDRole(role)
	if err != nil {
		t.Fatalf("admit %s: %v", role, err)
	}
	sup.Complete(id, Usage{InputTokens: observedIn})
}

func TestD9bReviewerEstimateAdmitsWhereMeanProjectionRefuses(t *testing.T) {
	sup := New(Limits{
		MaxAttempts:           10,
		MaxInputTokens:        18000,
		MaxOutputTokens:       -1,
		ReviewerReserveTokens: 2000,
		ReviewerEstimateInput: 2500,
	})
	// One 14,976-observed admission (c6run2's exact total). Legacy mean
	// projection for the reviewer: est = 14,976*1.25 = 18,720, projected
	// 33,696 >= ceiling. With the compact estimate: 14,976 + 2,500 = 17,476
	// < 18,000, so the reviewer admits.
	d9Consume(t, sup, "planner", 14976)
	if err := sup.ReserveRole("reviewer"); err != nil {
		t.Fatalf("reviewer must admit via compact estimate: %v", err)
	}
	att, _, in, _, _, _, _ := sup.Snapshot()
	if att != 2 || in != 14976 {
		t.Fatalf("reviewer admission must bill exactly once: att=%d in=%d", att, in)
	}
}

func TestD9bReviewerEstimateExceededStopsNamedTerminal(t *testing.T) {
	sup := New(Limits{
		MaxAttempts:           10,
		MaxInputTokens:        18000,
		MaxOutputTokens:       -1,
		ReviewerReserveTokens: 0,
		ReviewerEstimateInput: 2500,
	})
	d9Consume(t, sup, "planner", 16500)
	// 16,500 + 2,500 = 19,000 >= 18,000: a named terminal stop, not silence.
	err := sup.ReserveRole("reviewer")
	if err == nil {
		t.Fatal("reviewer must refuse when even the compact estimate does not fit")
	}
	_, _, _, _, _, stopped, stopWhy := sup.Snapshot()
	if !stopped || stopWhy != "reviewer_estimate_exceeded" {
		t.Fatalf("named stop expected, got stopped=%v why=%q", stopped, stopWhy)
	}
}

func TestD9bZeroEstimateLegacyStopsAtMeanProjection(t *testing.T) {
	sup := New(Limits{
		MaxAttempts:           10,
		MaxInputTokens:        18000,
		MaxOutputTokens:       -1,
		ReviewerEstimateInput: 0,
	})
	d9Consume(t, sup, "planner", 11000)
	err := sup.ReserveRole("reviewer")
	if err == nil {
		t.Fatal("legacy reviewer projection must refuse: 11,000+13,750 >= 18,000")
	}
	_, _, _, _, _, stopped, stopWhy := sup.Snapshot()
	if !stopped || stopWhy != "max_input_tokens_projection" {
		t.Fatalf("legacy stop expected, got stopped=%v why=%q", stopped, stopWhy)
	}
}

func TestD9bEstimateDoesNotWeakenNonReviewerGuards(t *testing.T) {
	sup := New(Limits{
		MaxAttempts:           10,
		MaxInputTokens:        18000,
		MaxOutputTokens:       -1,
		ReviewerReserveTokens: 2000,
		ReviewerEstimateInput: 2500,
	})
	d9Consume(t, sup, "planner", 8000)
	// Tester: est 10,000 -> projection 18,000; D8 fires role-local FIRST
	// (remaining 0 < 2,000) instead of the mean-based global poison.
	if err := sup.ReserveRole("tester"); err == nil {
		t.Fatal("non-reviewer must be refused into the reviewer tail")
	}
	if sup.lastRoleRefusal != "reviewer_token_reserve_needed" {
		t.Fatalf("expected D8 tail refusal, got %q", sup.lastRoleRefusal)
	}
	// The reviewer enters via its compact estimate and spends the tail:
	// 8,000 + 2,500 = 10,500 < 18,000. Legacy mean projection would have
	// poisoned the ledger (8,000 + 10,000 = 18,000) before this moment.
	if err := sup.ReserveRole("reviewer"); err != nil {
		t.Fatalf("reviewer must admit: %v", err)
	}
}
