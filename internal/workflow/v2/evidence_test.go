package v2

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// M2 (governed delivery) repro tests: promised validations are EXECUTED by the
// engine, and claims without executed proof are demoted with names.

// fakeVerify returns a VerificationFunc whose behavior is scripted per profile.
func fakeVerify(script map[string]VerificationOutcome) VerificationFunc {
	return func(_ context.Context, profile string) VerificationOutcome {
		if out, ok := script[profile]; ok {
			return out
		}
		return VerificationOutcome{Ran: false}
	}
}

func m2StateWithTasks(tasks ...PlanTask) *WorkflowState {
	s := m1State()
	s.Plan = &PlanGraph{Tasks: tasks}
	return s
}

func TestExecuteTaskValidationsRunsDeclaredProfiles(t *testing.T) {
	cfg := m1PlanConfig()
	cfg.Phases = cfg.Phases[:1]
	emitter := &signalEmitter{paused: make(chan string, 4)}
	engine := NewEngine(cfg, emitter, nil)
	engine.state = m2StateWithTasks(
		m1Task("T1", "completed", []string{"out.md"}),
	)
	engine.state.Plan.Tasks[0].ValidationProfiles = []string{"echo_test"}
	calls := 0
	engine.SetVerificationRunner(func(_ context.Context, profile string) VerificationOutcome {
		calls++
		if profile != "echo_test" {
			t.Fatalf("engine must run the declared profile, got %q", profile)
		}
		return VerificationOutcome{Ran: true, Passed: true, ExitCode: 0}
	})
	ran := engine.ExecuteTaskValidations(context.Background(), "EXECUTION")
	if ran != 1 || calls != 1 {
		t.Fatalf("want 1 validation executed, got ran=%d calls=%d", ran, calls)
	}
	vr := engine.state.Plan.Tasks[0].Artifacts.ValidationRuns
	if len(vr) != 1 || !vr[0].Passed || vr[0].Profile != "echo_test" {
		t.Fatalf("validation run not recorded: %+v", vr)
	}
	if gaps := engine.state.EvidenceGaps(); len(gaps) != 0 {
		t.Fatalf("executed passing evidence must close gaps: %v", gaps)
	}
}

func TestEvidenceClaimDemotedWhenValidationNeverRan(t *testing.T) {
	s := m2StateWithTasks(m1Task("T1", "completed", nil))
	s.Plan.Tasks[0].ValidationProfiles = []string{"golden_runner"}
	demoted := s.ReconcileEvidenceClaims()
	if len(demoted) != 1 || !strings.Contains(demoted[0], "T1") {
		t.Fatalf("claim without executed proof must be demoted with names: %v", demoted)
	}
	if s.Plan.Tasks[0].Status != "failed" {
		t.Fatalf("task must be failed after evidence demotion, got %s", s.Plan.Tasks[0].Status)
	}
}

func TestEvidenceGapsNaming(t *testing.T) {
	s := m2StateWithTasks(m1Task("T1", "completed", nil))
	s.Plan.Tasks[0].ValidationProfiles = []string{"a_profile", "b_profile"}
	// one ran and passed, one never ran
	s.Plan.Tasks[0].Artifacts = &TaskArtifacts{ValidationRuns: []ValidationRun{
		{Profile: "a_profile", Passed: true, ExitCode: 0},
	}}
	gaps := s.EvidenceGaps()
	if len(gaps) != 1 || !strings.Contains(gaps[0], "b_profile") || !strings.Contains(gaps[0], "T1") {
		t.Fatalf("gap must name task + missing profile: %v", gaps)
	}
}

func TestFailedValidationRunBlocksEvidence(t *testing.T) {
	s := m2StateWithTasks(m1Task("T1", "completed", nil))
	s.Plan.Tasks[0].ValidationProfiles = []string{"go_test_all"}
	s.Plan.Tasks[0].Artifacts = &TaskArtifacts{ValidationRuns: []ValidationRun{
		{Profile: "go_test_all", Passed: false, ExitCode: 1},
	}}
	if demoted := s.ReconcileEvidenceClaims(); len(demoted) != 1 {
		t.Fatalf("a failed run is not evidence; must demote: %v", demoted)
	}
}

func TestRequiredReadsReceiptFlow(t *testing.T) {
	dir := t.TempDir()
	req := "docs/contract/v1.md"
	if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(req)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, req), []byte("contract bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := m1State()
	s.SetRequiredReads([]string{req, "never/read.md", req /* dedup */})
	if len(s.RequiredReads) != 2 {
		t.Fatalf("required reads must dedup, got %v", s.RequiredReads)
	}
	// Model reads only one of the two.
	s.RecordToolEvent("RESEARCH", "read_file", []string{req}, "")
	s.TrackReads(dir)
	if s.MissingRequiredReads() == nil || len(s.MissingRequiredReads()) != 1 {
		t.Fatalf("unread file must be the only miss: %v", s.MissingRequiredReads())
	}
	rc := s.ReadReceipts[req]
	if rc.SHA256 == "" || rc.SizeBytes != int64(len("contract bytes")) {
		t.Fatalf("receipt must carry sha256 + size: %+v", rc)
	}
	// Wrong path read does not satisfy the contract.
	s.RecordToolEvent("PROBE", "read_file", []string{"README.md"}, "")
	s.TrackReads(dir)
	if len(s.MissingRequiredReads()) != 1 {
		t.Fatalf("unrelated reads must not satisfy the contract: %v", s.MissingRequiredReads())
	}
}

func TestToolProofRecordsOnlySuccessfulCalls(t *testing.T) {
	s := m1State()
	s.RecordToolEvent("EXECUTION", "read_file", []string{"/a/b.md"}, "")
	s.RecordToolEvent("EXECUTION", "run_validation", nil, "go_test_all")
	events := s.ValidationExecEvents()
	if len(events) != 1 || events[0].Profile != "go_test_all" {
		t.Fatalf("validation proof must be recorded: %+v", events)
	}
	if reads := s.ReadEvents(); len(reads) != 1 {
		t.Fatalf("read proof must be recorded: %+v", reads)
	}
}

func TestReportRendersEvidenceGapsAndUnreadReads(t *testing.T) {
	s := m2StateWithTasks(m1Task("T1", "completed", nil))
	s.Plan.Tasks[0].ValidationProfiles = []string{"golden_runner"}
	s.SetRequiredReads([]string{"docs/never-read.md"})
	_ = s.ReconcileEvidenceClaims()
	out := FormatFinalReport(s)
	if !strings.Contains(out, "Executed-Evidence Gaps") || !strings.Contains(out, "golden_runner") {
		t.Fatalf("report must name evidence gaps:\n%s", out)
	}
	if !strings.Contains(out, "Required Reads Never Performed") || !strings.Contains(out, "docs/never-read.md") {
		t.Fatalf("report must name unread required files:\n%s", out)
	}
}

func TestTaskLineValidationParsing(t *testing.T) {
	s := m1State()
	line := "TASK: T1 | description: build it | agent: prizm | success: works | validation: [echo_test, go_test_all]"
	parseTasks(line, s)
	if len(s.Plan.Tasks) != 1 {
		t.Fatalf("task not parsed: %+v", s.Plan.Tasks)
	}
	got := s.Plan.Tasks[0].ValidationProfiles
	if len(got) != 2 || got[0] != "echo_test" || got[1] != "go_test_all" {
		t.Fatalf("validation profiles not parsed from TASK line: %v", got)
	}
}

func TestPlanCreateValidationParsing(t *testing.T) {
	s := m1State()
	text := `{"type":"tool_request","tool":"plan_create","input":{"steps":[{"id":"T1","title":"do","validation":["echo_test"]}]}}`
	parsePlanCreate(text, s)
	if len(s.Plan.Tasks) != 1 || len(s.Plan.Tasks[0].ValidationProfiles) != 1 {
		t.Fatalf("plan_create validation not bridged: %+v", s.Plan.Tasks)
	}
}

func TestExecuteTaskValidationsSkipsDuplicateOnLoopback(t *testing.T) {
	cfg := m1PlanConfig()
	cfg.Phases = cfg.Phases[:1]
	emitter := &signalEmitter{paused: make(chan string, 4)}
	engine := NewEngine(cfg, emitter, nil)
	engine.state = m2StateWithTasks(m1Task("T1", "completed", nil))
	engine.state.Plan.Tasks[0].ValidationProfiles = []string{"echo_test"}
	engine.state.Plan.Tasks[0].Artifacts = &TaskArtifacts{ValidationRuns: []ValidationRun{
		{Profile: "echo_test", Passed: true, ExitCode: 0},
	}}
	engine.SetVerificationRunner(func(_ context.Context, _ string) VerificationOutcome {
		t.Fatal("loop-back must not re-run an already-passed profile")
		return VerificationOutcome{}
	})
	if ran := engine.ExecuteTaskValidations(context.Background(), "EXECUTION"); ran != 0 {
		t.Fatalf("already-passed profile must be skipped, ran=%d", ran)
	}
}
