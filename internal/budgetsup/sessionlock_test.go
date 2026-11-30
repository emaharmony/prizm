package budgetsup

import (
	"errors"
	"path/filepath"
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
