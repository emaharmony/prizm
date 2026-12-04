package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/emaharmony/prizm/internal/budgetsup"
)

// TestSupervisorGatedEvalDriver proves the deterministic harness: a mock
// driver that reserves before every "call", records usage honestly, and
// stops cold when the supervisor refuses. Unknown usage must surface as
// floors, not zeros. No live provider calls are involved.
func TestSupervisorGatedEvalDriver(t *testing.T) {
	dir := t.TempDir()
	ledger := filepath.Join(dir, "ledger.tsv")
	f, err := os.Create(ledger)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	sup := budgetsup.New(budgetsup.Limits{
		MaxAttempts:     5,
		MaxInputTokens:  30000,
		MaxOutputTokens: 8000,
		WallClock:       0, // not exercised here; covered in budgetsup tests
	})
	made := 0
	for made < 20 {
		id, err := sup.ReserveWithID()
		if err != nil {
			break // refuse = stop admitting; no partial work
		}
		made++
		// Simulate a call whose real usage is only visible in ~half the calls.
		var u budgetsup.Usage
		if made%2 == 0 {
			u = budgetsup.Usage{UnknownInput: true, UnknownOutput: true}
		} else {
			u = budgetsup.Usage{InputTokens: 6000, OutputTokens: 1500}
		}
		in, out := sup.Complete(id, u)
		_, _ = f.WriteString("call\t" + itoa(in) + "\t" + itoa(out) + "\n")
	}
	if made > 5 {
		t.Fatalf("supervisor admitted %d > 5 attempts", made)
	}
	_, _, in, out, _, _, _ := sup.Snapshot()
	// 3 known calls: 18K in / 4.5K out; 2 unknown: +2K in / +0.5K out floors
	// → totals 22K in / 5.5K out. Unknown is charged, never zero, and the
	// attempt ceiling keeps the loop at exactly 5 admissions.
	if in != 22000 || out != 5500 {
		t.Fatalf("totals in=%d out=%d (want 22000/5500)", in, out)
	}
	if made != 5 {
		t.Fatalf("made=%d (want exactly 5)", made)
	}
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
