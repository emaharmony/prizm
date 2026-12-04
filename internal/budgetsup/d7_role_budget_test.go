package budgetsup

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestRoleBudgetRefusesOnlyThatRole(t *testing.T) {
	sup := New(Limits{
		MaxAttempts:        10,
		MaxInputTokens:     -1,
		MaxOutputTokens:    -1,
		RoleAttemptBudgets: map[string]int{"tester": 2},
	})
	// tester: two admissions fine.
	if err := sup.ReserveRole("tester"); err != nil {
		t.Fatal(err)
	}
	if err := sup.ReserveRole("tester"); err != nil {
		t.Fatal(err)
	}
	if err := sup.ReserveRole("tester"); !errors.Is(err, ErrRoleExhausted) {
		t.Fatalf("third tester admission must be ErrRoleExhausted, got %v", err)
	}
	// The role-level refusal must NOT poison the ledger: reviewer still admits.
	if err := sup.ReserveRole("reviewer"); err != nil {
		t.Fatalf("reviewer must admit after tester role exhaustion: %v", err)
	}
	// Global counters still charged exactly for real reservations (2 tester + 1 reviewer).
	att, _, in, ot, unk, stopped, _ := sup.Snapshot()
	if att != 3 || in != 0 || ot != 0 || unk != 0 || stopped {
		t.Fatalf("role refusal must consume nothing: att=%d in=%d ot=%d unk=%d stopped=%v", att, in, ot, unk, stopped)
	}
	if sup.lastRoleRefusal != "role_attempt_ceiling:tester" {
		t.Fatalf("refusal telemetry missing: %q", sup.lastRoleRefusal)
	}
	// Empty-role legacy calls bypass per-role and reviewer logic entirely.
	if err := sup.Reserve(); err != nil {
		t.Fatalf("legacy Reserve must bypass role ledger: %v", err)
	}
}

func TestReviewerReserveProtectsTail(t *testing.T) {
	sup := New(Limits{
		MaxAttempts:     5,
		MaxInputTokens:  -1,
		MaxOutputTokens: -1,
		ReviewerReserve: 2,
	})
	// 3 non-reviewer invocations fit (5 - reserve 2).
	for i := 0; i < 3; i++ {
		if err := sup.ReserveRole("tester"); err != nil {
			t.Fatalf("tester admission %d must fit before reserve boundary: %v", i+1, err)
		}
	}
	if err := sup.ReserveRole("tester"); !errors.Is(err, ErrReviewerReserveNeeded) {
		t.Fatalf("4th tester admission must hit reviewer reserve, got %v", err)
	}
	if err := sup.ReserveRole("reviewer"); err != nil {
		t.Fatalf("reviewer must admit inside its reserve: %v", err)
	}
	if err := sup.ReserveRole("reviewer"); err != nil {
		t.Fatalf("reviewer second admission must fit: %v", err)
	}
	if err := sup.ReserveRole("reviewer"); !errors.Is(err, ErrBudgetExhausted) {
		t.Fatalf("reviewer beyond global ceiling must be refused: %v", err)
	}
}

func TestRoleAttemptsPersistThroughSnapshot(t *testing.T) {
	sup := New(Limits{MaxAttempts: 6, MaxInputTokens: -1, MaxOutputTokens: -1, RoleAttemptBudgets: map[string]int{"developer": 2}, ReviewerReserve: 1})
	if err := sup.ReserveRole("developer"); err != nil {
		t.Fatal(err)
	}
	st := sup.SnapshotState()
	if st.RoleAttempts["developer"] != 1 {
		t.Fatalf("snapshot must carry role attempts: %+v", st.RoleAttempts)
	}
	// Restore into a fresh supervisor (restart path) and verify the bound holds.
	fresh := New(Limits{MaxAttempts: 6, MaxInputTokens: -1, MaxOutputTokens: -1, RoleAttemptBudgets: map[string]int{"developer": 2}, ReviewerReserve: 1})
	raw, _ := json.Marshal(st)
	var restored State
	if err := json.Unmarshal(raw, &restored); err != nil {
		t.Fatal(err)
	}
	fresh.Restore(restored)
	if err := fresh.ReserveRole("developer"); err != nil {
		t.Fatal(err)
	}
	if err := fresh.ReserveRole("developer"); !errors.Is(err, ErrRoleExhausted) {
		t.Fatalf("restored role counter must enforce the bound: %v", err)
	}
	att, _, _, _, _, _, _ := fresh.Snapshot()
	if att != 2 {
		t.Fatalf("fresh supervisor must inherit restored global attempts (1) + its own admission (1): %d", att)
	}
	if fresh.roleAttempts["developer"] != 2 {
		t.Fatalf("restored role counter must track the new admission: %+v", fresh.roleAttempts)
	}
}

func TestWallClockStillUntouchedByRoleAccounting(t *testing.T) {
	sup := New(Limits{
		MaxAttempts:        10,
		MaxInputTokens:     -1,
		MaxOutputTokens:    -1,
		WallClock:          time.Nanosecond,
		RoleAttemptBudgets: map[string]int{"tester": 5},
	})
	time.Sleep(time.Millisecond)
	err := sup.ReserveRole("tester")
	if !errors.Is(err, ErrBudgetExhausted) {
		t.Fatalf("wall deadline must still stop: %v", err)
	}
}
