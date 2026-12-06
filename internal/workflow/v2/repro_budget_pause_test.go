package v2

import (
	"context"
	"testing"
	"time"
)

// Regression guards for the 2026-12-05 BlipBop hollow-run failure mode
// (runs gl-1796509466 / gl-1796514965).

// Scenario A — wall-clock budget expires while the engine is blocked on the
// FEEDBACK_PRE gate, and a late approval then arrives: the pause clock
// (budgetClock) does not burn budget, so the run resumes normally and
// EXECUTION/REPORT genuinely execute (with the tiny test LLM). The engine
// must NOT hollow-finalize: no phase may complete with zero iterations after
// a budget hit.
func TestDriveLateApprovalAfterBudgetDeadlineDoesNotFakeComplete(t *testing.T) {
	cfg := &WorkflowConfig{
		Name: "harness", Version: 1,
		Global: GlobalConfig{MaxTotalTime: "150ms"},
		Phases: []PhaseConfig{
			{Name: "PROBE", Type: "probe", MaxIterations: 5,
				Gate:     GateConfig{Type: "assumption_threshold", Threshold: 2.0},
				Fallback: FallbackConfig{OnMaxIterations: "proceed_with_open_assumptions"}},
			{Name: "FEEDBACK_PRE", Type: "feedback_pre",
				Gate: GateConfig{Type: "approval"}},
			{Name: "EXECUTION", Type: "execution", MaxIterations: 5,
				Gate:     GateConfig{Type: "task_completion", Mode: "partial_allowed"},
				Fallback: FallbackConfig{OnMaxIterations: "proceed_with_partial_plan"}},
			{Name: "REPORT", Type: "report", MaxIterations: 5},
		},
	}
	em := &captureEmitter{}
	engine := NewEngine(cfg, em, nil)

	calls := 0
	llm := func(_ context.Context, _ []Message) (string, int, int, error) {
		calls++
		// PROBE completes fast by declaring an assumption, then the run pauses.
		return `ASSUMPTION: a | confidence: 1.0 | criticality: low` + "\n" + `{"type":"final","content":"probe done"}`, 1, 1, nil
	}

	// Deliver an approval AFTER the wall-clock deadline has passed.
	go func() {
		time.Sleep(400 * time.Millisecond)
		engine.externalEvent <- ExternalEvent{
			Type:          "approval",
			CorrelationID: engine.state.RunID,
			Source:        "test",
			Data:          map[string]any{"decision": "approved"},
		}
	}()

	state, err := engine.Drive(context.Background(), llm, noopTool, DriveOptions{SystemPrompt: "s", UserPrompt: "u"})
	if err != nil {
		t.Fatalf("Drive returned error: %v", err)
	}

	// The gate wait is paused time — even though 400ms (> the 150ms budget)
	// elapsed in wall-clock terms, the approval at the gate resumes the run
	// with budget intact, so EXECUTION and REPORT really run.
	if state.Status != StatusCompleted {
		t.Fatalf("with pause-clock budgeting the run should complete normally after late approval (status=%s, llm calls=%d)", state.Status, calls)
	}
	exec := state.PhaseStates["EXECUTION"]
	report := state.PhaseStates["REPORT"]
	if exec == nil || exec.Iterations == 0 {
		t.Fatalf("budget must NOT charge human-wait time: EXECUTION should have run for real (iters=%d, llm calls=%d)", execIf(exec), calls)
	}
	if report == nil || report.Iterations == 0 {
		t.Fatalf("REPORT should have run for real after resume (iters=%d)", repIf(report))
	}
}

func execIf(ps *PhaseState) int {
	if ps == nil {
		return -1
	}
	return ps.Iterations
}

func repIf(ps *PhaseState) int {
	if ps == nil {
		return -1
	}
	return ps.Iterations
}

// Scenario B — the pause itself ends via context death while still paused
// (the production cascade trigger). Drive must return an error, keep the run
// StatusPaused, and must NOT sweep EXECUTION/REPORT through
// recordGate/Exit/advance (no hollow completion).
func TestDriveBudgetExpiresDuringHumanWaitThenApprovalArrives(t *testing.T) {
	cfg := &WorkflowConfig{
		Name: "harness", Version: 1,
		Global: GlobalConfig{MaxTotalTime: "1s"},
		Phases: []PhaseConfig{
			{Name: "PROBE", Type: "probe", MaxIterations: 3,
				Gate:     GateConfig{Type: "assumption_threshold", Threshold: 2.0},
				Fallback: FallbackConfig{OnMaxIterations: "proceed_with_open_assumptions"}},
			{Name: "FEEDBACK_PRE", Type: "feedback_pre",
				Gate: GateConfig{Type: "approval"}},
			{Name: "EXECUTION", Type: "execution", MaxIterations: 5,
				Gate:     GateConfig{Type: "task_completion", Mode: "partial_allowed"},
				Fallback: FallbackConfig{OnMaxIterations: "proceed_with_partial_plan"}},
			{Name: "REPORT", Type: "report", MaxIterations: 5},
		},
	}
	em := &captureEmitter{}
	engine := NewEngine(cfg, em, nil)

	calls := 0
	llm := func(_ context.Context, _ []Message) (string, int, int, error) {
		calls++
		return "ASSUMPTION: a | confidence: 0.99 | criticality: low\nREPORT_COMPLETE\n{\"type\":\"final\",\"content\":\"probe done\"}", 1, 1, nil
	}

	fbEntered := make(chan struct{}, 1)
	go func() {
		// wait until feedback entered (poll events)
		for {
			if em.has("feedback.requested") {
				fbEntered <- struct{}{}
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()

	// The caller's run context dies while the engine sits paused at the gate
	// (production: wake_handler 60m WithTimeout). No approval ever arrives.
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-fbEntered
		time.Sleep(200 * time.Millisecond)
		cancel()
	}()

	state, err := engine.Drive(ctx, llm, noopTool, DriveOptions{SystemPrompt: "s", UserPrompt: "u"})
	if err == nil {
		t.Fatalf("Drive must fail honestly when the run context ends mid-pause (status=%s llm=%d)", state.Status, calls)
	}
	if state.Status != StatusPaused {
		t.Fatalf("status must stay paused after context death at a gate (got %s)", state.Status)
	}
	if exec := state.PhaseStates["EXECUTION"]; exec != nil && exec.Iterations > 0 {
		t.Fatalf("EXECUTION must not run after context death (iters=%d)", exec.Iterations)
	}
}
