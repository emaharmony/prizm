package budgetsup

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSessionLedgerSingleOwner(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.json")
	s1, err := OpenSession(path, Limits{MaxAttempts: 5, MaxInputTokens: -1, MaxOutputTokens: -1})
	if err != nil {
		t.Fatalf("first open: %v", err)
	}
	defer s1.Close()
	// A second concurrent owner must be refused, not fork the accounting.
	_, err = OpenSession(path, Limits{MaxAttempts: 5, MaxInputTokens: -1, MaxOutputTokens: -1})
	if !errors.Is(err, ErrLedgerLocked) {
		t.Fatalf("second open = %v, want ErrLedgerLocked", err)
	}
	// Release allows re-acquisition (restart/resume path).
	if err := s1.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	s2, err := OpenSession(path, Limits{MaxAttempts: 5, MaxInputTokens: -1, MaxOutputTokens: -1})
	if err != nil {
		t.Fatalf("reopen after close: %v", err)
	}
	s2.Close()
}

func TestSessionLockSurvivesLedgerRestore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.json")
	s1, err := OpenSession(path, Limits{MaxAttempts: 1, MaxInputTokens: -1, MaxOutputTokens: -1})
	if err != nil {
		t.Fatal(err)
	}
	id, err := s1.ReserveWithID()
	if err != nil {
		t.Fatal(err)
	}
	s1.Complete(id, Usage{InputTokens: 100, OutputTokens: 10})
	s1.Close()
	s2, err := OpenSession(path, Limits{MaxAttempts: 1, MaxInputTokens: -1, MaxOutputTokens: -1})
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	if got := s2.State(); got.In != 100 || got.Attempts != 1 {
		t.Fatalf("restore lost usage: %+v", got)
	}
}

func TestFingerprintBinding(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.json")
	limits := Limits{MaxAttempts: 5, MaxInputTokens: -1, MaxOutputTokens: -1}
	s1, err := OpenSessionWithFingerprint(path, limits, "v1_AUTHTEST")
	if err != nil {
		t.Fatal(err)
	}
	if s1.State().Attempts != 0 {
		t.Fatal("precondition")
	}
	s1.Close()
	// Same fingerprint: resume works.
	s2, err := OpenSessionWithFingerprint(path, limits, "v1_AUTHTEST")
	if err != nil {
		t.Fatalf("same-fingerprint resume: %v", err)
	}
	if err := s2.Reserve(); err != nil {
		t.Fatalf("same-fingerprint admission: %v", err)
	}
	// Ledger recorded the fingerprint + limits (D2 fix).
	rawLedger, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawLedger), "v1_AUTHTEST") {
		t.Fatalf("fingerprint not persisted: %s", rawLedger)
	}
	if !strings.Contains(string(rawLedger), `"MaxAttempts": 5`) {
		t.Fatalf("limits not persisted: %s", rawLedger)
	}
	s2.Close()
	// Different fingerprint for the same ceilings: refused (wrong file).
	s3, err := OpenSessionWithFingerprint(path, limits, "v1_OTHERTEST")
	if err != nil {
		t.Fatalf("open ok, but admission must stop: %v", err)
	}
	if err := s3.Reserve(); err != ErrBudgetExhausted {
		t.Fatal("fingerprint mismatch must refuse admission")
	}
	s3.Close()
}
