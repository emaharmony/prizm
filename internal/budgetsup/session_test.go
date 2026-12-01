package budgetsup

import (
	"path/filepath"
	"testing"
	"time"
)

func TestSessionRestartContinuesLedger(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.json")
	limits := Limits{MaxAttempts: 4, MaxInputTokens: -1, MaxOutputTokens: -1, WallClock: time.Hour}
	s1, err := OpenSession(path, limits)
	if err != nil {
		t.Fatal(err)
	}
	id, err := s1.ReserveWithID()
	if err != nil {
		t.Fatal(err)
	}
	s1.Complete(id, Usage{InputTokens: 3000, OutputTokens: 400})

	// "Restart": a fresh process opens the same ledger path.
	s1.Close()
	s2, err := OpenSession(path, limits)
	if err != nil {
		t.Fatal(err)
	}
	if err := s2.Reserve(); err != nil {
		t.Fatalf("restart must continue, not reset: %v", err)
	}
	st, _, in, out, _, _, _ := s2.Supervisor().Snapshot()
	if st != 2 || in != 3000 || out != 400 {
		t.Fatalf("restart lost ledger: attempts=%d in=%d out=%d", st, in, out)
	}
}

func TestSessionStopPersistsAcrossRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.json")
	limits := Limits{MaxAttempts: 1, MaxInputTokens: -1, MaxOutputTokens: -1, WallClock: time.Hour}
	s1, _ := OpenSession(path, limits)
	if err := s1.Reserve(); err != nil {
		t.Fatal(err)
	}
	if err := s1.Reserve(); err != ErrBudgetExhausted {
		t.Fatal("expected refusal")
	}
	s1.Close()
	s2, _ := OpenSession(path, limits)
	if err := s2.Reserve(); err != ErrBudgetExhausted {
		t.Fatalf("stop reason lost across restart: %v", err)
	}
	_, _, _, _, _, stopped, why := s2.Supervisor().Snapshot()
	if !stopped || why != "max_attempts" {
		t.Fatalf("stopped=%v why=%q", stopped, why)
	}
}

func TestSessionCorruptLedgerStopsAdmission(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.json")
	s1, _ := OpenSession(path, Limits{MaxAttempts: 10, MaxInputTokens: -1, MaxOutputTokens: -1, WallClock: time.Hour})
	if err := s1.Reserve(); err != nil {
		t.Fatal(err)
	}
	s1.Close()
	if werr := writeFile(path, []byte("{not json")); werr != nil {
		t.Fatal(werr)
	}
	s2, err := OpenSession(path, Limits{MaxAttempts: 10, MaxInputTokens: -1, MaxOutputTokens: -1, WallClock: time.Hour})
	if err != nil {
		t.Fatal(err) // session opens, but...
	}
	if err := s2.Reserve(); err != ErrBudgetExhausted {
		t.Fatal("corrupt ledger must stop admission, not re-open budget")
	}
	_, _, _, _, _, _, why := s2.Supervisor().Snapshot()
	if why != "ledger_corrupt" {
		t.Fatalf("why=%q", why)
	}
}

func TestSessionPersistFailureStopsAdmission(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ledger.json")
	s1, _ := OpenSession(path, Limits{MaxAttempts: 10, MaxInputTokens: -1, MaxOutputTokens: -1, WallClock: time.Hour})
	// Make persistence impossible: replace ledger file with a directory.
	if err := osRemove(path); err != nil {
		t.Fatal(err)
	}
	if err := osMkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := s1.Reserve(); err != ErrBudgetExhausted {
		t.Fatal("persist failure must stop admission")
	}
	_, _, _, _, _, _, why := s1.Supervisor().Snapshot()
	if why != "ledger_persist_failed" {
		t.Fatalf("why=%q", why)
	}
}

func TestSessionOutputCeilingStopsAdmission(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.json")
	s1, _ := OpenSession(path, Limits{MaxAttempts: 10, MaxInputTokens: -1, MaxOutputTokens: 1000, WallClock: time.Hour})
	id, _ := s1.ReserveWithID()
	s1.Complete(id, Usage{InputTokens: 100, OutputTokens: 1100})
	if err := s1.Reserve(); err != ErrBudgetExhausted {
		t.Fatal("output ceiling must refuse new admissions after reconciliation")
	}
	_, _, _, _, _, _, why := s1.Supervisor().Snapshot()
	if why != "max_output_tokens_observed" {
		t.Fatalf("why=%q", why)
	}
}

func TestSessionDeadlinePersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.json")
	s1, _ := OpenSession(path, Limits{MaxAttempts: 10, MaxInputTokens: -1, MaxOutputTokens: -1, WallClock: time.Nanosecond})
	time.Sleep(2 * time.Millisecond)
	if err := s1.Reserve(); err != ErrBudgetExhausted {
		t.Fatal("deadline must refuse")
	}
	s1.Close()
	// D2/B12 §3 contract: reopening with DIFFERENT ceilings fails closed as
	// limits_mismatch (the original deadline reason is preserved in the
	// recorded stop reason for audit).
	s2, _ := OpenSession(path, Limits{MaxAttempts: 10, MaxInputTokens: -1, MaxOutputTokens: -1, WallClock: time.Hour})
	if err := s2.Reserve(); err != ErrBudgetExhausted {
		t.Fatal("mismatched reopen must fail closed")
	}
	_, _, _, _, _, _, why := s2.Supervisor().Snapshot()
	if why != "limits_mismatch; original_stop=wall_clock_deadline" {
		t.Fatalf("why=%q", why)
	}
	// Once a ledger has been opened with mismatched authorization it stays
	// poisoned: later matching opens keep the fail-closed reason (an
	// operator must explicitly resolve a poisoned tranche; no silent
	// re-arming).
	s2.Close()
	s3, _ := OpenSession(path, Limits{MaxAttempts: 10, MaxInputTokens: -1, MaxOutputTokens: -1, WallClock: time.Nanosecond})
	if err := s3.Reserve(); err != ErrBudgetExhausted {
		t.Fatal("poisoned ledger must stay stopped even for matching later open")
	}
	_, _, _, _, _, _, whySame := s3.Supervisor().Snapshot()
	if whySame == "" || whySame[:15] != "limits_mismatch" {
		t.Fatalf("poisoned why=%q", whySame)
	}
	s3.Close()
}
