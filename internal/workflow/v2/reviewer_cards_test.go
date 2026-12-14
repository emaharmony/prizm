package v2

import (
	"strings"
	"testing"
	"time"
)

// M5 (governed delivery) tests — reviewer-grade cards.

// M5.1: docs/planning runs don't score 0% on code-only domains.
func TestWorkTypeWeightsConfidenceDomains(t *testing.T) {
	s := m1State()
	s.ConfidenceMatrix = map[string]*ConfidenceDomain{
		"codebase_understanding": {Score: 0.9},
		"requirements_clarity":   {Score: 0.9},
		"approach_viability":     {Score: 0.8},
		"tool_capability":        {Score: 0.1}, // untouched: docs work
		"test_coverage":          {Score: 0.0}, // untouched: docs work
	}
	s.WorkType = "docs"
	all := []string{"codebase_understanding", "requirements_clarity", "approach_viability", "tool_capability", "dependency_health", "test_coverage", "edge_case_awareness"}
	applicable := s.ApplicableConfidenceDomains(all)
	for _, d := range applicable {
		if d == "test_coverage" || d == "tool_capability" || d == "edge_case_awareness" {
			t.Fatalf("code-only domain %s must be excluded for docs work", d)
		}
	}
	gate := &ConfidenceThresholdGate{Threshold: 0.7, Domains: all}
	res := gate.Evaluate(s)
	if !res.Passed {
		t.Fatalf("docs run with high non-code confidence must pass: %+v (min %.2f)", res, s.GetMinConfidence())
	}
	// Code work (default) still evaluates all domains → must fail on 0% tests.
	s.WorkType = ""
	res = gate.Evaluate(s)
	if res.Passed {
		t.Fatalf("code run with test_coverage 0.0 must fail: %+v", res)
	}
}

func TestWorkTypeLabelDefaultsCode(t *testing.T) {
	s := m1State()
	if s.WorkTypeLabel() != "code" {
		t.Fatalf("default work type must render as code, got %q", s.WorkTypeLabel())
	}
	s.WorkType = "docs"
	if s.WorkTypeLabel() != "docs" {
		t.Fatalf("declared work type must be kept, got %q", s.WorkTypeLabel())
	}
	out := FormatReviewPackage(s, "", nil)
	_ = time.Now()
	if !strings.Contains(out, "Work type:** docs") {
		t.Fatalf("review card must declare work type weighting:\n%s", out)
	}
}

// M5.3: wrong feedback commands get card-visible corrections.
func TestUnknownDecisionSurfacesOnCard(t *testing.T) {
	s := m1State()
	s.RecordRejectedFeedback("approval", "sam", "banana", "unknown_decision")
	lines := s.RejectedFeedbackLines()
	if len(lines) != 1 || !strings.Contains(lines[0], "banana") {
		t.Fatalf("unknown decision must produce a correction line: %v", lines)
	}
	out := FormatPlanForApproval(s, []string{"ema"})
	if !strings.Contains(out, "Rejected Feedback Commands") || !strings.Contains(out, "banana") {
		t.Fatalf("pause card must show the correction:\n%s", out)
	}
}

func TestUnauthorizedIdentitySurfacesOnCard(t *testing.T) {
	s := m1State()
	s.RecordRejectedFeedback("review", "mallory", "approved", "unauthorized_identity")
	out := FormatReviewPackage(s, "", nil)
	if !strings.Contains(out, "Rejected Feedback Commands") || !strings.Contains(out, "mallory") {
		t.Fatalf("review card must name the rejected identity:\n%s", out)
	}
	if !strings.Contains(out, "did nothing") {
		t.Fatalf("correction must state the command had no effect:\n%s", out)
	}
}

func TestRejectedFeedbackBounded(t *testing.T) {
	s := m1State()
	for i := 0; i < 25; i++ {
		s.RecordRejectedFeedback("approval", "u", "nope", "unknown_decision")
	}
	if len(s.RejectedFeedback) != 10 {
		t.Fatalf("rejection log must stay bounded, got %d", len(s.RejectedFeedback))
	}
}
