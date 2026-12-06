package v2

import (
	"context"
	"testing"
	"time"
)

// --- V62 harness-fix regressions (branch fix/gated-loop-harness-5) ---

func harnessAuthConfig() *WorkflowConfig {
	return &WorkflowConfig{
		Name: "harness", Version: 1,
		Global: GlobalConfig{
			ApproverAliases: map[string][]string{
				"ema": {"rhem", "rhemma", "164169326142816256"},
			},
		},
		Phases: []PhaseConfig{
			{Name: "PROBE", Type: "probe", MaxIterations: 2,
				Gate:     GateConfig{Type: "assumption_threshold", Threshold: 2.0},
				Fallback: FallbackConfig{OnMaxIterations: "proceed_with_open_assumptions"}},
			{Name: "FEEDBACK_PRE", Type: "feedback_pre",
				Gate: GateConfig{Type: "approval", Approvers: []string{"ema"}}},
			{Name: "EXECUTION", Type: "execution", MaxIterations: 2,
				Gate:     GateConfig{Type: "task_completion", Mode: "partial_allowed"},
				Fallback: FallbackConfig{OnMaxIterations: "proceed_with_partial_plan"}},
			{Name: "REPORT", Type: "report", MaxIterations: 2},
		},
	}
}

// Authorized approver (via alias) releases the FEEDBACK_PRE gate.
func TestGateAuthorizationAliasApproverReleasesGate(t *testing.T) {
	cfg := harnessAuthConfig()
	em := &captureEmitter{}
	engine := NewEngine(cfg, em, nil)

	llm := func(_ context.Context, _ []Message) (string, int, int, error) {
		return "ASSUMPTION: a | confidence: 1.0 | criticality: low\n" + `{"type":"final","content":"done"}`, 1, 1, nil
	}
	paused := make(chan string, 4)
	// signalEmitter with paused channel is in driver_test.go (same package)
	em2 := &signalEmitter{paused: paused}
	engine.eventEmitter = em2

	go func() {
		<-paused
		engine.GetExternalEventChannel() <- ExternalEvent{
			Type:   "approval",
			Source: "nats",
			Data:   map[string]any{"decision": "approved", "reviewer": "rhemma"},
		}
	}()

	state, err := engine.Drive(context.Background(), llm, noopTool, DriveOptions{SystemPrompt: "s", UserPrompt: "u"})
	if err != nil {
		t.Fatalf("Drive error: %v", err)
	}
	if state.Status != StatusCompleted {
		t.Fatalf("alias approver should release the gate; got %s", state.Status)
	}
	if state.Feedback == nil || state.Feedback.PreExecution == nil || state.Feedback.PreExecution.Approver != "rhemma" {
		t.Fatalf("approver should be recorded as the alias identity: %+v", state.Feedback)
	}
}

// Unauthorized identity must NOT release the FEEDBACK_PRE gate (fail closed).
func TestGateAuthorizationUnauthorizedRejected(t *testing.T) {
	cfg := harnessAuthConfig()
	em := &captureEmitter{}
	engine := NewEngine(cfg, em, nil)

	llm := func(_ context.Context, _ []Message) (string, int, int, error) {
		return "ASSUMPTION: a | confidence: 1.0 | criticality: low\n" + `{"type":"final","content":"done"}`, 1, 1, nil
	}

	delivered := make(chan ExternalEvent, 4)
	go func() {
		// wait until paused, then send an UNAUTHORIZED approval, then a legit one
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if em.has("workflow.paused") || em.has("feedback.requested") {
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		engine.GetExternalEventChannel() <- ExternalEvent{
			Type:   "approval",
			Source: "nats",
			Data:   map[string]any{"decision": "approved", "reviewer": "someImpostor"},
		}
		time.Sleep(50 * time.Millisecond)
		engine.GetExternalEventChannel() <- ExternalEvent{
			Type:   "approval",
			Source: "nats",
			Data:   map[string]any{"decision": "approved", "reviewer": "ema"},
		}
		close(delivered)
	}()

	state, err := engine.Drive(context.Background(), llm, noopTool, DriveOptions{SystemPrompt: "s", UserPrompt: "u"})
	if err != nil {
		t.Fatalf("Drive error: %v", err)
	}
	if !em.has("gate.unauthorized") {
		t.Fatalf("expected gate.unauthorized event for impostor; events=%v", em.events)
	}
	if state.Status != StatusCompleted {
		t.Fatalf("legit approver arriving later should still complete the run; got %s", state.Status)
	}
	if state.Feedback.PreExecution.Approver == "someImpostor" {
		t.Fatalf("impostor must not be recorded as approver")
	}
}

// Review identity validation: unauthorized reviewer must not mark the gate.
func TestReviewAuthorizationUnauthorizedRejected(t *testing.T) {
	cfg := harnessAuthConfig()
	cfg.Phases = append(cfg.Phases, PhaseConfig{Name: "FEEDBACK_POST", Type: "feedback_post",
		Gate: GateConfig{Type: "review_pass", RequiredReviewers: []string{"ema"}, Mode: "require_all"}})
	em := &captureEmitter{}
	engine := NewEngine(cfg, em, nil)

	llmVal := 0
	llm := func(_ context.Context, _ []Message) (string, int, int, error) {
		llmVal++
		switch engine.GetState().CurrentPhase() {
		case "REPORT":
			return "## Change Summary\n## Proof of Work\n## Impact\n## Next Steps\n## Learnings\nREPORT_COMPLETE\n" + `{"type":"final","content":"ok"}`, 1, 1, nil
		default:
			return "ASSUMPTION: a | confidence: 1.0 | criticality: low\n" + `{"type":"final","content":"done"}`, 1, 1, nil
		}
	}

	go func() {
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			if em.has("review.requested") || em.has("workflow.paused") {
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		engine.GetExternalEventChannel() <- ExternalEvent{
			Type:   "review",
			Source: "nats",
			Data:   map[string]any{"decision": "approved", "reviewer": "randomGuy"},
		}
	}()

	// 1) While paused at FEEDBACK_PRE, a review-typed event cannot release an
	// approval gate: rejected and surfaced as gate.unauthorized.
	// 2) A legit approval then resumes the run.
	// 3) While paused at FEEDBACK_POST, an unauthorized reviewer is rejected
	// (identity mismatch), then the context ends — the run must finalize
	// honestly as still-paused, not complete.
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if em.has("feedback.requested") {
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		engine.GetExternalEventChannel() <- ExternalEvent{ // review at approval gate → rejected
			Type:   "review",
			Source: "nats",
			Data:   map[string]any{"decision": "approved", "reviewer": "ema"},
		}
		time.Sleep(30 * time.Millisecond)
		engine.GetExternalEventChannel() <- ExternalEvent{ // legit approval → resume
			Type:   "approval",
			Source: "nats",
			Data:   map[string]any{"decision": "approved", "reviewer": "ema"},
		}
		// wait for the review-gate pause (FEEDBACK_POST)
		deadline = time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			if em.count("feedback.requested") >= 2 {
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		engine.GetExternalEventChannel() <- ExternalEvent{ // unauthorized reviewer → rejected
			Type:   "review",
			Source: "nats",
			Data:   map[string]any{"decision": "approved", "reviewer": "randomGuy"},
		}
		time.Sleep(30 * time.Millisecond)
		cancel() // end the run while paused at the review gate
	}()

	_, err := engine.Drive(ctx, llm, noopTool, DriveOptions{SystemPrompt: "s", UserPrompt: "u"})
	if err == nil {
		t.Fatalf("run must error honestly when context ends while paused at the review gate")
	}
	if !em.has("gate.unauthorized") {
		t.Fatalf("expected gate.unauthorized events; events=%v", em.events)
	}
}

// --- Plan bridge (bug #1) ---

func TestParsePlanCreateBridgesSteps(t *testing.T) {
	state := &WorkflowState{}
	resp := `{"type":"tool_request","tool":"plan_create","input":{"title":"Plan","steps":[{"id":"s1","title":"Write contract"},{"id":"s2","title":"Seed fixtures","agent":"mango"},{"id":"s3","title":"Validator"}]}}`
	parsePlanCreate(resp, state)
	if state.Plan == nil || len(state.Plan.Tasks) != 3 {
		t.Fatalf("plan_create steps should populate 3 tasks, got %+v", state.Plan)
	}
	if state.Plan.Tasks[0].ID != "s1" || state.Plan.Tasks[0].Agent != "" {
		t.Fatalf("task 0 mismatch: %+v", state.Plan.Tasks[0])
	}
	if state.Plan.Tasks[1].Agent != "mango" {
		t.Fatalf("task 1 should retain mango: %+v", state.Plan.Tasks[1])
	}
	// Real RunIteration order: TASK lines parse first, then the structured
	// plan_create steps REPLACE them (the structured plan is richer evidence).
	parseTasks("TASK: x1 | description: free text | agent: lumi", state)
	if len(state.Plan.Tasks) == 0 {
		t.Fatalf("TASK parse should record its task: got %d", len(state.Plan.Tasks))
	}
	parsePlanCreate(resp, state)
	if len(state.Plan.Tasks) != 3 {
		t.Fatalf("plan_create must replace TASK-line tasks: got %d", len(state.Plan.Tasks))
	}
}

func TestParsePlanCreateIgnoresNonPlanRequests(t *testing.T) {
	state := &WorkflowState{}
	parsePlanCreate(`{"type":"tool_request","tool":"list_dir","input":{"path":"."}}`, state)
	if state.Plan != nil {
		t.Fatalf("non plan_create must not create plan: %+v", state.Plan)
	}
}

// --- Manual task exemption in TaskCompletionGate ---

func TestTaskCompletionGateExemptsManualTasks(t *testing.T) {
	g := &TaskCompletionGate{Mode: "all_tasks"}
	state := &WorkflowState{Plan: &PlanGraph{Tasks: []PlanTask{
		{ID: "T1", Agent: "mango", Status: "completed"},
		{ID: "T2", Agent: "mango", Status: "completed"},
		{ID: "T3", Agent: "", Status: "pending"}, // manual: never "completes" via delegation
	}}}
	res := g.Evaluate(state)
	if !res.Passed {
		t.Fatalf("manual task must not hold the gate: %+v (reason=%s)", res, res.Reason)
	}
}

func TestTaskCompletionGateStillBlocksPendingDelegated(t *testing.T) {
	g := &TaskCompletionGate{Mode: "all_tasks"}
	state := &WorkflowState{Plan: &PlanGraph{Tasks: []PlanTask{
		{ID: "T1", Agent: "mango", Status: "completed"},
		{ID: "T2", Agent: "lumi", Status: "pending"},
	}}}
	res := g.Evaluate(state)
	if res.Passed {
		t.Fatalf("pending delegated task must hold the gate: %+v", res)
	}
}
