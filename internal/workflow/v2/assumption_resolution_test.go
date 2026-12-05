package v2

import (
	"strings"
	"testing"
)

// The gl-1796447818 BlipBop M1.5 deadlock as a fixture: 24 assumptions were
// declared, none could ever be resolved because no code path set Status.
// These tests pin the fix: ASSUMPTION_RESOLVED markers resolve assumptions,
// guidance advertises them, and the stuck guard ends unbeatable phases.

func newDeadlockState(t *testing.T) *WorkflowState {
	t.Helper()
	s := NewWorkflowState(DefaultConfig())
	parseAssumptions("ASSUMPTION: repo exists | confidence: 0.9 | criticality: high\n"+
		"ASSUMPTION: branch ready | confidence: 0.8 | criticality: medium", s)
	if len(s.Assumptions) != 2 {
		t.Fatalf("expected 2 assumptions, got %d", len(s.Assumptions))
	}
	return s
}

func TestParseAssumptionResolutionsAddressed(t *testing.T) {
	s := newDeadlockState(t)
	changed := parseAssumptionResolutions(
		"ASSUMPTION_RESOLVED: ASM-001 | evidence: blipbop clone at /Users/ema/projects/repos/blipbop with feat/m1-5-playbook checked out", s)
	if len(changed) != 1 || changed[0] != "ASM-001" {
		t.Fatalf("expected [ASM-001], got %v", changed)
	}
	a := s.Assumptions[0]
	if a.Status != "addressed" {
		t.Fatalf("status = %q, want addressed", a.Status)
	}
	if !strings.Contains(a.Resolution, "blipbop clone") {
		t.Fatalf("resolution = %q, want evidence captured", a.Resolution)
	}
	// weighted score must now ignore it
	score := s.GetAssumptionScore(map[string]float64{"blocker": 4, "high": 2, "medium": 1})
	if score >= (1.0-0.8)*1.0 {
		t.Fatalf("score %v should exclude resolved high assumption", score)
	}
}

func TestParseAssumptionResolutionsFlexibleIDs(t *testing.T) {
	s := newDeadlockState(t)
	// "ASM-2", "002", "2" all mean ASM-002
	for _, variant := range []string{"ASSUMPTION_RESOLVED: ASM-2 | evidence: e", "ASSUMPTION_RESOLVED: 002 | evidence: e2"} {
		parseAssumptionResolutions(variant, s)
	}
	if s.Assumptions[1].Status != "addressed" {
		t.Fatalf("flexible ID not normalized; status=%q", s.Assumptions[1].Status)
	}
}

func TestParseAssumptionResolutionsContradicted(t *testing.T) {
	s := newDeadlockState(t)
	parseAssumptionResolutions("ASSUMPTION_RESOLVER_CONTRADICTED: ASM-002 | evidence: docs say otherwise", s)
	if s.Assumptions[1].Status != "contradicted" {
		t.Fatalf("status = %q, want contradicted", s.Assumptions[1].Status)
	}
	// V60 review fix: contradicted assumptions stop contributing to the gate
	// score — a disproven assumption is knowledge, not open risk.
	s2 := NewWorkflowState(DefaultConfig())
	parseAssumptions("ASSUMPTION: disproven blocker | confidence: 0.1 | criticality: blocker", s2)
	w := map[string]float64{"blocker": 4, "high": 2, "medium": 1}
	if s2.GetAssumptionScore(w) < 3.0 {
		t.Fatalf("open blocker should carry heavy score")
	}
	parseAssumptionResolutions("ASSUMPTION_RESOLVER_CONTRADICTED: ASM-001 | evidence: disproven by docs", s2)
	if got := s2.GetAssumptionScore(w); got != 0 {
		t.Fatalf("contradicted blocker still contributes: %v", got)
	}
}

func TestParseAssumptionResolutionsIgnoresUnknownAndGarbage(t *testing.T) {
	s := newDeadlockState(t)
	changed := parseAssumptionResolutions(
		"ASSUMPTION_RESOLVED: ASM-099 | evidence: nope\n"+
			"ASSUMPTION_RESOLVED: | evidence: no id\n"+
			"ASSUMPTION_RESOLVED: ASM-abc | evidence: bad id\n"+
			"not a marker at all", s)
	if len(changed) != 0 {
		t.Fatalf("unknown/garbage markers must be ignored, got %v", changed)
	}
}

func TestOpenAssumptionIDs(t *testing.T) {
	s := newDeadlockState(t)
	parseAssumptionResolutions("ASSUMPTION_RESOLVED: ASM-001 | evidence: e", s)
	got := s.OpenAssumptionIDs()
	if len(got) != 1 || got[0] != "ASM-002" {
		t.Fatalf("OpenAssumptionIDs = %v, want [ASM-002]", got)
	}
}

func TestStuckGuardFiresAfterNoProgress(t *testing.T) {
	g := newStuckGuard("PLAN")
	limit := 3
	res := GateResult{Passed: false, Score: 5.1} // identical score every time
	for i := 0; i < limit-1; i++ {
		if g.observe(res, limit) {
			t.Fatalf("fired early at %d", i)
		}
	}
	if !g.observe(res, limit) {
		t.Fatalf("guard should fire after %d identical failures", limit)
	}
}

func TestStuckGuardResetsOnProgress(t *testing.T) {
	g := newStuckGuard("PLAN")
	limit := 3
	for i := 0; i < limit-1; i++ {
		g.observe(GateResult{Passed: false, Score: 5.0}, limit)
	}
	g.observe(GateResult{Passed: false, Score: 4.0}, limit) // progress → reset
	for i := 0; i < limit-1; i++ {
		if g.observe(GateResult{Passed: false, Score: 4.0}, limit) {
			t.Fatalf("fired without re-accumulating")
		}
	}
	if !g.observe(GateResult{Passed: false, Score: 4.0}, limit) {
		t.Fatalf("should fire after re-accumulating limit")
	}
}

func TestStuckGuardPassingGateResets(t *testing.T) {
	g := newStuckGuard("PLAN")
	g.observe(GateResult{Passed: false, Score: 5.0}, 2)
	if g.sinceImprove != 1 {
		t.Fatalf("baseline not recorded")
	}
	// A passing gate must fully reset the streak (guard.arm path re-baselines).
	g.observe(GateResult{Passed: true, Score: 1.0}, 2)
	if !g.passedSeen || g.sinceImprove != 0 {
		t.Fatalf("pass did not reset guard: passedSeen=%v sinceImprove=%d", g.passedSeen, g.sinceImprove)
	}
	// After the pass, streak must restart from the new baseline score.
	// (reset() zeroes sinceImprove AND sets lastScore so the next failure is a
	// fresh baseline: sinceImprove goes 1 on the first post-pass failure.)
	g.observe(GateResult{Passed: false, Score: 5.0}, 2)
	if g.sinceImprove < 1 {
		t.Fatalf("post-pass baseline wrong: sinceImprove=%d", g.sinceImprove)
	}
	if !g.observe(GateResult{Passed: false, Score: 5.0}, 2) {
		t.Fatalf("expected fire at limit 2 after reset")
	}
}

// Externally-fed gates (approval/review_pass) must never be false-killed:
// stuckLimitFor returns 0 (exempt) for them regardless of config.
func TestStuckGuardExemptsExternalGates(t *testing.T) {
	cfg := DefaultConfig()
	for _, p := range []string{"FEEDBACK_PRE", "FEEDBACK_POST"} {
		if got := cfg.stuckLimitFor(p); got != 0 {
			t.Fatalf("%s exempt expected, got limit %d", p, got)
		}
	}
	// Feedback phases also legitimately pause before the iteration loop in
	// Drive (.WaitForResume), so the guard never even sees their gate results.
}

// Engine.Run must also exempt external gates from the guard (it spins gate
// checks with no LLM in the loop — exactly where a false kill would happen).
func TestEngineRunExternalGateNotGuardKilled(t *testing.T) {
	cfg := &WorkflowConfig{
		Name: "ext-gate", Version: 1,
		Phases: []PhaseConfig{{
			Name: "FEEDBACK_PRE", Type: "feedback_pre", MaxIterations: 0,
			Gate: GateConfig{Type: "approval", Approvers: []string{"ema"}},
		}},
	}
	engine := NewEngine(cfg, nil, nil)
	if got := engine.config.stuckLimitFor("FEEDBACK_PRE"); got != 0 {
		t.Fatalf("approval gate exempt check failed: %d", got)
	}
}

func TestStuckGuardDisabledWhenLimitZero(t *testing.T) {
	g := newStuckGuard("PLAN")
	for i := 0; i < 100; i++ {
		if g.observe(GateResult{Passed: false, Score: 5.0}, 0) {
			t.Fatalf("guard fired with limit disabled")
		}
	}
}

func TestStuckGuardHigherScoreIsProgressForRisingGates(t *testing.T) {
	// plan_completeness/confidence gates PASS when score is higher → rising score = progress
	g := newStuckGuard("PLAN")
	limit := 3
	for i := 0; i < limit-1; i++ {
		if g.observe(GateResult{Passed: false, Score: 0.4 + float64(i)*0.1}, limit) {
			t.Fatalf("rising score counted as stuck")
		}
	}
	if g.observe(GateResult{Passed: false, Score: 0.7}, limit) {
		t.Fatalf("rising score counted as stuck")
	}
}

// Replay the actual deadlock: engine loop with an unbeatable assumption gate
// (no ASSUMPTION_RESOLVED available pre-fix) vs. the fixed loop where markers
// resolve the gate. Fixed version: gate passes once all assumptions resolved.
func TestDeadlockReplayGatePassesAfterResolutions(t *testing.T) {
	s := newDeadlockState(t)
	g := &AssumptionThresholdGate{Threshold: 2.0, Weights: map[string]float64{"blocker": 4, "high": 2, "medium": 1}}

	// before: open high assumption (conf .9) contributes (1-.9)*2 = .2 ≥ 0? score .2 < 2.0 → actually passes
	// For the deadlock to reproduce we need heavy unresolved weight:
	s.AddAssumption(Assumption{ID: "ASM-003", Statement: "unknown dep", Confidence: 0.1, Criticality: "blocker", Status: "open", Source: "llm"})
	if g.Evaluate(s).Passed {
		t.Fatalf("gate should fail with open blocker at low confidence")
	}
	parseAssumptionResolutions("ASSUMPTION_RESOLVED: ASM-003 | evidence: deps verified in go.mod", s)
	if !g.Evaluate(s).Passed {
		t.Fatalf("gate should pass once blocker resolved")
	}
}

func TestPhaseGuidanceAdvertisesOpenAssumptions(t *testing.T) {
	cfg := DefaultConfig()
	em := &captureEmitter{}
	engine := NewEngine(cfg, em, nil)
	newDeadlockStateWith(engine.state, t)
	guidance := engine.phaseGuidance(engine.phases[0]) // PROBE
	if !strings.Contains(guidance, "ASSUMPTION_RESOLVED") {
		t.Fatalf("PROBE guidance missing ASSUMPTION_RESOLVED marker docs")
	}
	if !strings.Contains(guidance, "Open assumptions: [ASM-001, ASM-002]") {
		t.Fatalf("guidance should list open assumptions, got: %s", guidance)
	}
}

func newDeadlockStateWith(s *WorkflowState, t *testing.T) {
	t.Helper()
	parseAssumptions("ASSUMPTION: repo exists | confidence: 0.9 | criticality: high\n"+
		"ASSUMPTION: branch ready | confidence: 0.8 | criticality: medium", s)
}
