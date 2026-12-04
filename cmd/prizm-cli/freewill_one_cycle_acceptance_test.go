package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/emaharmony/prizm/internal/approval"
	"github.com/emaharmony/prizm/internal/cost"
	"github.com/emaharmony/prizm/internal/event"
	"github.com/emaharmony/prizm/internal/freewill"
	"github.com/emaharmony/prizm/internal/gitx"
	"github.com/emaharmony/prizm/internal/policy"
	"github.com/emaharmony/prizm/internal/sandbox"
	"github.com/emaharmony/prizm/internal/subagent"
	"github.com/emaharmony/prizm/internal/tool"
	"github.com/emaharmony/prizm/internal/validation"
	multiagent "github.com/emaharmony/prizm/internal/workflow/multiagent"
)

type staticOneCycleSelector struct{ selection freewill.Selection }

func (s staticOneCycleSelector) SelectFreewill(context.Context, multiagent.FreewillSelectionInput) (freewill.Selection, multiagent.FreewillSelectionEvidence, error) {
	return s.selection, multiagent.FreewillSelectionEvidence{Provider: "test-static", Model: "fixed-fixture"}, nil
}

type oneCyclePolicy struct{}

func (oneCyclePolicy) Evaluate(policy.PolicyRequest) policy.PolicyDecision {
	return policy.PolicyDecision{Decision: policy.DecisionRequiresApproval, RuleID: "synthetic-owner-gate"}
}

type oneCycleRoleRunner struct {
	// notebookEvidence mirrors oneCycleChildDispatcher's fixture mode.
	notebookEvidence  bool
	workspace, runDir string
	approvalStore     *approval.Store
	session           *fakeSandboxReviewSession
	proposalCalls     int
}

func (r *oneCycleRoleRunner) RunRole(ctx context.Context, request multiagent.RoleRunRequest) (multiagent.RoleRunResult, error) {
	result := multiagent.RoleRunResult{LocalIterations: 1, TokenUsage: cost.TokenUsage{PromptTokens: 1, CompletionTokens: 1, TotalTokens: 2},
		Metadata: multiagent.ExecutionMetadata{AgentRef: request.RoleConfig.AgentRef, Attempt: 1}}
	switch request.Run.CurrentRole {
	case multiagent.RolePlanner:
		result.Outcome = multiagent.OutcomePlanReady
	case multiagent.RoleDeveloper:
		result.Outcome = multiagent.OutcomeImplementationReady
		result.OutgoingHandoff = &multiagent.HandoffDraft{Objective: "Append the approved synthetic notebook entry", Reason: "The bounded implementation is ready."}
		if r.proposalCalls != 0 {
			return result, nil
		}
		r.proposalCalls++
		runtime := subagent.AgentRuntime{AgentID: request.RoleConfig.AgentRef, RunID: request.Run.RunID,
			TaskID: request.Run.Task.ID, ExecutionKey: request.Run.ExecutionKey, WorkspaceID: request.Run.WorkspaceID,
			WorkDir: r.workspace, Capabilities: []string{"code"}}
		identity, err := newSandboxRuntimeIdentity(runtime)
		if err != nil {
			return multiagent.RoleRunResult{}, err
		}
		owner := &subAgentSandboxTool{sourceRoot: r.workspace, session: r.session, identity: &identity}
		registry := tool.NewRegistry()
		if err := registry.Register(&tool.ApplyPatchProposal{WorkspaceRoot: r.workspace, AllowedPaths: []string{r.workspace}}); err != nil {
			return multiagent.RoleRunResult{}, err
		}
		toolPolicy := tool.DefaultPolicyConfig()
		toolPolicy.WorkspaceRoot, toolPolicy.WriteRoots, toolPolicy.AllowedPaths = r.workspace, []string{r.workspace}, []string{r.workspace}
		toolPolicy.WriteAgents = map[string]bool{runtime.AgentID: true}
		executor := tool.NewExecutor(registry, &toolPolicy)
		executor.SetApprovalStore(r.approvalStore)
		proposal := &subAgentSandboxProposalTool{sandbox: owner, approvalExec: executor, runtime: runtime, project: "freewill-one-cycle"}
		created, err := proposal.Execute(ctx, map[string]any{})
		if err != nil || !created.Success || created.Output["status"] != "pending_approval" {
			return multiagent.RoleRunResult{}, errors.Join(errors.New("sandbox proposal was not pending"), err)
		}
		refs, err := (approvalProposalResolver{store: r.approvalStore, workspace: r.workspace}).ResolveProposals(ctx,
			multiagent.ProposalQuery{RunID: runtime.RunID, ExecutionKey: runtime.ExecutionKey, AgentID: runtime.AgentID})
		if err != nil || len(refs) != 1 {
			return multiagent.RoleRunResult{}, errors.Join(errors.New("sandbox proposal did not resolve to one durable reference"), err)
		}
		result.Proposals = refs
	case multiagent.RoleTester:
		result.Outcome = multiagent.OutcomeTestsPassed
		result.Metadata.ValidationStatus = "passed"
		result.OutgoingHandoff = &multiagent.HandoffDraft{Objective: "Synthetic validation passed", Reason: "The synthetic test stage completed.",
			ValidationResults: []validation.Result{{Profile: "synthetic_patch_check", Status: "passed"}}}
	case multiagent.RoleReviewer:
		result.Outcome = multiagent.OutcomeReviewApproved
	default:
		return multiagent.RoleRunResult{}, errors.New("unexpected reference role")
	}
	if result.Outcome != multiagent.OutcomeReviewApproved {
		if result.OutgoingHandoff == nil {
			result.OutgoingHandoff = &multiagent.HandoffDraft{Objective: "Continue bounded workflow", Reason: "Synthetic role completed."}
		}
	}
	return result, nil
}

func (r *oneCycleRoleRunner) ValidateApprovedRole(_ context.Context, _ multiagent.RoleRunRequest, result multiagent.RoleRunResult) (multiagent.RoleRunResult, error) {
	approvedFile, approvedContent := filepath.Join(r.workspace, "base.txt"), "changed\n"
	if r.notebookEvidence {
		approvedFile, approvedContent = filepath.Join(r.workspace, "NOTEBOOK.md"), "Notebook starts here.\nSynthetic Freewill note: completed the bounded task.\n"
	}
	data, err := os.ReadFile(approvedFile)
	if err != nil || strings.ReplaceAll(string(data), "\r\n", "\n") != approvedContent {
		return result, errors.Join(errors.New("approved patch was not present at validation boundary"), err)
	}
	result.Metadata.ValidationStatus = "passed"
	if result.OutgoingHandoff == nil {
		result.OutgoingHandoff = &multiagent.HandoffDraft{Objective: "Synthetic validation passed", Reason: "The patch was validated."}
	}
	result.OutgoingHandoff.ValidationResults = []validation.Result{{Profile: "synthetic_patch_check", Status: "passed"}}
	return result, nil
}

type oneCycleChildDispatcher struct {
	runDir, source string
	approvalStore  *approval.Store
	// notebookEvidence switches the shared synthetic fixture from the legacy
	// base.txt patch (E28/E79 promise fixtures) to the NOTEBOOK.md evidence
	// patch (TestFreewillOneCycle). Both modes share one dispatcher.
	notebookEvidence bool
	runtime          *referenceRuntime
	manifest         referenceWorkflowManifest
	workspace        string
	runner           *oneCycleRoleRunner
	starts           int
	startError       string
}

func (d *oneCycleChildDispatcher) Start(ctx context.Context, request multiagent.FreewillExecutionRequest) (result multiagent.FreewillExecutionResult, returnedErr error) {
	defer func() {
		if returnedErr != nil {
			d.startError = returnedErr.Error()
		}
	}()
	d.starts++
	if d.runtime != nil {
		return multiagent.FreewillExecutionResult{RunID: request.RunID, ReportRef: "multiagent_report.json"}, nil
	}
	if request.Identity == nil || stableRequestRunID(request.Identity) != request.RunID {
		return multiagent.FreewillExecutionResult{}, errors.New("child identity was not stable")
	}
	workspace, workspaceID, sourceWorkspace, _, err := recoverOrCreateFreewillReferenceWorkspace(ctx, d.source, request.RunID)
	if err != nil {
		return multiagent.FreewillExecutionResult{}, err
	}
	input, err := freewillReferenceInput(request.Candidate.Request)
	if err != nil {
		return multiagent.FreewillExecutionResult{}, err
	}
	if input.Budgets.MaxLocalIterations == nil || *input.Budgets.MaxLocalIterations != 8 {
		return multiagent.FreewillExecutionResult{}, errors.New("default Freewill allowance does not match the bounded reference workflow")
	}
	input.Workspace = workspace
	input.ValidationProfiles = map[multiagent.Role][]string{multiagent.RoleTester: {}}
	definition, err := multiagent.ApplyReferenceOverrides(multiagent.DefaultReferenceDefinition(), input)
	if err != nil {
		return multiagent.FreewillExecutionResult{}, err
	}
	manifest := referenceWorkflowManifest{SchemaVersion: referenceManifestSchemaVersion, RunID: request.RunID,
		WorkflowID: multiagent.ReferenceWorkflowID, Input: input, Definition: definition, WorkspaceID: workspaceID,
		WorkspacePath: workspace, SourceWorkspacePath: sourceWorkspace, SandboxApprovalMode: true,
		FreewillSandboxConfig: &sandbox.Config{Image: "synthetic@sha256:" + strings.Repeat("a", 64)}}
	if err := writeReferenceManifest(d.runDir, manifest); err != nil {
		return multiagent.FreewillExecutionResult{}, err
	}
	baseSHA, err := gitx.CurrentSHA(ctx, workspace)
	if err != nil {
		return multiagent.FreewillExecutionResult{}, err
	}
	baseTree, err := gitx.RunCommand(ctx, workspace, "", "git", "rev-parse", "HEAD^{tree}")
	if err != nil {
		return multiagent.FreewillExecutionResult{}, err
	}
	patch := "diff --git a/base.txt b/base.txt\n--- a/base.txt\n+++ b/base.txt\n@@ -1 +1 @@\n-base\n+changed\n"
	if d.notebookEvidence {
		patch = "diff --git a/NOTEBOOK.md b/NOTEBOOK.md\n--- a/NOTEBOOK.md\n+++ b/NOTEBOOK.md\n@@ -1 +1,2 @@\n Notebook starts here.\n+Synthetic Freewill note: completed the bounded task.\n"
	}
	digest := sha256.Sum256([]byte("one-cycle-synthetic-artifact"))
	artifact := filepath.Join(d.runDir, request.RunID, "synthetic.zip")
	if err := os.WriteFile(artifact, []byte("synthetic artifact"), 0o600); err != nil {
		return multiagent.FreewillExecutionResult{}, err
	}
	runner := &oneCycleRoleRunner{workspace: workspace, runDir: d.runDir, approvalStore: d.approvalStore, notebookEvidence: d.notebookEvidence,
		session: &fakeSandboxReviewSession{patch: patch, baseSHA: baseSHA, baseTree: strings.TrimSpace(baseTree), digest: hex.EncodeToString(digest[:]), artifact: artifact}}
	lifecycle := newApprovalProposalLifecycle(d.approvalStore, workspace, filepath.Join(d.runDir, request.RunID), sourceWorkspace)
	child, err := openReferenceRuntimeWithInteraction(d.runDir, manifest, runner, nil, lifecycle, nil)
	if err != nil {
		return multiagent.FreewillExecutionResult{}, err
	}
	_, err = child.runtime.Accept(ctx, multiagent.RunRequest{RunID: request.RunID,
		Task:        multiagent.TaskReference{ID: "task_" + request.RunID, Description: multiagent.ReferenceTaskDescription(input)},
		WorkspaceID: workspaceID, Identity: request.Identity})
	if err != nil {
		_ = child.close()
		return multiagent.FreewillExecutionResult{}, err
	}
	state, runErr := child.runtime.RunAccepted(ctx, request.RunID)
	var waiting *multiagent.RunWaitingError
	if !errors.As(runErr, &waiting) || state.Status != multiagent.RunStatusPaused {
		_ = child.close()
		return multiagent.FreewillExecutionResult{}, errors.Join(errors.New("child did not pause for separate patch approval"), runErr)
	}
	d.runtime, d.manifest, d.workspace, d.runner = child, manifest, workspace, runner
	return multiagent.FreewillExecutionResult{RunID: request.RunID, ReportRef: "multiagent_report.json"}, nil
}

func TestFreewillOneCycleRequiresTwoApprovalsAndProjectsDurableReport(t *testing.T) {
	ctx := context.Background()
	t.Log("NOTEBOOK_EVIDENCE mode=synthetic disposable local fixture; approval decisions are test inputs, not live owner approvals")
	root := t.TempDir()
	runsDir := filepath.Join(root, "runs")
	if err := os.MkdirAll(runsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	source := newFreewillDispatchTestRepo(t)
	if resolved, err := filepath.EvalSymlinks(source); err == nil {
		source = resolved // macOS /var vs /private/var: keep scope paths canonical like the recovered worktree path
	}
	if err := os.WriteFile(filepath.Join(source, "NOTEBOOK.md"), []byte("Notebook starts here.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := gitx.RunCommand(ctx, source, "", "git", "add", "NOTEBOOK.md"); err != nil {
		t.Fatal(err)
	}
	if _, err := gitx.RunCommand(ctx, source, "", "git", "commit", "-m", "add synthetic target"); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(root, "freewill.db")
	store, err := multiagent.NewSQLiteDurableRunStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	events, err := event.NewSQLiteEventStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer events.Close()
	graph, err := multiagent.CompatAdaptDefinition(multiagent.DefaultReferenceDefinition())
	if err != nil {
		t.Fatal(err)
	}
	parent, err := multiagent.NewDurableRuntime(graph, unavailableRoleRunner{}, store,
		multiagent.FileRunClaimer{Root: runsDir}, events, multiagent.DurableRuntimeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	control, err := multiagent.NewFreewillOperatorControl(store, nil)
	if err != nil {
		t.Fatal(err)
	}
	scope := freewill.Scope{ProjectID: "synthetic-project", Workspace: source}
	selection := freewill.Selection{ChoiceID: "candidate-1", ReasonSummary: "A single bounded synthetic notebook append is the best scoped task.",
		Candidates: []freewill.CandidateIntention{
			{CandidateID: "candidate-1", Score: 90, ScoreFactors: []string{"scope_fit"}, ScoreRationale: "A single append to the private synthetic notebook is in scope.", Request: freewill.IntentionRequest{RequestID: "request-1", AgentID: "synthetic-agent", Origin: freewill.OriginAgent, CandidateSource: freewill.SourceNew, Title: "Append one synthetic notebook entry", Goal: "Append one exact entry to NOTEBOOK.md", ReasonSummary: "The patch appends one fixed synthetic line and is bounded.", RequestedCapabilities: []string{"code"}, Scope: scope, IdempotencyKey: "intent-1", CorrelationID: "intent-correlation-1"}},
			{CandidateID: "candidate-2", Score: 70, ScoreFactors: []string{"feasibility"}, ScoreRationale: "A secondary bounded synthetic task.", Request: freewill.IntentionRequest{RequestID: "request-2", AgentID: "synthetic-agent", Origin: freewill.OriginAgent, CandidateSource: freewill.SourceNew, Title: "Review fixture", Goal: "Review the fixture", ReasonSummary: "A secondary bounded review.", RequestedCapabilities: []string{"code"}, Scope: scope, IdempotencyKey: "intent-2", CorrelationID: "intent-correlation-2"}},
			{CandidateID: "candidate-3", Score: 60, ScoreFactors: []string{"impact"}, ScoreRationale: "A third safe choice for fixture selection.", Request: freewill.IntentionRequest{RequestID: "request-3", AgentID: "synthetic-agent", Origin: freewill.OriginAgent, CandidateSource: freewill.SourceNew, Title: "Inspect fixture", Goal: "Inspect the fixture", ReasonSummary: "A third bounded task.", RequestedCapabilities: []string{"code"}, Scope: scope, IdempotencyKey: "intent-3", CorrelationID: "intent-correlation-3"}},
		}}
	wake, err := multiagent.NewFreewillWakeService(parent, store, staticOneCycleSelector{selection: selection}, multiagent.FreewillWakeServiceConfig{
		Enabled: true, SchedulingEnabled: true, ExecutionEnabled: true, AgentID: "synthetic-agent", Scope: scope,
		Objective: "Select one synthetic coding task", Owner: "test-scheduler", LeaseFor: time.Minute, OperatorControl: control}, nil)
	if err != nil {
		t.Fatal(err)
	}
	parentApprovals := approval.NewStore(runsDir)
	service, err := multiagent.NewFreewillApprovalService(parent, store, parentApprovals, oneCyclePolicy{}, "freewill-policy")
	if err != nil {
		t.Fatal(err)
	}
	reflectionData := filepath.Join(root, "reflection-data")
	facts, err := newFreewillTerminalFactMemorySink(reflectionData, scope.ProjectID, source, events, "owner-e32")
	if err != nil {
		t.Fatal(err)
	}
	appraisalJSON, _ := json.Marshal(freewillTaskAppraisalResponse{AppraisalKind: "satisfaction", PerceivedOutcome: "not_completed", Why: "Synthetic self-report claim for this governed fixture.", Context: "One bounded local notebook append.", Narrative: "Synthetic only.", Uncertainty: "This claim is not independently verified.", Scores: freewillSyntheticTaskScores()})
	appraisals, err := newFreewillTaskAppraisalSink(facts, &freewillRetrospectiveFake{narrative: string(appraisalJSON), provider: "local-fake", model: "synthetic-appraisal", version: "fixture-v1"}, "owner-e32")
	if err != nil {
		t.Fatal(err)
	}
	adaptiveReflectionProvider := &freewillAdaptiveTaskReflectionFake{}
	reflections, err := newFreewillTaskReflectionSink(appraisals, adaptiveReflectionProvider, "owner-e32")
	if err != nil {
		t.Fatal(err)
	}
	service.SetTerminalFactSink(facts)
	service.SetTaskAppraisalSink(appraisals)
	service.SetTaskReflectionSink(reflections)
	childApprovals := approval.NewStore(runsDir)
	dispatcher := &oneCycleChildDispatcher{runDir: runsDir, source: source, approvalStore: childApprovals, notebookEvidence: true}
	defer func() {
		if dispatcher.runtime != nil {
			_ = dispatcher.runtime.close()
		}
	}()
	service.SetExecutionDispatcher(dispatcher)
	woken, err := wake.HandleScheduledTick(ctx, time.Date(2031, 1, 2, 3, 4, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("static wake: %v", err)
	}
	beforeSource, err := os.ReadFile(filepath.Join(source, "NOTEBOOK.md"))
	if err != nil {
		t.Fatal(err)
	}
	pending, err := service.RequestApproval(ctx, woken.State.RunID)
	if err != nil {
		t.Fatalf("request intention approval: %v", err)
	}
	if dispatcher.starts != 0 || string(beforeSource) != "Notebook starts here.\n" {
		t.Fatal("unapproved intention dispatched or mutated source")
	}
	intentionReceiptBefore, err := parentApprovals.Load(woken.State.RunID, pending.Freewill.ApprovalRef)
	if err != nil || intentionReceiptBefore.Status != approval.StatusPending {
		t.Fatalf("intention approval was not pending before decision: receipt=%#v err=%v", intentionReceiptBefore, err)
	}
	t.Logf("NOTEBOOK_EVIDENCE source_repo=%s source_file=%s source_before=%q", source, filepath.Join(source, "NOTEBOOK.md"), beforeSource)
	t.Logf("NOTEBOOK_EVIDENCE intention_gate_before_decision approval_ref=%s approval_status=%s source_unchanged=true dispatch_starts=%d", pending.Freewill.ApprovalRef, intentionReceiptBefore.Status, dispatcher.starts)
	granted, err := service.Decide(ctx, woken.State.RunID, pending.Freewill.ApprovalRef, "grant", "owner", "")
	if err != nil {
		t.Fatalf("grant intention: %v", err)
	}
	intentionReceiptAfter, err := parentApprovals.Load(woken.State.RunID, pending.Freewill.ApprovalRef)
	if err != nil || intentionReceiptAfter.Status != approval.StatusApproved {
		t.Fatalf("intention approval was not approved after decision: receipt=%#v err=%v", intentionReceiptAfter, err)
	}
	t.Logf("NOTEBOOK_EVIDENCE intention_decision=grant fixture_actor=owner approval_status=%s", intentionReceiptAfter.Status)
	childID := granted.Freewill.ExecutionDispatch.ChildRunID
	childPending, err := childApprovals.List(childID)
	if err != nil || len(childPending) != 1 || childPending[0].Status != approval.StatusPending {
		files, _ := filepath.Glob(filepath.Join(runsDir, childID, "approvals", "*.json"))
		proposalCalls := 0
		if dispatcher.runner != nil {
			proposalCalls = dispatcher.runner.proposalCalls
		}
		t.Fatalf("patch approval=%#v err=%v dispatch=%+v child=%s starts=%d proposals=%d workspace=%s files=%v start_error=%s", childPending, err,
			granted.Freewill.ExecutionDispatch, childID, dispatcher.starts, proposalCalls, dispatcher.workspace, files, dispatcher.startError)
	}
	childBefore, err := os.ReadFile(filepath.Join(dispatcher.workspace, "NOTEBOOK.md"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.ReplaceAll(string(childBefore), "\r\n", "\n") != "Notebook starts here.\n" || dispatcher.runner.proposalCalls != 1 {
		t.Fatalf("child changed before patch grant: content=%q proposals=%d", childBefore, dispatcher.runner.proposalCalls)
	}
	t.Logf("NOTEBOOK_EVIDENCE child_workspace=%s notebook_before_patch_approval=%q patch_approval_status=%s", dispatcher.workspace, childBefore, childPending[0].Status)
	if err := gitx.EnsureClean(ctx, source); err != nil {
		t.Fatalf("source changed before patch grant: %v", err)
	}
	patchApproval, err := childApprovals.Load(childID, childPending[0].ApprovalID)
	if err != nil {
		t.Fatal(err)
	}
	if err := patchApproval.ApproveWithReason("patch-owner", "reviewed requested scope"); err != nil {
		t.Fatal(err)
	}
	if err := childApprovals.Save(patchApproval); err != nil {
		t.Fatal(err)
	}
	t.Logf("NOTEBOOK_EVIDENCE patch_decision=approve fixture_actor=%s approval_status=%s target_paths=%v", patchApproval.ApprovedBy, patchApproval.Status, patchApproval.PatchPlan.Paths)
	t.Logf("NOTEBOOK_EVIDENCE approved_unified_diff:\n%s", patchApproval.Content)
	terminalState, err := dispatcher.runtime.runtime.Resume(ctx, childID)
	if err != nil || terminalState.Status != multiagent.RunStatusCompleted {
		t.Fatalf("resume child after separate patch grant: status=%s err=%v", terminalState.Status, err)
	}
	childAfter, err := os.ReadFile(filepath.Join(dispatcher.workspace, "NOTEBOOK.md"))
	if err != nil || strings.ReplaceAll(string(childAfter), "\r\n", "\n") != "Notebook starts here.\nSynthetic Freewill note: completed the bounded task.\n" {
		t.Fatalf("child patch result=%q err=%v", childAfter, err)
	}
	t.Logf("NOTEBOOK_EVIDENCE after_first_apply file=%s content=%q", filepath.Join(dispatcher.workspace, "NOTEBOOK.md"), childAfter)
	sourceAfter, err := os.ReadFile(filepath.Join(source, "NOTEBOOK.md"))
	if err != nil || strings.ReplaceAll(string(sourceAfter), "\r\n", "\n") != "Notebook starts here.\n" {
		t.Fatalf("source was mutated: %q err=%v", sourceAfter, err)
	}
	t.Logf("NOTEBOOK_EVIDENCE source_after_apply file=%s content=%q source_content_unchanged=true", filepath.Join(source, "NOTEBOOK.md"), sourceAfter)
	if dispatcher.runner.session.commands != 0 {
		t.Fatalf("sandbox executed %d commands; expected no provider/OCI command", dispatcher.runner.session.commands)
	}
	if err := finalizeTerminalReferenceRun(ctx, runsDir, &dispatcher.manifest, dispatcher.runtime, terminalState); err != nil {
		t.Fatalf("write terminal report: %v", err)
	}
	if !dispatcher.manifest.WorkspaceCleaned {
		t.Fatal("terminal finalization did not record workspace cleanup")
	}
	if _, err := os.Stat(filepath.Join(dispatcher.workspace, "NOTEBOOK.md")); !os.IsNotExist(err) {
		t.Fatalf("terminal finalization did not remove disposable notebook worktree: err=%v", err)
	}
	t.Logf("NOTEBOOK_EVIDENCE terminal_finalization workspace_cleaned=%t notebook_file_after_finalize=absent source_file_retained=%s", dispatcher.manifest.WorkspaceCleaned, filepath.Join(source, "NOTEBOOK.md"))
	result, err := freewillTerminalResultFromReferenceRun(ctx, runsDir, childID)
	if err != nil {
		t.Fatalf("verify terminal report: %v", err)
	}
	terminal, err := service.ReconcileExecutionTerminal(ctx, woken.State.RunID, result)
	if err != nil {
		t.Fatalf("project child result: %v", err)
	}
	status, err := service.Status(ctx, woken.State.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if status.ExecutionStatus != "completed" || status.ChildStatus != string(multiagent.RunStatusCompleted) || status.ExecutionReportSHA256 != result.ReportSHA256 || status.ValidationSummary != "passed" || status.ExecutionReportRef != "multiagent_report.json" {
		t.Fatalf("Freewill status omitted verified terminal report: %#v", status)
	}
	if adaptiveReflectionProvider.base.calls != 1 || adaptiveReflectionProvider.followUpCalls != 1 {
		t.Fatalf("governed terminal path did not produce one bounded adaptive follow-up: base=%d follow-up=%d", adaptiveReflectionProvider.base.calls, adaptiveReflectionProvider.followUpCalls)
	}
	var persistedOutcome freewillTaskOutcome
	var persistedReport freewillTaskAppraisal
	var persistedAdaptive freewillAdaptiveTaskReflection
	for _, entry := range mustFreewillRecent(t, facts) {
		switch entry.Source {
		case freewillTaskOutcomeSource:
			_ = json.Unmarshal([]byte(entry.Content), &persistedOutcome)
		case freewillTaskAppraisalSource:
			_ = json.Unmarshal([]byte(entry.Content), &persistedReport)
		case freewillTaskReflectionSource:
			var candidate freewillAdaptiveTaskReflection
			if json.Unmarshal([]byte(entry.Content), &candidate) == nil && candidate.Kind == "task_reflection_adaptive_follow_up" {
				persistedAdaptive = candidate
			}
		}
	}
	if persistedOutcome.Status != "completed" || persistedOutcome.Validation != "passed" || persistedReport.PerceivedOutcome != "not_completed" || persistedAdaptive.HostOutcome != "completed" || persistedAdaptive.SelfReportOutcome != "not_completed" || persistedAdaptive.FollowUpCalls != 1 || persistedAdaptive.RevisedHypothesis == "" {
		t.Fatalf("governed task contradiction/revision metadata incomplete: outcome=%#v report=%#v adaptive=%#v", persistedOutcome, persistedReport, persistedAdaptive)
	}
	// E33 associates the actual governed child receipt above with an explicitly
	// activated synthetic goal. The second task is only a local proposal basis.
	baseline := multiagent.FreewillTerminalFact{ProjectID: scope.ProjectID, Workspace: source, AgentID: "synthetic-agent", IntentionID: "goal-baseline-intention", ParentRunID: "goal-baseline-parent", ChildRunID: "goal-baseline-child", Status: "completed", ReportRef: "multiagent_report.json", ReportSHA256: strings.Repeat("f", 64), ValidationSummary: "passed", RecordedAt: time.Date(2031, 1, 2, 3, 6, 0, 0, time.UTC)}
	baselineEvent := event.NewEvent(event.EventFreewillExecutionCompleted, "synthetic-goal-baseline", map[string]any{"child_run_id": baseline.ChildRunID, "report_ref": baseline.ReportRef, "report_sha256": baseline.ReportSHA256, "validation_summary": baseline.ValidationSummary})
	baselineEvent.Metadata.RunID = baseline.ParentRunID
	if err := events.Store(ctx, baselineEvent); err != nil {
		t.Fatal(err)
	}
	if err := facts.CaptureFreewillTerminalFact(ctx, baseline); err != nil {
		t.Fatal(err)
	}
	if err := appraisals.Capture(ctx, baseline); err != nil {
		t.Fatal(err)
	}
	goalProvider := &freewillGoalFake{}
	goalSink, err := newFreewillGoalProposalSink(appraisals, goalProvider, "owner-e32", scope.ProjectID, source, "synthetic-agent")
	if err != nil {
		t.Fatal(err)
	}
	goalEvidence := make([]freewillGoalEvidence, 0, 2)
	for _, id := range []string{childID, baseline.ChildRunID} {
		rows, readErr := goalSink.readTaskEvidence(ctx, id)
		if readErr != nil {
			t.Fatal(readErr)
		}
		goalEvidence = append(goalEvidence, rows...)
	}
	goalProvider.output = goalOutput(t, goalEvidence[0].OutcomeID, goalEvidence[1].OutcomeID)
	goalProposal, err := goalSink.Propose(ctx, "owner-e32", scope.ProjectID, "synthetic-agent", []string{childID, baseline.ChildRunID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := goalSink.Decide(ctx, "owner-e32", scope.ProjectID, "synthetic-agent", goalProposal.ProposalID, "accept"); err != nil {
		t.Fatal(err)
	}
	activeGoal, err := goalSink.Activate(ctx, "owner-e32", scope.ProjectID, "synthetic-agent", goalProposal.ProposalID)
	if err != nil {
		t.Fatal(err)
	}
	associated, err := goalSink.CheckIn(ctx, "owner-e32", scope.ProjectID, "synthetic-agent", goalProposal.ProposalID, activeGoal.Goal.Revision, activeGoal.Goal.GoalID, "e33-governed-check-in", childID, "synthetic owner tentative progress report")
	if err != nil || len(associated.Progress) != 1 || len(associated.Reviews) != 1 || associated.Progress[0].ChildRunID != childID || associated.Progress[0].ReceiptRef != goalEvidence[0].OutcomeID || associated.Progress[0].ReceiptEventID == "" || associated.Progress[0].ReportSHA256 != result.ReportSHA256 || associated.Goal.Revision != activeGoal.Goal.Revision {
		t.Fatalf("actual governed terminal receipt did not produce one scoped progress/review: %+v err=%v", associated, err)
	}
	reopenedFacts, err := newFreewillTerminalFactMemorySink(reflectionData, scope.ProjectID, source, events, "owner-e32")
	if err != nil {
		t.Fatal(err)
	}
	reopenedAppraisals, err := newFreewillTaskAppraisalSink(reopenedFacts, &freewillRetrospectiveFake{}, "owner-e32")
	if err != nil {
		t.Fatal(err)
	}
	reopenedGoalSink, err := newFreewillGoalProposalSink(reopenedAppraisals, goalProvider, "owner-e32", scope.ProjectID, source, "synthetic-agent")
	if err != nil {
		t.Fatal(err)
	}
	reopenedGoal, err := reopenedGoalSink.Read(ctx, "owner-e32", scope.ProjectID, "synthetic-agent", goalProposal.ProposalID)
	if err != nil || len(reopenedGoal.Progress) != 1 || len(reopenedGoal.Reviews) != 1 || reopenedGoal.Progress[0].RecordID != associated.Progress[0].RecordID || reopenedGoal.Reviews[0].RecordID != associated.Reviews[0].RecordID || reopenedGoal.Reviews[0].ProgressRecordID != associated.Progress[0].RecordID {
		t.Fatalf("reopened actual governed goal association/review mismatch: %+v err=%v", reopenedGoal, err)
	}
	reopenedReflections, err := newFreewillTaskReflectionSink(reopenedAppraisals, &freewillAdaptiveTaskReflectionFake{}, "owner-e32")
	if err != nil {
		t.Fatal(err)
	}
	latestReflection, err := reopenedReflections.ReadLatestOwnerProjectReflection(ctx, "owner-e32", scope.ProjectID, source, "synthetic-agent")
	if err != nil || latestReflection == nil || latestReflection.Hypothesis != persistedAdaptive.RevisedHypothesis {
		t.Fatalf("reopened exact-scope reader did not return adaptive revision: %#v err=%v", latestReflection, err)
	}
	revision := terminal.Revision
	terminalChildRecord, err := dispatcher.runtime.runtime.Inspect(ctx, childID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.DispatchApproved(ctx, woken.State.RunID); err != nil {
		t.Fatalf("replay accepted dispatch: %v", err)
	}
	replayed, err := service.ReconcileExecutionTerminal(ctx, woken.State.RunID, result)
	if err != nil || replayed.Revision != revision {
		t.Fatalf("terminal replay changed parent: revision=%d want=%d err=%v", replayed.Revision, revision, err)
	}
	if adaptiveReflectionProvider.base.calls != 1 || adaptiveReflectionProvider.followUpCalls != 1 {
		t.Fatalf("terminal replay repeated adaptive reflection call: base=%d follow-up=%d", adaptiveReflectionProvider.base.calls, adaptiveReflectionProvider.followUpCalls)
	}
	if _, err := dispatcher.runtime.runtime.Resume(ctx, childID); err != nil {
		t.Fatalf("terminal child replay: %v", err)
	}
	childAfterReplay, err := dispatcher.runtime.runtime.Inspect(ctx, childID)
	if err != nil || childAfterReplay.Revision != terminalChildRecord.Revision || dispatcher.starts != 1 || dispatcher.runner.proposalCalls != 1 {
		t.Fatalf("child replay was not idempotent: revision=%d prior=%d starts=%d proposals=%d err=%v", childAfterReplay.Revision, terminalChildRecord.Revision, dispatcher.starts, dispatcher.runner.proposalCalls, err)
	}
	if _, err := os.Stat(filepath.Join(dispatcher.workspace, "NOTEBOOK.md")); !os.IsNotExist(err) {
		t.Fatalf("completed-child replay recreated the cleaned notebook worktree: err=%v", err)
	}
	t.Logf("NOTEBOOK_EVIDENCE after_completed_child_replay_same_process notebook_file=absent; workspace_was_already_removed_by_terminal_finalization; duplicate_note_content_not_observable; process_restart_not_tested")
	deniedReceipt := approval.NewApproval(childID, patchApproval.CorrelationID, patchApproval.RequestedBy, patchApproval.Project,
		approval.MutationApplyPatch, "NOTEBOOK.md", patchApproval.Content,
		approval.PolicyDecision{Decision: approval.DecisionRequiresApproval, Reason: "separate fixture receipt"})
	deniedReceipt.PatchPlan = patchApproval.PatchPlan
	deniedReceipt.SandboxBinding = patchApproval.SandboxBinding
	deniedKey := sha256.Sum256([]byte("denied-history-" + patchApproval.ApprovalID))
	deniedReceipt.IdempotencyKey = hex.EncodeToString(deniedKey[:])
	if err := deniedReceipt.Deny("second-reviewer", "follow-up patch declined"); err != nil {
		t.Fatal(err)
	}
	if err := childApprovals.Save(deniedReceipt); err != nil {
		t.Fatal(err)
	}
	historyRuntime := &freewillServeRuntime{store: store, childApprovals: childApprovals, runDir: runsDir, executionEnabled: true}
	history, err := historyRuntime.ListChildApprovalHistory(ctx, woken.State.RunID, childID)
	if err != nil || len(history) != 2 {
		t.Fatalf("terminal child decision history=%+v err=%v", history, err)
	}
	if history[0].Decision != "deny" || history[0].Actor != "second-reviewer" || history[0].Reason != "follow-up patch declined" ||
		history[1].Decision != "grant" || history[1].Actor != "patch-owner" || history[1].Reason != "reviewed requested scope" || history[1].PatchSHA256 == "" {
		t.Fatalf("terminal child decision receipts are incomplete: %+v", history)
	}
	replayedHistory, err := historyRuntime.ListChildApprovalHistory(ctx, woken.State.RunID, childID)
	if err != nil || !reflect.DeepEqual(history, replayedHistory) {
		t.Fatalf("terminal child history replay changed receipts: first=%+v replay=%+v err=%v", history, replayedHistory, err)
	}
	if _, err := historyRuntime.ListChildApprovalHistory(ctx, woken.State.RunID, childID+"-other"); err == nil {
		t.Fatal("history accepted a child not bound to the granted parent")
	}
}
