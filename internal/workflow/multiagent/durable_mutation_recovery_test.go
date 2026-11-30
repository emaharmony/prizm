package multiagent

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// stubRecoveryRunner exposes only the reconciliation capability; RunRole is
// never called by the recovery path (that absence is itself part of the
// proof: reconciliation must not require a model call).
type stubRecoveryRunner struct {
	refs []ProposalReference
	err  error
}

func (r *stubRecoveryRunner) RunRole(context.Context, RoleRunRequest) (RoleRunResult, error) {
	return RoleRunResult{}, errors.New("runrole must not be called during reconciliation")
}

func (r *stubRecoveryRunner) ResolveExecutionProposals(_ context.Context, _ ProposalQuery) ([]ProposalReference, error) {
	if r.err != nil {
		return nil, r.err
	}
	return r.refs, nil
}

type reconciliation int

const (
	reconApplied reconciliation = iota
	reconNotApplied
	reconAmbiguous
)

type stubProposalLifecycle struct {
	mode  reconciliation
	err   error
	calls int
}

func (s *stubProposalLifecycle) Decision(context.Context, ProposalOperation) (ProposalDecision, string, error) {
	return ProposalPending, "", errors.New("not used by recovery")
}

func (s *stubProposalLifecycle) Apply(context.Context, ProposalOperation) (ProposalApplyResult, error) {
	return ProposalApplyResult{}, errors.New("recovery must not apply")
}

func (s *stubProposalLifecycle) Reconcile(context.Context, ProposalOperation) (ProposalReconciliation, ProposalApplyResult, error) {
	s.calls++
	switch s.mode {
	case reconApplied:
		return ProposalApplied, ProposalApplyResult{Success: true, ObservedTree: "tree-after"}, nil
	case reconNotApplied:
		return ProposalNotApplied, ProposalApplyResult{}, nil
	default:
		return ProposalAmbiguous, ProposalApplyResult{}, s.err
	}
}

type captureEvents struct{ kinds []string }

func (c *captureEvents) Start() error { return nil }
func (c *captureEvents) Publish(evt interface{}) error {
	type typeGetter interface{ Type() string }
	if g, ok := evt.(typeGetter); ok {
		c.kinds = append(c.kinds, g.Type())
	}
	return nil
}

// seededPausedRecord drives a real workflow visit into the durable
// execution_reconciliation pause (fail-closed baseline) and returns the
// loaded record — a contract-valid uncertain record produced by the runtime
// itself, never hand-assembled.
func seededPausedRecord(t *testing.T, env durableTestEnvironment, runID string) DurableRun {
	t.Helper()
	runner := &ambiguousMutationThenSuccessRunner{}
	runtime := newDurableRuntimeForTest(t, validDefinition(), runner, env.store, env.claimer, env.events)
	request := testRunRequest()
	request.RunID = runID
	_, _ = runtime.Run(context.Background(), request)
	stored, err := env.store.Load(context.Background(), runID)
	if err != nil || stored.Waiting == nil || stored.Waiting.Kind != "execution_reconciliation" {
		t.Fatalf("seed run did not pause for reconciliation: waiting=%#v err=%v", stored.Waiting, err)
	}
	return stored
}

func recoveryRuntime(t *testing.T, env durableTestEnvironment, refs []ProposalReference, lifecycle ProposalLifecycle) (*DurableRuntime, *stubRecoveryRunner) {
	t.Helper()
	runner := &stubRecoveryRunner{refs: refs}
	runtime := newDurableRuntimeForTest(t, validDefinition(), runner, env.store, env.claimer, env.events,
		DurableRuntimeOptions{Proposals: lifecycle})
	return runtime, runner
}

func validRecoveryRefs() []ProposalReference {
	return []ProposalReference{{
		ProposalID: "prop-recovery-1",
		ApprovalID: "appr-recovery-1",
	}}
}

// §4 gate: uncertain pause over a PROVEN-applied mutation does not pause for
// reconciliation — it routes through the approved-task pipeline with a
// host-derived outcome marked RoleReportMissing, retry archived exactly once.
func TestRecoveryConvertsProvenAppliedMutationToApprovedTask(t *testing.T) {
	env := newDurableTestEnvironment(t)
	record := seededPausedRecord(t, env, "run-recovery-applied")
	lifecycle := &stubProposalLifecycle{mode: reconApplied}
	runtime, _ := recoveryRuntime(t, env, validRecoveryRefs(), lifecycle)
	var waiting *RunWaitingError
	_, waitErr := runtime.pauseUncertainExecution(context.Background(), record)
	stored, loadErr := env.store.Load(context.Background(), "run-recovery-applied")
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	if stored.ApprovedTask == nil || len(stored.ApprovedTask.Proposals) != 1 {
		t.Fatalf("expected approved-task proposal pipeline, got approved_task=%#v", stored.ApprovedTask)
	}
	if stored.PendingTransition != nil {
		t.Fatalf("transition must stay pending until approval+apply: %#v", stored.PendingTransition)
	}
	if !errors.As(waitErr, &waiting) || stored.Waiting == nil || stored.Waiting.Kind != "proposal_approval" {
		t.Fatalf("expected approval-class wait, got waiting=%#v err=%v", stored.Waiting, waitErr)
	}
	if stored.Retry != nil {
		t.Fatalf("retry accumulator must be folded exactly once, got %#v", stored.Retry)
	}
	res := stored.ApprovedTask.Result
	if res.Outcome != OutcomeImplementationReady || !res.Metadata.RoleReportMissing || res.LocalIterations <= 0 {
		t.Fatalf("host-derived result wrong: %#v", res)
	}
	// The transition contract requires an outgoing handoff; the host
	// derives it from durable reconciliation evidence, never a model reply.
	if res.OutgoingHandoff == nil || res.OutgoingHandoff.Reason == "" || len(res.OutgoingHandoff.Evidence) == 0 {
		t.Fatalf("host-derived handoff missing: %#v", res.OutgoingHandoff)
	}
	if res.OutgoingHandoff.Objective == "" || !strings.Contains(res.OutgoingHandoff.Reason, "host-derived reconciliation") {
		t.Fatalf("host-derived handoff content wrong: %+v", res.OutgoingHandoff)
	}
	if lifecycle.calls != 1 {
		t.Fatalf("reconcile called %d times, want exactly 1", lifecycle.calls)
	}
}

// §4 gate: proven NOT-applied fails closed (no recovery to waiting-for-
// approval; the mutation intent stays durable and the run stays paused).
func TestRecoveryRefusesProvenUnappliedMutation(t *testing.T) {
	env := newDurableTestEnvironment(t)
	record := seededPausedRecord(t, env, "run-recovery-unapplied")
	lifecycle := &stubProposalLifecycle{mode: reconNotApplied}
	runtime, _ := recoveryRuntime(t, env, validRecoveryRefs(), lifecycle)
	_, _ = runtime.pauseUncertainExecution(context.Background(), record)
	stored, loadErr := env.store.Load(context.Background(), "run-recovery-unapplied")
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	if stored.Waiting == nil || stored.Waiting.Kind != "execution_reconciliation" {
		t.Fatalf("unapplied must stay in fail-closed reconciliation wait, got %#v", stored.Waiting)
	}
	if stored.Retry == nil || !stored.Retry.MutationPossible {
		t.Fatalf("mutation intent must stay durable, got retry=%#v", stored.Retry)
	}
}

// §4 gate: ambiguous workspace state fails closed with an actionable reason
// on the durable recovery event; the run remains paused for reconciliation.
func TestRecoveryFailsClosedOnAmbiguousState(t *testing.T) {
	env := newDurableTestEnvironment(t)
	record := seededPausedRecord(t, env, "run-recovery-ambiguous")
	lifecycle := &stubProposalLifecycle{mode: reconAmbiguous, err: errors.New("tree hash diverged from patch plan")}
	runtime, _ := recoveryRuntime(t, env, validRecoveryRefs(), lifecycle)
	_, _ = runtime.pauseUncertainExecution(context.Background(), record)
	stored, loadErr := env.store.Load(context.Background(), "run-recovery-ambiguous")
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	if stored.Waiting == nil || stored.Waiting.Kind != "execution_reconciliation" {
		t.Fatalf("ambiguous must keep reconciliation wait, got %#v", stored.Waiting)
	}
	if stored.Failure == nil || stored.Failure.Kind != "uncertain_execution" {
		t.Fatalf("expected fail-closed failure record, got %#v", stored.Failure)
	}
}

// §4 gate: reconciliation without recorded proposals (no approval binding
// exists) fails closed — it must never invent a mutation outcome.
func TestRecoveryFailsClosedWithoutDurableProposals(t *testing.T) {
	env := newDurableTestEnvironment(t)
	record := seededPausedRecord(t, env, "run-recovery-noproposals")
	runtime, _ := recoveryRuntime(t, env, nil, &stubProposalLifecycle{mode: reconApplied})
	_, _ = runtime.pauseUncertainExecution(context.Background(), record)
	stored, loadErr := env.store.Load(context.Background(), "run-recovery-noproposals")
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	if stored.Waiting == nil || stored.Waiting.Kind != "execution_reconciliation" {
		t.Fatalf("no durable proposals must keep fail-closed wait, got %#v", stored.Waiting)
	}
	if stored.ApprovedTask != nil {
		t.Fatal("no fabricated approved task permitted")
	}
}

// §4 gate: pauseUncertainExecution WITHOUT any reconciliation capability
// (runners that do not expose proposals, nil lifecycle) still pauses
// fail-closed — existing behavior preserved, default-off by construction.
func TestRecoveryAbsentBehaviorUnchanged(t *testing.T) {
	env := newDurableTestEnvironment(t)
	record := seededPausedRecord(t, env, "run-recovery-absent")
	runner := &unreconciledRunner{}
	runtime := newDurableRuntimeForTest(t, validDefinition(), runner, env.store, env.claimer, env.events)
	_, _ = runtime.pauseUncertainExecution(context.Background(), record)
	stored, loadErr := env.store.Load(context.Background(), "run-recovery-absent")
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	if stored.Waiting == nil || stored.Waiting.Kind != "execution_reconciliation" || stored.Retry == nil || !stored.Retry.MutationPossible {
		t.Fatalf("behavior must be unchanged without capability: %#v", stored.Waiting)
	}
}

type unreconciledRunner struct{}

func (unreconciledRunner) RunRole(context.Context, RoleRunRequest) (RoleRunResult, error) {
	return RoleRunResult{}, errors.New("unused")
}

// §4 gate (the run_01M8PH4RN4M53F6FBQA20CDAPK class, now durable-first): a
// record ALREADY pausing for execution_reconciliation re-verifies workspace
// evidence on resume; a proven-applied mutation converts to the approved-task
// pipeline instead of re-pausing forever. No re-application, no model call.
func TestResumeOfReconciliationPauseHealsProvenAppliedMutation(t *testing.T) {
	env := newDurableTestEnvironment(t)
	record := seededPausedRecord(t, env, "run-recovery-resume")
	runtimeReconciledPause(t, env, record)
	stored, loadErr := env.store.Load(context.Background(), "run-recovery-resume")
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	if stored.Waiting == nil || stored.Waiting.Kind != "proposal_approval" {
		t.Fatalf("resume must heal into proposal_approval, got %#v", stored.Waiting)
	}
	if stored.ApprovedTask == nil || len(stored.ApprovedTask.Proposals) == 0 {
		t.Fatal("approved task must carry the reconciled proposals")
	}
	if stored.PendingTransition != nil {
		t.Fatalf("no re-application or transition before approval: %#v", stored.PendingTransition)
	}
}

func runtimeReconciledPause(t *testing.T, env durableTestEnvironment, record DurableRun) {
	t.Helper()
	rt, _ := recoveryRuntime(t, env, validRecoveryRefs(), &stubProposalLifecycle{mode: reconApplied})
	_, _ = rt.drive(context.Background(), record, false)
}
