package main

import (
	stdcontext "context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/emaharmony/prizm/internal/orchestrator"
	v2 "github.com/emaharmony/prizm/internal/workflow/v2"
	"github.com/emaharmony/prizm/internal/workstart"
)

// startGuardedRun P-9 tests: refusal paths only (replay, duplicate content,
// ledger missing) — the happy path requires the full gated loop and is covered
// by the workstart ledger unit tests + end-to-end runs.

func nilSimpleCtx() stdcontext.Context { return stdcontext.Background() }

func startGuardTestHandler(t *testing.T, stateDir string) (*WakeHandler, string, *recordingBot) {
	t.Helper()
	wh := &WakeHandler{cfg: &orchestrator.Config{}}
	// Point the wake handler at a minimal workflow config whose global
	// state_persistence_dir is the test's stateDir (this is the path
	// startGuardedRun consults via loadWorkflowConfig).
	wfYaml := "global:\n  state_persistence_dir: " + stateDir + "\n"
	wfPath := filepath.Join(t.TempDir(), "wf.yaml")
	if err := os.WriteFile(wfPath, []byte(wfYaml), 0o644); err != nil {
		t.Fatal(err)
	}
	bot := &recordingBot{}
	wh.bot = bot
	return wh, wfPath, bot
}

func writeActiveStateFile(t *testing.T, dir, runID, status, projectID, fingerprint string) {
	t.Helper()
	body := map[string]any{
		"run_id": runID, "status": status, "project_id": projectID,
		"prompt_fingerprint": fingerprint,
	}
	raw, _ := json.Marshal(body)
	if err := os.WriteFile(filepath.Join(dir, "workflow-"+runID+".json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestStartGuardedRunRejectsMissingRequestID(t *testing.T) {
	stateDir := t.TempDir()
	wh, _, bot := startGuardTestHandler(t, stateDir)
	_, ok := wh.startGuardedRun(nilSimpleCtx(), workstart.Request{Prompt: "x", Channel: "chan"}, "  ", &workstart.Resolution{ProjectID: "p"}, workflowProjectFor(stateDir), "m", nil, nil, "chan")
	if ok {
		t.Fatal("empty request_id must refuse to start (fail-closed)")
	}
	if len(bot.sent) == 0 || !strings.Contains(bot.sent[0].Content, "request_id") {
		t.Fatalf("refusal must surface request_id reason, sent=%v", bot.sent)
	}
}

func TestStartGuardedRunReplaySurfacesExistingRun(t *testing.T) {
	dir := t.TempDir()
	wh, _, bot := startGuardTestHandler(t, dir)
	// Pre-seed the ledger with an accepted request.
	l, err := workstart.NewAcceptanceLedger(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := l.CheckAndRecord("req-1", "p", "fp", "ema", "gl-42"); err != nil {
		t.Fatal(err)
	}
	_, ok := wh.startGuardedRun(nilSimpleCtx(), workstart.Request{Prompt: "x", Channel: "chan", RequestID: "req-1"}, "req-1", &workstart.Resolution{ProjectID: "p"}, workflowProjectFor(dir), "m", nil, nil, "chan")
	if ok {
		t.Fatal("replayed request must not start a second run")
	}
	if len(bot.sent) == 0 || !strings.Contains(bot.sent[0].Content, "gl-42") {
		t.Fatalf("replay notice must name the existing run, sent=%v", bot.sent)
	}
}

func TestStartGuardedRunContentGuardBlocksIdenticalActiveRun(t *testing.T) {
	dir := t.TempDir()
	writeActiveStateFile(t, dir, "gl-7", "paused", "p", workstart.PromptFingerprint("build the thing"))
	wh, _, bot := startGuardTestHandler(t, dir)
	_, ok := wh.startGuardedRun(nilSimpleCtx(), workstart.Request{Prompt: "build the thing", Channel: "chan", RequestID: "req-2"}, "req-2", &workstart.Resolution{ProjectID: "p"}, workflowProjectFor(dir), "m", nil, nil, "chan")
	if ok {
		t.Fatal("identical active run must block a new start")
	}
	if len(bot.sent) == 0 || !strings.Contains(bot.sent[0].Content, "gl-7") {
		t.Fatalf("content-guard refusal must name the active run, sent=%v", bot.sent)
	}

	// Force bypasses the content guard: verified via the standalone guard check
	// (the force path proceeds into the full loop, which needs real infra).
	if dup, derr := workstart.CheckActiveFingerprint("p", workstart.PromptFingerprint("build the thing"), nil); derr != nil || dup.Duplicate {
		t.Fatalf("empty active list must never match, got %+v", dup)
	}
	if dup, derr := workstart.CheckActiveFingerprint("other", "nofp", []workstart.ActiveRun{{RunID: "gl-9", Status: "paused", ProjectID: "other"}}); derr != nil || dup.Duplicate {
		t.Fatalf("fingerprint-less active run must not match, got %+v", dup)
	}
}

func TestStartGuardedRunLedgerUnavailableRefusesClosed(t *testing.T) {
	// Corrupt ledger ⇒ refuse, never start unprotected.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "work-start-ledger.json"), []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	wh, _, bot := startGuardTestHandler(t, dir)
	_, ok := wh.startGuardedRun(nilSimpleCtx(), workstart.Request{Prompt: "x", Channel: "chan", RequestID: "req-4"}, "req-4", &workstart.Resolution{ProjectID: "p"}, workflowProjectFor(dir), "m", nil, nil, "chan")
	if ok {
		t.Fatal("corrupt ledger must fail closed")
	}
	if len(bot.sent) == 0 || !strings.Contains(bot.sent[0].Content, "ledger unavailable") {
		t.Fatalf("ledger refusal must be surfaced, sent=%v", bot.sent)
	}
}

func TestWorkflowStateCarriesPromptFingerprint(t *testing.T) {
	// The state→disk contract the content guard depends on: when fingerprint is
	// set on the state it round-trips through Save/Load.
	dir := t.TempDir()
	st := v2.NewWorkflowState(v2.DefaultConfig())
	st.RunID = "gl-x"
	st.PromptFingerprint = "fp-abc"
	if err := v2.SaveWorkflowState(st, dir); err != nil {
		t.Fatalf("save: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "workflow-gl-x.json"))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var probe struct {
		PromptFingerprint string `json:"prompt_fingerprint"`
	}
	if json.Unmarshal(raw, &probe) != nil || probe.PromptFingerprint != "fp-abc" {
		t.Fatalf("prompt_fingerprint not persisted, got %q", probe.PromptFingerprint)
	}
}

// workflowProjectFor builds a project whose workflow config points the gated
// loop's state_persistence_dir at stateDir (the directory startGuardedRun
// consults for the ledger and workflow-gl-*.json state files).
func workflowProjectFor(stateDir string) *orchestrator.ProjectConfig {
	wfYaml := "global:\n  state_persistence_dir: " + stateDir + "\n"
	wfPath := filepath.Join(stateDir, "wf.yaml")
	if err := os.WriteFile(wfPath, []byte(wfYaml), 0o644); err != nil {
		// The write is into t.TempDir(); failing is a test environment bug.
		panic(err)
	}
	return &orchestrator.ProjectConfig{ID: "p", WorkflowConfig: wfPath}
}
