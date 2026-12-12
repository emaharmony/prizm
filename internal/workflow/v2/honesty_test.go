package v2

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// m1State builds a minimal valid WorkflowState for honesty tests.
func m1State() *WorkflowState {
	return &WorkflowState{RunID: "gl-m1", Plan: &PlanGraph{}}
}

// M1 (governed delivery) repro tests. Milestone exit criteria:
// a run claiming ✅ on tasks whose files don't exist ends
// completed_with_deficiencies with the deficiency named; a hollow plan
// fails loudly instead of gating a human on nothing.

func m1Task(id, status string, artifacts []string) PlanTask {
	t := PlanTask{ID: id, Description: "task " + id, Agent: "prizm", Status: status}
	if artifacts != nil {
		t.Artifacts = &TaskArtifacts{FilePaths: artifacts}
	}
	return t
}

func TestReconcileDemotesClaimedCompleteWithMissingArtifacts(t *testing.T) {
	dir := t.TempDir()
	// Real file exists for T1; T2 points at nothing.
	if err := os.WriteFile(filepath.Join(dir, "deliverable.md"), []byte("real"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := m1State()
	s.RunID = "gl-m1-test"
	s.Plan = &PlanGraph{Tasks: []PlanTask{
		m1Task("T1", "completed", []string{"deliverable.md"}),
		m1Task("T2", "completed", []string{"missing/or/deliverable.json"}),
	}}
	rec := s.ReconcilePlanTasks(dir, true)
	if rec.Demoted != 1 || !rec.Deficient {
		t.Fatalf("expected 1 demotion, got %+v", rec)
	}
	got := s.Plan.Tasks[0]
	if got.Status != "completed" {
		t.Fatalf("T1 with existing artifact must stay completed, got %s", got.Status)
	}
	got2 := s.Plan.Tasks[1]
	if got2.Status != "failed" {
		t.Fatalf("T2 with missing artifact must be demoted to failed, got %s", got2.Status)
	}
}

func TestReconcileDemotesPendingAtFinal(t *testing.T) {
	dir := t.TempDir()
	s := m1State()
	s.RunID = "gl-m1-test2"
	s.Plan = &PlanGraph{Tasks: []PlanTask{
		m1Task("T1", "pending", nil),
		m1Task("T2", "in_progress", nil),
	}}
	rec := s.ReconcilePlanTasks(dir, true)
	if rec.PendingFailed != 2 || !rec.Deficient {
		t.Fatalf("expected 2 pending-failed demotions, got %+v", rec)
	}
	for i, want := range []string{"failed", "failed"} {
		if s.Plan.Tasks[i].Status != want {
			t.Fatalf("task %d: want %s got %s", i, want, s.Plan.Tasks[i].Status)
		}
	}
}

func TestReconcileNonFinalLeavesRunTasksUntouched(t *testing.T) {
	dir := t.TempDir()
	s := m1State()
	s.Plan = &PlanGraph{Tasks: []PlanTask{m1Task("T1", "in_progress", nil)}}
	rec := s.ReconcilePlanTasks(dir, false)
	if rec.Deficient || rec.PendingFailed != 0 {
		t.Fatalf("non-final sweep must not demote running tasks: %+v", rec)
	}
	if s.Plan.Tasks[0].Status != "in_progress" {
		t.Fatalf("non-final sweep must not mutate status, got %s", s.Plan.Tasks[0].Status)
	}
}

func TestReconcileVerifiesExistingArtifactsPass(t *testing.T) {
	dir := t.TempDir()
	// both deliverables really exist
	if err := os.WriteFile(filepath.Join(dir, "RUNS.md"), []byte("evidence"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "out"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "out", "data.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := m1State()
	s.Plan = &PlanGraph{Tasks: []PlanTask{m1Task("T1", "completed", []string{"RUNS.md", "out"})}}
	rec := s.ReconcilePlanTasks(dir, true)
	if rec.Deficient {
		t.Fatalf("honest completed run must not be deficient: %+v", rec)
	}
	if rec.Completed != 1 {
		t.Fatalf("want completed=1, got %+v", rec)
	}
}

func TestReconcileUpgradesNothing(t *testing.T) {
	dir := t.TempDir()
	s := m1State()
	s.Plan = &PlanGraph{Tasks: []PlanTask{m1Task("T1", "failed", []string{"whatever.json"})}}
	_ = s.ReconcilePlanTasks(dir, true)
	if s.Plan.Tasks[0].Status != "failed" {
		t.Fatalf("engine must never upgrade failed -> anything, got %s", s.Plan.Tasks[0].Status)
	}
}

func TestZeroByteArtifactIsNotDelivered(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "empty.md"), []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	s := m1State()
	s.Plan = &PlanGraph{Tasks: []PlanTask{m1Task("T1", "completed", []string{"empty.md"})}}
	rec := s.ReconcilePlanTasks(dir, true)
	if !rec.Deficient || rec.Demoted != 1 {
		t.Fatalf("zero-byte deliverable must be demoted: %+v", rec)
	}
}

// --- M1.3: hollow-plan PLAN-exit enforcement (P-12 repro) ---

func m1PlanConfig() *WorkflowConfig {
	return &WorkflowConfig{
		Name:    "m1-plan-loop",
		Version: 1,
		Global:  GlobalConfig{MaxTotalIterations: 12},
		Phases: []PhaseConfig{
			{Name: "PLAN", Type: "plan", MaxIterations: 3, AllowedTools: []string{"plan_create"},
				Gate: GateConfig{Type: "plan_completeness", Threshold: 0.5,
					Weights: map[string]float64{"tasks_identified": 0.5, "resources_assigned": 0.5}}},
			{Name: "FEEDBACK_PRE", Type: "feedback_pre", MaxIterations: 1,
				Gate: GateConfig{Type: "approval", Approvers: []string{"ema"}, Mode: "require_any"}},
			{Name: "REPORT", Type: "report", MaxIterations: 3, Gate: GateConfig{Type: "report_completeness"}},
		},
	}
}

func TestHollowPlanRetriesThenFailsInsteadOfGatingHuman(t *testing.T) {
	emitter := &signalEmitter{paused: make(chan string, 4)}
	engine := NewEngine(m1PlanConfig(), emitter, nil)
	// Model keeps claiming PLAN_COMPLETE with an empty plan (gl-1797030863).
	llm := func(_ context.Context, _ []Message) (string, int, int, error) {
		return "PLAN_COMPLETE\n" + `{"type":"final","content":"plan is perfect"}`, 1, 1, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	state, err := engine.Drive(ctx, llm, noopTool, DriveOptions{SystemPrompt: "s", UserPrompt: "u"})
	// Drive must fail loudly rather than pause at FEEDBACK_PRE gating nothing.
	if err == nil {
		t.Fatalf("hollow-plan run must fail, not gate a human; state status=%s paused=%q", state.Status, state.PauseReason)
	}
	if !strings.Contains(err.Error(), "no usable plan") {
		t.Fatalf("error must name the hollow-plan cause, got: %v", err)
	}
	if state.Status != StatusFailed {
		t.Fatalf("want failed, got %s", state.Status)
	}
	if state.PauseReason != "" {
		t.Fatalf("failed hollow-plan run must not be mid-pause; reason=%q", state.PauseReason)
	}
}

func TestSubstantivePlanPassesIntegrityAndProceeds(t *testing.T) {
	emitter := &signalEmitter{paused: make(chan string, 4)}
	engine := NewEngine(m1PlanConfig(), emitter, nil)
	llm := func(_ context.Context, _ []Message) (string, int, int, error) {
		switch engine.GetState().CurrentPhase() {
		case "PLAN":
			return planResponse(), 1, 1, nil
		case "REPORT":
			return reportResponse(), 1, 1, nil
		default:
			return `{"type":"final","content":"noop"}`, 1, 1, nil
		}
	}
	go func() {
		<-emitter.paused
		engine.GetExternalEventChannel() <- ExternalEvent{
			Type: "approval", Source: "test",
			Data: map[string]any{"decision": "approved", "reviewer": "ema"},
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	state, err := engine.Drive(ctx, llm, noopTool, DriveOptions{SystemPrompt: "s", UserPrompt: "u"})
	if err != nil {
		t.Fatalf("Drive returned error: %v", err)
	}
	// T1 plans a task but the test's REPORT-only harness never executes it;
	// with no artifacts declared the engine can neither confirm nor refute —
	// but never-started IS refutable, so the run ends with known deficiencies.
	if state.Status != StatusCompletedWithDeficiencies {
		t.Fatalf("planned-but-never-run task must surface deficiencies, got %s", state.Status)
	}
	if state.Reconciliation == nil || len(state.Reconciliation.Facts) == 0 {
		t.Fatalf("reconciliation facts must be recorded: %+v", state.Reconciliation)
	}
}

// --- M1.4: deficient runs render deficiencies; honest runs complete clean ---

func TestDriveFinalDemotionProducesCompletedWithDeficiencies(t *testing.T) {
	// Single PLAN-only run whose tasks never run: final reconciliation must
	// flip StatusCompleted → completed_with_deficiencies (never-started ≠ done).
	cfg := m1PlanConfig()
	cfg.Phases = cfg.Phases[:1]
	cfg.Phases[0].MaxIterations = 1
	cfg.Global.AutoApprove = true
	emitter := &signalEmitter{paused: make(chan string, 4)}
	engine := NewEngine(cfg, emitter, nil)
	llm := func(_ context.Context, _ []Message) (string, int, int, error) {
		return "TASK: T1 | description: never runs | agent: | success: exists\n" +
			"PLAN_COMPLETE\n" + `{"type":"final","content":"done"}`, 1, 1, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	state, err := engine.Drive(ctx, llm, noopTool, DriveOptions{SystemPrompt: "s", UserPrompt: "u"})
	if err != nil {
		t.Fatalf("single-phase run should complete: %v", err)
	}
	if state.Status != StatusCompletedWithDeficiencies {
		t.Fatalf("never-started tasks must yield completed_with_deficiencies, got %s", state.Status)
	}
	if state.Reconciliation == nil || !state.Reconciliation.Deficient {
		t.Fatalf("reconciliation must be recorded on state: %+v", state.Reconciliation)
	}
	out := FormatFinalReport(state)
	if !strings.Contains(out, "completed_with_deficiencies") && !strings.Contains(out, "Engine Reconciliation Deficiencies") {
		t.Fatalf("report must show the deficiency story:\n%s", out)
	}
}

func TestFinalReportRendersReconciliationDeficiencies(t *testing.T) {
	s := m1State()
	s.Plan = &PlanGraph{Tasks: []PlanTask{m1Task("T2", "completed", []string{"nowhere/g.md"})}}
	rec := s.ReconcilePlanTasks(t.TempDir(), true)
	if !rec.Deficient {
		t.Fatal("precondition: demotion expected")
	}
	out := FormatFinalReport(s)
	if !strings.Contains(out, "Engine Reconciliation Deficiencies") {
		t.Fatalf("report must surface engine deficiencies:\n%s", out)
	}
	if !strings.Contains(out, "nowhere/g.md") {
		t.Fatalf("report must name the missing deliverable:\n%s", out)
	}
}

func TestPlanPreviewWarnsOnEmptyPlan(t *testing.T) {
	s := m1State()
	s.Plan = &PlanGraph{Tasks: []PlanTask{}}
	out := FormatPlanForApproval(s, []string{"ema"})
	if !strings.Contains(out, "Plan produced no tasks") {
		t.Fatalf("approval card must warn on empty plan:\n%s", out)
	}
}
