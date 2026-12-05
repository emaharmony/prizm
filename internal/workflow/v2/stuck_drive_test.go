package v2

import (
	"context"
	"testing"
)

// Integration: the PRODUCTION path (Engine.Drive) must fall through a stuck
// phase. Replays the gl-1796447818 shape: a non-completing model that never
// resolves assumptions — the guard must cut the phase off instead of burning
// the full iteration budget.
func TestDriveStuckPhaseFallsThrough(t *testing.T) {
	cfg := &WorkflowConfig{
		Name: "stuck-drive", Version: 1,
		Global: GlobalConfig{MaxTotalIterations: 100},
		Phases: []PhaseConfig{
			{Name: "PROBE", Type: "probe", MaxIterations: 0, StuckAfter: 4,
				Gate: GateConfig{Type: "assumption_threshold", Threshold: 99.0}}, // unbeatable
			{Name: "RESEARCH", Type: "research", MaxIterations: 2,
				Gate: GateConfig{Type: "confidence_threshold", Threshold: 0.0, Domains: []string{"test"}}},
		},
	}
	em := &captureEmitter{}
	engine := NewEngine(cfg, em, nil)
	calls := 0
	llm := func(_ context.Context, _ []Message) (string, int, int, error) {
		calls++
		return "thinking... still no evidence", 10, 5, nil
	}
	tool := func(_ context.Context, _ string, _ *ToolRequest) (string, error) {
		return "ok", nil
	}
	st, err := engine.Drive(context.Background(), llm, tool, DriveOptions{})
	if err != nil {
		t.Fatalf("Drive error: %v", err)
	}
	// PROBE must have been cut off by the guard after ~4-6 iterations, not
	// maxed to 100 — and the run must have advanced to RESEARCH (or further, if
	// RESEARCH's confidence gate auto-passed at threshold 0 with injected defaults).
	if st.CurrentPhase() == "PROBE" && st.Status == StatusInProgress {
		t.Fatalf("run never left the stuck PROBE phase")
	}
	if st.PhaseStates["RESEARCH"] == nil {
		t.Fatalf("run should have advanced past PROBE to RESEARCH; status=%s", st.Status)
	}
	// phase.stuck event must be present in the event stream.
	if em.count("phase.stuck") == 0 {
		t.Fatalf("phase.stuck event not emitted")
	}
	_ = calls
}
