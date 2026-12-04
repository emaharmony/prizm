package budgetsup

import (
	"sync"
	"testing"
	"time"
)

func TestAttemptCeiling(t *testing.T) {
	s := New(Limits{MaxAttempts: 3, MaxInputTokens: -1, MaxOutputTokens: -1, WallClock: time.Hour})
	for i := 0; i < 3; i++ {
		if err := s.Reserve(); err != nil {
			t.Fatalf("reserve %d refused: %v", i+1, err)
		}
	}
	if err := s.Reserve(); err != ErrBudgetExhausted {
		t.Fatalf("expected refusal at ceiling, got %v", err)
	}
	_, _, _, _, _, stopped, why := s.Snapshot()
	if !stopped || why != "max_attempts" {
		t.Fatalf("stopped=%v why=%q", stopped, why)
	}
}

func TestInputProjectionAndHeadroom(t *testing.T) {
	// Admission projection = observed totals + in-flight estimate + the next
	// call estimated at max(session average, 2K floor) + headroom.
	// After one completed 10K-input call, the next call projects ~12.5K, so a
	// 12K ceiling refuses; a 25K ceiling admits.
	s := New(Limits{MaxAttempts: 10, MaxInputTokens: 12000, MaxOutputTokens: -1, WallClock: time.Hour})
	id, err := s.ReserveWithID()
	if err != nil {
		t.Fatal(err)
	}
	s.Complete(id, Usage{InputTokens: 10000, OutputTokens: 100})
	if _, err := s.ReserveWithID(); err != ErrBudgetExhausted {
		t.Fatalf("projection did not reserve headroom: %v", err)
	}
	s2 := New(Limits{MaxAttempts: 10, MaxInputTokens: 25000, MaxOutputTokens: -1, WallClock: time.Hour})
	id2, err := s2.ReserveWithID()
	if err != nil {
		t.Fatal(err)
	}
	s2.Complete(id2, Usage{InputTokens: 10000, OutputTokens: 100})
	if err := s2.Reserve(); err != nil {
		t.Fatalf("25K ceiling should admit ~22.5K projection: %v", err)
	}
}

func TestUnknownUsageNeverCountsAsZero(t *testing.T) {
	s := New(Limits{MaxAttempts: 5, MaxInputTokens: 4000, MaxOutputTokens: 1000, WallClock: time.Hour})
	id, err := s.ReserveWithID()
	if err != nil {
		t.Fatal(err)
	}
	s.Complete(id, Usage{UnknownInput: true, UnknownOutput: true})
	_, _, in, ot, unknown, _, _ := s.Snapshot()
	if in != 2000 || ot != 500 {
		t.Fatalf("unknown usage charged as zero: in=%d ot=%d", in, ot)
	}
	if unknown != 2 {
		t.Fatalf("unknown counter=%d", unknown)
	}
}

func TestWallClockDeadline(t *testing.T) {
	s := New(Limits{MaxAttempts: 10, MaxInputTokens: -1, MaxOutputTokens: -1, WallClock: 5 * time.Millisecond})
	if err := s.Reserve(); err != nil {
		t.Fatal(err)
	}
	orig := elapsedReports
	elapsedReports = func(*Supervisor) time.Duration { return 10 * time.Millisecond }
	defer func() { elapsedReports = orig }()
	if err := s.Reserve(); err != ErrBudgetExhausted {
		t.Fatalf("wall clock not enforced: %v", err)
	}
}

func TestStopCancelsAdmissionAndCompletionAccounting(t *testing.T) {
	// 12K input ceiling: 4K observed + ~5K next-call projection admits the
	// second reservation; projection + admission-conservatism is intentional.
	s := New(Limits{MaxAttempts: 10, MaxInputTokens: 12000, MaxOutputTokens: -1, WallClock: time.Hour})
	id, err := s.ReserveWithID()
	if err != nil {
		t.Fatal(err)
	}
	s.Complete(id, Usage{InputTokens: 4000, OutputTokens: 100})
	id2, err := s.ReserveWithID()
	if err != nil {
		t.Fatal(err)
	}
	s.Stop("manual_cancel")
	s.Cancel(id2) // post-stop cancellation: the in-flight slot is dropped
	// Completion of a canceled slot is not double-counted; totals stay honest.
	_, _, in, _, _, stopped, why := s.Snapshot()
	if !stopped {
		t.Fatal("stop not recorded")
	}
	if in != 4000 {
		t.Fatalf("in=%d", in)
	}
	if err := s.Reserve(); err != ErrBudgetExhausted {
		t.Fatalf("post-stop admission allowed: %v", err)
	}
	if why == "" {
		t.Fatal("stop reason empty")
	}
}

func TestConcurrentReservations(t *testing.T) {
	s := New(Limits{MaxAttempts: 50, MaxInputTokens: -1, MaxOutputTokens: -1, WallClock: time.Hour})
	var wg sync.WaitGroup
	admitted := struct {
		n  int
		mu sync.Mutex
	}{}
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := s.Reserve(); err == nil {
				admitted.mu.Lock()
				admitted.n++
				admitted.mu.Unlock()
			}
		}()
	}
	wg.Wait()
	a, _, _, _, _, stopped, why := s.Snapshot()
	if a != 50 || admitted.n != 50 {
		t.Fatalf("attempts=%d admitted=%d (want 50/50)", a, admitted.n)
	}
	if !stopped || why != "max_attempts" {
		t.Fatalf("stopped=%v why=%q", stopped, why)
	}
}

func TestCancelReleasesWithoutCounting(t *testing.T) {
	s := New(Limits{MaxAttempts: 2, MaxInputTokens: -1, MaxOutputTokens: -1, WallClock: time.Hour})
	id, err := s.ReserveWithID()
	if err != nil {
		t.Fatal(err)
	}
	s.Cancel(id)
	id2, err := s.ReserveWithID()
	if err != nil {
		t.Fatalf("cancel must free the slot: %v", err)
	}
	s.Complete(id2, Usage{InputTokens: 10, OutputTokens: 10})
	_, reserved, _, _, _, _, _ := s.Snapshot()
	if reserved != 0 {
		t.Fatalf("reserved=%d after complete", reserved)
	}
}
