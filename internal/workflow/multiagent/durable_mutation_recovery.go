package multiagent

import (
	"context"
	"errors"
	"fmt"

	"github.com/emaharmony/prizm/internal/event"
)

// mutationExecutionProposalResolver is the optional capability a RoleRunner
// exposes so the durable runtime can reconcile an uncertain mutation without
// a model call. Implemented by AgentRoleRunner (Batch 12 §1).
type mutationExecutionProposalResolver interface {
	ResolveExecutionProposals(ctx context.Context, query ProposalQuery) ([]ProposalReference, error)
}

// recoverUncertainMutation reconciles a run whose mutation-bearing role visit
// ended without a provable terminal state (crash, truncated final, reply
// allowance exhaustion). It queries the durable approval store for the
// execution's proposals and reconciles each against the live workspace:
//
//	applied      → the execution outcome is proven; the caller may advance
//	               through the existing approved-task pipeline (approval
//	               binding + tree-basis re-verification still apply on resume).
//	not_applied  → no mutation landed; the caller may re-enter the role.
//	ambiguous / partial / divergent → fail closed (no recovery).
//
// The recovery never fabricates a role response: a proven-applied outcome is
// marked RoleReportMissing so telemetry and handoffs record that the host,
// not the model, derived it.
func (r *DurableRuntime) recoverUncertainMutation(ctx context.Context, record DurableRun) ([]ProposalReference, []ProposalApplyResult, bool, string) {
	if r.proposals == nil {
		return nil, nil, false, "proposal lifecycle unavailable"
	}
	resolver, ok := r.supervisor.runner.(mutationExecutionProposalResolver)
	if !ok {
		return nil, nil, false, "runner does not expose proposal reconciliation"
	}
	role := record.State.CurrentRole
	roleState := record.State.RoleStates[role]
	executionKey := record.ActiveExecutionKey
	if executionKey == "" {
		executionKey = roleState.LastExecutionKey
	}
	if executionKey == "" {
		return nil, nil, false, "no execution key recorded for the uncertain visit"
	}
	refs, err := resolver.ResolveExecutionProposals(ctx, ProposalQuery{
		RunID: record.State.RunID, ExecutionKey: executionKey, Role: role,
	})
	if err != nil {
		return nil, nil, false, "proposal resolution failed: " + err.Error()
	}
	if len(refs) == 0 {
		return nil, nil, false, "no durable proposals recorded for the uncertain visit"
	}
	var applies []ProposalApplyResult
	for _, ref := range refs {
		if ref.ProposalID == "" || ref.ApprovalID == "" {
			return nil, nil, false, "durable proposal reference lacks proposal/approval identity"
		}
		operation := ProposalOperation{
			RunID: record.State.RunID, ProposalID: ref.ProposalID, ApprovalID: ref.ApprovalID,
			ApplyKey:    proposalApplyKey(record.State.RunID, ref.ProposalID),
			WorkspaceID: record.State.WorkspaceID, ExecutionKey: executionKey, Role: role,
			PatchPlan: cloneGitPatchPlan(ref.PatchPlan),
		}
		reconciliation, applyResult, err := r.proposals.Reconcile(ctx, operation)
		if err != nil {
			return nil, nil, false, "reconciliation failed for " + ref.ProposalID + ": " + err.Error()
		}
		switch reconciliation {
		case ProposalApplied:
			// proven applied: keep verifying the remaining refs
			applies = append(applies, applyResult)
		case ProposalNotApplied:
			return nil, nil, false, "proposal " + ref.ProposalID + " verified not applied"
		default:
			return nil, nil, false, "proposal " + ref.ProposalID + " state ambiguous: " + string(reconciliation)
		}
	}
	r.emitMutationReconciliation(record, refs, executionKey, "applied")
	return refs, applies, true, ""
}

// emitMutationReconciliation records the host-derived reconciliation in the
// durable event stream: no model call, no fabricated report.
func (r *DurableRuntime) emitMutationReconciliation(record DurableRun, refs []ProposalReference, executionKey, reconciliation string) {
	ids := make([]string, 0, len(refs))
	for _, ref := range refs {
		ids = append(ids, ref.ProposalID+":"+ref.ApprovalID)
	}
	r.buffer.Emit(event.NewEvent(event.EventMultiAgentMutationReconciled, durableEventSource, map[string]any{
		"run_id": record.State.RunID, "execution_key": executionKey,
		"role": string(record.State.CurrentRole), "reconciliation": reconciliation,
		"proposals": ids, "role_report_missing": true,
	}).WithCorrelationID(record.State.RunID))
}

// completeReconciledMutation folds the interrupted attempt into a
// host-derived role outcome and routes the proved execution through the
// existing approved-task pipeline. It never fabricates a model response:
// the result carries RoleReportMissing and a reconciliation event was
// already emitted. Role iterations/usage come from the durable retry
// accumulator (exactly-once: the accumulator is archived into history and
// cleared, so the normal finalize path cannot fold it a second time).
func (r *DurableRuntime) completeReconciledMutation(ctx context.Context, record DurableRun, refs []ProposalReference, applies []ProposalApplyResult) (DurableRun, error) {
	now := r.now().UTC()
	role := record.State.CurrentRole
	retryState := record.Retry
	result := RoleRunResult{Outcome: OutcomeImplementationReady, Proposals: refs}
	if retryState != nil {
		result.LocalIterations = retryState.AccumulatedIterations
		result.TokenUsage = retryState.AccumulatedUsage
		result.Retries = retryState.RecoveryNumber
		if result.LocalIterations <= 0 {
			result.LocalIterations = 1
		}
	} else {
		result.LocalIterations = 1
	}
	result.Metadata.RoleReportMissing = true
	if retryState != nil {
		appendRetryHistory(&record, retryState)
		record.Retry = nil
	}
	roleState := record.State.RoleStates[role]
	if roleState.EnteredAt != nil {
		result.Metadata.StartedAt = *roleState.EnteredAt
	}
	result.Metadata.FinishedAt = now
	result.Metadata.RoleReportMissing = true
	roleState.LastOutcome = result.Outcome
	roleState.LastError = "role report missing: host-derived reconciliation (final model response not produced)"
	roleState.UpdatedAt = now
	record.State.RoleStates[role] = roleState
	// The developer→tester transition requires an outgoing handoff draft.
	// The host derives it from DURABLE data only (never from a fabricated
	// model report): objective = the run task, evidence = the reconciled
	// apply records (canonical diff paths on disk), reason = honest note.
	draft := HandoffDraft{
		Objective: record.State.CurrentTask.Description,
		Reason:    "host-derived reconciliation: mutation verified applied in the workspace; the developer's final model report is missing (interruption at the tool→final boundary)",
	}
	for _, apply := range applies {
		if apply.DiffPath != "" {
			draft.Evidence = append(draft.Evidence, ArtifactRef{Kind: ArtifactReport, URI: apply.DiffPath})
		}
	}
	for _, ref := range refs {
		draft.Evidence = append(draft.Evidence, ArtifactRef{Kind: ArtifactValidation, URI: "proposal:" + ref.ProposalID + "/approval:" + ref.ApprovalID})
	}
	if draft.Evidence == nil {
		draft.Evidence = []ArtifactRef{}
	}
	result.OutgoingHandoff = &draft
	return r.pauseForProposals(ctx, record, role, result, now, now, nil)
}

var errMutationRecoveryUnavailable = errors.New("mutation reconciliation unavailable")
var _ = fmt.Sprintf
