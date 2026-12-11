package workstart

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPromptFingerprintNormalizesWhitespaceAndCase(t *testing.T) {
	a := PromptFingerprint("Build the M2B contract, please!")
	b := PromptFingerprint("  build  the m2b contract, please!  ")
	if a != b {
		t.Fatalf("expected normalized fingerprints to match: %q vs %q", a, b)
	}
	if a == PromptFingerprint("build something else") {
		t.Fatal("different prompts must not share a fingerprint")
	}
	if len(a) != 32 {
		t.Fatalf("fingerprint should be 32 hex chars, got %d", len(a))
	}
}

func TestAcceptanceLedgerFirstAcceptRecordsReplayReturnsExistingRun(t *testing.T) {
	dir := t.TempDir()
	l, err := NewAcceptanceLedger(dir)
	if err != nil {
		t.Fatalf("open ledger: %v", err)
	}

	created, prior, err := l.CheckAndRecord("req-1", "blipbop", "fp-1", "ema", "gl-100")
	if err != nil {
		t.Fatalf("first accept: %v", err)
	}
	if !created || prior != "" {
		t.Fatalf("first accept should create (created=%v prior=%q)", created, prior)
	}

	created, prior, err = l.CheckAndRecord("req-1", "blipbop", "fp-1", "ema", "gl-100")
	if err != nil {
		t.Fatalf("replay accept (same run): %v", err)
	}
	if created || prior != "gl-100" {
		t.Fatalf("replay must be idempotent and return the existing run (created=%v prior=%q)", created, prior)
	}

	// A replay claiming a DIFFERENT run id is a caller bug and must be refused.
	_, _, err = l.CheckAndRecord("req-1", "blipbop", "fp-1", "ema", "gl-999")
	if err == nil || !strings.Contains(err.Error(), "already accepted") {
		t.Fatalf("divergent replay must fail closed, got err=%v", err)
	}
}

func TestAcceptanceLedgerPersistsAcrossReopen(t *testing.T) {
	dir := t.TempDir()
	l1, err := NewAcceptanceLedger(dir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if _, _, err := l1.CheckAndRecord("req-7", "prizm", "fp", "", "gl-777"); err != nil {
		t.Fatalf("record: %v", err)
	}
	l2, err := NewAcceptanceLedger(dir)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	run, ok := l2.PriorRun("req-7")
	if !ok || run != "gl-777" {
		t.Fatalf("ledger must survive reopen: ok=%v run=%q", ok, run)
	}
}

func TestAcceptanceLedgerFailsClosedOnEmptyRequestID(t *testing.T) {
	dir := t.TempDir()
	l, err := NewAcceptanceLedger(dir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if _, _, err := l.CheckAndRecord("  ", "p", "fp", "", "gl-1"); err == nil {
		t.Fatal("empty request_id must be refused")
	}
}

func TestClaimRunIDAppendsSuffixOnClockCollision(t *testing.T) {
	dir := t.TempDir()
	l, err := NewAcceptanceLedger(dir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if _, _, err := l.CheckAndRecord("req-A", "p", "fp", "", "gl-5"); err != nil {
		t.Fatalf("record: %v", err)
	}
	got := l.ClaimRunID("gl-5")
	if got == "gl-5" {
		t.Fatal("claim must not return an already-used run id")
	}
	if !strings.HasPrefix(got, "gl-5-") {
		t.Fatalf("claimed id should be suffixed, got %q", got)
	}
}

func TestActiveFingerprintMatchOnlyMatchesActiveStatuses(t *testing.T) {
	dir := t.TempDir()
	l, err := NewAcceptanceLedger(dir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	active := []ActiveRun{
		{RunID: "gl-1", Status: "progress", ProjectID: "p", Fingerprint: "FP"},
		{RunID: "gl-2", Status: "completed", ProjectID: "p", Fingerprint: "FP"},
		{RunID: "gl-3", Status: "paused", ProjectID: "other", Fingerprint: "FP"},
		{RunID: "gl-4", Status: "paused", ProjectID: "p", Fingerprint: "zzz"},
	}
	dup, err := l.ActiveFingerprintMatch("p", "FP", active)
	if err != nil {
		t.Fatalf("match: %v", err)
	}
	if dup.Duplicate || dup.ExistingRunID != "" {
		t.Fatalf("'progress' is not a stored active status; must not match (got %+v)", dup)
	}
	active[0].Status = "in_progress"
	dup, err = l.ActiveFingerprintMatch("p", "FP", active)
	if err != nil {
		t.Fatalf("match: %v", err)
	}
	if !dup.Duplicate || dup.ExistingRunID != "gl-1" {
		t.Fatalf("in_progress + same fp + same project must match run gl-1 (got %+v)", dup)
	}
}

func TestLoadActiveRunsReadsStateFilesAndFingerprintHook(t *testing.T) {
	dir := t.TempDir()
	states := map[string]string{
		"workflow-gl-10.json": `{"run_id":"gl-10","status":"paused","project_id":"p","prompt_fingerprint":"AAAA"}`,
		"workflow-gl-11.json": `{"run_id":"gl-11","status":"completed","project_id":"p","prompt_fingerprint":"AAAA"}`,
		"workflow-gl-12.json": `{"run_id":"gl-12","status":"in_progress","project_id":"p2"}`, // no fingerprint (pre-P-9)
	}
	for name, body := range states {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	active := LoadActiveRuns(dir, func(runID string) (string, bool) {
		return "AAAA", true
	})
	if len(active) != 2 {
		t.Fatalf("expected 2 active runs (paused+in_progress), got %d: %+v", len(active), active)
	}
	for _, r := range active {
		switch {
		case r.RunID == "gl-10" && r.Fingerprint != "AAAA":
			t.Fatalf("gl-10 should carry fingerprint from hook, got %+v", r)
		case r.RunID == "gl-12" && r.Fingerprint != "AAAA":
			t.Fatalf("gl-12 should carry fingerprint from hook, got %+v", r)
		}
	}
	if _, ok := func() (ActiveRun, bool) {
		for _, r := range active {
			if r.RunID == "gl-11" {
				return r, true
			}
		}
		return ActiveRun{}, false
	}(); ok {
		t.Fatal("completed run must not be listed active")
	}
}

func TestNewAcceptanceLedgerCorruptFileFailsClosed(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ledgerName)
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := NewAcceptanceLedger(dir); err == nil {
		t.Fatal("corrupt ledger must fail closed on open")
	}
}
