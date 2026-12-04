package multiagent

import (
	"os"

	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/emaharmony/prizm/internal/event"
	"github.com/emaharmony/prizm/internal/gitx"
	"github.com/emaharmony/prizm/internal/validation"
)

// AgentRoleRunner adapts Prism's bounded agent execution seam to RoleRunner.
type AgentRoleRunner struct {
	profiles              AgentProfileResolver
	executor              AgentExecutor
	workspaces            WorkspaceResolver
	approvals             ApprovalChecker
	validation            ValidationRunner
	proposals             ProposalResolver
	patchBase             func(context.Context, string) (string, error)
	sandboxApprovalBridge bool
	promptEditor          func(request RoleRunRequest, prompt string) string
	events                EventSink
	now                   func() time.Time
}

// SetEventSink connects validation lifecycle events to the durable runtime's
// canonical outbox. It is called during runtime composition.
func (r *AgentRoleRunner) SetEventSink(sink EventSink) { r.events = sink }

// AgentRoleRunnerOptions supplies the existing governance and workspace
// authorities used by the adapter.
type AgentRoleRunnerOptions struct {
	Profiles              AgentProfileResolver
	Executor              AgentExecutor
	Workspaces            WorkspaceResolver
	Approvals             ApprovalChecker
	Validation            ValidationRunner
	Proposals             ProposalResolver
	PatchBase             func(context.Context, string) (string, error)
	SandboxApprovalBridge bool
	Clock                 func() time.Time
	// PromptEditor optionally rewrites the composed role prompt before the
	// execution (e.g. compact reviewer evidence-package injection). It must
	// be deterministic, bounded, and never change the role or the schema
	// instruction semantics (Batch 12 Run-3 wiring).
	PromptEditor func(request RoleRunRequest, prompt string) string
}

// NewAgentRoleRunner creates the real Prism agent adapter.
func NewAgentRoleRunner(options AgentRoleRunnerOptions) (*AgentRoleRunner, error) {
	if options.Profiles == nil {
		return nil, errors.New("multiagent: agent profile resolver is required")
	}
	if options.Executor == nil {
		return nil, errors.New("multiagent: agent executor is required")
	}
	if options.Workspaces == nil {
		return nil, errors.New("multiagent: run workspace resolver is required")
	}
	now := options.Clock
	if now == nil {
		now = time.Now
	}
	patchBase := options.PatchBase
	if patchBase == nil {
		patchBase = gitx.CurrentSHA
	}
	return &AgentRoleRunner{
		profiles:              options.Profiles,
		executor:              options.Executor,
		workspaces:            options.Workspaces,
		approvals:             options.Approvals,
		validation:            options.Validation,
		proposals:             options.Proposals,
		patchBase:             patchBase,
		sandboxApprovalBridge: options.SandboxApprovalBridge,
		promptEditor:          options.PromptEditor,
		now:                   now,
	}, nil
}

// RunRole resolves the configured Prism agent, executes bounded local work,
// strictly decodes its role output, applies governance results, and returns a
// typed supervisor result.
// ResolveExecutionProposals exposes the adapter's durable proposal lookup so
// the recovery boundary can reconcile an uncertain mutation against the
// approval store without a model call (Batch 12 §1).
func (r *AgentRoleRunner) ResolveExecutionProposals(ctx context.Context, query ProposalQuery) ([]ProposalReference, error) {
	if r.proposals == nil {
		return nil, nil
	}
	return r.proposals.ResolveProposals(ctx, query)
}

func (r *AgentRoleRunner) RunRole(
	ctx context.Context,
	request RoleRunRequest,
) (RoleRunResult, error) {
	if err := ctx.Err(); err != nil {
		return RoleRunResult{}, err
	}

	profile, err := r.profiles.ResolveAgent(request.RoleConfig.AgentRef)
	if err != nil {
		return RoleRunResult{}, fmt.Errorf("resolve agent profile %q: %w", request.RoleConfig.AgentRef, err)
	}
	if err := requireCapabilities(profile, request.RoleConfig.Capabilities); err != nil {
		return RoleRunResult{}, err
	}
	workspace, err := r.workspaces.ResolveWorkspace(ctx, request.Run.RunID)
	if err != nil {
		return RoleRunResult{}, fmt.Errorf("resolve run workspace: %w", err)
	}
	if strings.TrimSpace(workspace.ID) == "" || strings.TrimSpace(workspace.Path) == "" {
		return RoleRunResult{}, errors.New("multiagent: run workspace requires id and path")
	}
	if expected := strings.TrimSpace(request.Run.WorkspaceID); expected != "" && workspace.ID != expected {
		return RoleRunResult{}, &GovernanceError{
			Kind: "workspace",
			Reason: fmt.Sprintf(
				"resolved workspace %q does not match persisted workspace %q",
				workspace.ID, expected,
			),
		}
	}
	if basis := request.TrustedTreeBasis; basis != nil {
		if request.Run.CurrentRole != RoleDeveloper || basis.RunID != request.Run.RunID || basis.WorkspaceID != workspace.ID ||
			basis.ExecutionKey == "" || basis.Role != string(RoleDeveloper) || r.proposals == nil {
			return RoleRunResult{}, &GovernanceError{Kind: "proposal", Reason: "trusted patch basis does not match this developer visit"}
		}
		resolver, ok := r.proposals.(TrustedTreeBasisResolver)
		if !ok {
			return RoleRunResult{}, &GovernanceError{Kind: "proposal", Reason: "trusted patch basis resolver is unavailable"}
		}
		if err := resolver.ValidateTrustedTreeBasis(ctx, *basis, workspace); err != nil {
			return RoleRunResult{}, &GovernanceError{Kind: "proposal", Reason: "trusted patch basis could not be verified"}
		}
	}

	approvalStatus, err := r.checkApproval(ctx, request, profile)
	if err != nil {
		return RoleRunResult{}, err
	}

	proposalTool := "apply_patch_proposal"
	if request.Run.CurrentRole == RoleDeveloper && r.sandboxApprovalBridge {
		proposalTool = "sandbox_propose_artifact"
	}
	prompt, err := buildRolePromptForProposalTool(request, proposalTool)
	if err != nil {
		return RoleRunResult{}, err
	}
	if r.promptEditor != nil {
		prompt = r.promptEditor(request, prompt)
	}
	finalResponseContract, err := roleSchemaInstructionForRequest(request)
	if err != nil {
		return RoleRunResult{}, err
	}
	startedAt := r.now().UTC()
	executionContext := ctx
	cancelExecution := func() {}
	if request.RoleConfig.TimeBudget != UnlimitedDuration {
		executionContext, cancelExecution = context.WithTimeout(ctx, request.RoleConfig.TimeBudget)
	}
	defer cancelExecution()
	executionRequest := AgentExecutionRequest{
		RunID:                 request.Run.RunID,
		WorkflowID:            request.Run.WorkflowID,
		TaskID:                request.Run.Task.ID,
		ExecutionKey:          request.Run.ExecutionKey,
		Role:                  request.Run.CurrentRole,
		Visit:                 request.Run.Visit,
		Profile:               profile,
		Prompt:                prompt,
		Workspace:             workspace,
		TrustedTreeBasis:      cloneTrustedTreeBasis(request.TrustedTreeBasis),
		AllowedTools:          append([]string(nil), request.RoleConfig.AllowedTools...),
		RequiredCapabilities:  append([]string(nil), request.RoleConfig.Capabilities...),
		FinalResponseContract: finalResponseContract,
		MaxIterations:         request.RoleConfig.MaxLocalIterations,
		MaxTokens:             request.RoleConfig.TokenBudget,
		Deadline:              deadline(startedAt, request.RoleConfig.TimeBudget),
		RetryHandle:           request.RetryHandle,
		ToolEventSink:         request.ToolEventSink,
	}
	if request.Run.CurrentRole == RoleDeveloper && r.proposals != nil {
		if proposalTool == "apply_patch_proposal" {
			baseSHA, baseErr := r.patchBase(ctx, workspace.Path)
			if baseErr != nil {
				return RoleRunResult{}, &GovernanceError{Kind: "proposal", Reason: "resolve trusted patch base: " + baseErr.Error()}
			}
			executionRequest.Prompt += fmt.Sprintf("\n\nTRUSTED PATCH BASE: Use this exact base_sha in apply_patch_proposal: %s", baseSHA)
		} else {
			executionRequest.Prompt += "\n\nSANDBOX PROPOSAL: Request sandbox_propose_artifact with an empty input object. Do not supply a host path, artifact path, patch, or base_sha; the host derives the bounded patch from this execution's active sandbox session."
		}
		executionRequest.AllowedTools = governedDeveloperTools(executionRequest.AllowedTools, proposalTool)
		executionRequest.FinalizationPrerequisiteTool = proposalTool
	}
	execution, err := r.executor.ExecuteAgent(executionContext, executionRequest)
	if err != nil {
		iterations := execution.LocalIterations
		if iterations <= 0 {
			iterations = 1
		}
		return RoleRunResult{TokenUsage: execution.Usage, LocalIterations: iterations,
			FailureClass: execution.FailureClass, FailureCode: execution.FailureCode, FailureOrigin: execution.FailureOrigin,
			Metadata: ExecutionMetadata{ToolCalls: execution.ToolCalls, DeniedToolCalls: execution.DeniedToolCalls, Attempt: request.Run.Visit, StartedAt: startedAt, FinishedAt: r.now().UTC()}}, err
	}
	var proposals []ProposalReference
	correctiveRetries := 0
	if r.proposals != nil {
		proposals, err = r.proposals.ResolveProposals(ctx, ProposalQuery{
			RunID: request.Run.RunID, ExecutionKey: request.Run.ExecutionKey, AgentID: profile.ID,
		})
		if err != nil {
			return RoleRunResult{}, fmt.Errorf("resolve execution proposals: %w", err)
		}
	}
	if request.Run.CurrentRole == RoleDeveloper && r.proposals != nil && len(proposals) == 0 {
		// A mutation-bearing developer may not complete with prose/structured
		// output alone. Give the provider one bounded correction opportunity to
		// create the proposal through the authorized tool boundary. The second
		// turn receives the first turn's output and shares its deadline; its
		// iteration and token ceilings are the remaining role budget.
		if err := executionContext.Err(); err != nil {
			return RoleRunResult{}, fmt.Errorf("proposal corrective turn: %w", err)
		}
		remainingIterations, ok := remainingLimit(request.RoleConfig.MaxLocalIterations, execution.LocalIterations)
		if !ok {
			return RoleRunResult{}, &GovernanceError{Kind: "proposal", Reason: "developer exhausted local iteration budget without persisting a mutation proposal"}
		}
		if remainingIterations != Unlimited && remainingIterations < 2 {
			return RoleRunResult{}, &GovernanceError{Kind: "proposal", Reason: "developer lacks the two remaining iterations required for proposal tool result and final role JSON"}
		}
		remainingTokens, ok := remainingLimit(request.RoleConfig.TokenBudget, execution.Usage.TotalTokens)
		if !ok {
			return RoleRunResult{}, &GovernanceError{Kind: "proposal", Reason: "developer exhausted token budget without persisting a mutation proposal"}
		}
		executionRequest.MaxIterations = remainingIterations
		executionRequest.MaxTokens = remainingTokens
		correction := "Your NEXT response must be ONLY one JSON tool_request for apply_patch_proposal containing the complete unified diff and exact base_sha."
		if proposalTool == "sandbox_propose_artifact" {
			correction = "Your NEXT response must be ONLY one JSON tool_request for sandbox_propose_artifact with an empty input object. Do not include a host path, artifact path, patch, or base_sha."
		}
		executionRequest.Prompt += fmt.Sprintf("\n\nCORRECTION: Your previous response did not persist a mutation proposal. Previous output follows:\n%s\n\n%s Do not include the developer role JSON in that response. After the tool result, return ONLY the required developer role JSON. This is your only corrective turn.", execution.Output, correction)
		correctiveRetries = 1
		corrected, correctErr := r.executor.ExecuteAgent(executionContext, executionRequest)
		if correctErr != nil {
			return RoleRunResult{}, fmt.Errorf("proposal corrective turn: %w", correctErr)
		}
		execution.Usage.PromptTokens += corrected.Usage.PromptTokens
		execution.Usage.CompletionTokens += corrected.Usage.CompletionTokens
		execution.Usage.TotalTokens += corrected.Usage.TotalTokens
		execution.Usage.EstimatedCostUsd += corrected.Usage.EstimatedCostUsd
		execution.LocalIterations += corrected.LocalIterations
		execution.ToolCalls += corrected.ToolCalls
		execution.DeniedToolCalls += corrected.DeniedToolCalls
		execution.Output = corrected.Output
		execution.Artifacts = append(execution.Artifacts, corrected.Artifacts...)
		proposals, err = r.proposals.ResolveProposals(ctx, ProposalQuery{
			RunID: request.Run.RunID, ExecutionKey: request.Run.ExecutionKey, AgentID: profile.ID,
		})
		if err != nil {
			return RoleRunResult{}, fmt.Errorf("resolve corrected execution proposals: %w", err)
		}
		if len(proposals) == 0 {
			return RoleRunResult{}, &GovernanceError{Kind: "proposal", Reason: "developer completed without persisting a mutation proposal after one corrective turn"}
		}
	}

	var decoded decodedRoleOutput
	if request.Run.CurrentRole == RoleDeveloper && len(proposals) > 0 {
		decoded, err = decodeDeveloperOutputForProposals(execution.Output, proposals)
	} else {
		decoded, err = decodeRoleOutputForRequest(request, execution.Output)
	}
	if err != nil {
		return RoleRunResult{}, err
	}
	if decoded.FanOut != nil && (!request.FanOutAvailable || request.Run.CurrentRole != RolePlanner) {
		return RoleRunResult{}, &StructuredOutputError{Role: request.Run.CurrentRole, Cause: errors.New("fan-out is unavailable for this role visit")}
	}
	finishedAt := r.now().UTC()
	validationStatus := "not_required"
	// A developer proposal has not changed the workspace yet. Validation must
	// run after the durable approval/application transition, never against the
	// pre-change worktree.
	deferValidation := request.Run.CurrentRole == RoleDeveloper && len(proposals) > 0 && len(request.RoleConfig.ValidationProfiles) > 0
	if deferValidation {
		if r.validation == nil {
			return RoleRunResult{}, &GovernanceError{Kind: "validation", Reason: "mutation-bearing developer requires workspace-aware post-apply validation"}
		}
		if _, ok := r.validation.(WorkspaceValidationRunner); !ok {
			return RoleRunResult{}, &GovernanceError{Kind: "validation", Reason: "mutation-bearing developer requires a workspace-aware validation runner"}
		}
	}
	if !deferValidation {
		validationResults, status, validationErr := r.runValidations(ctx, request)
		if validationErr != nil {
			return RoleRunResult{}, validationErr
		}
		validationStatus = status
		if decoded.Handoff != nil {
			decoded.Handoff.ValidationResults = append([]validation.Result(nil), validationResults...)
		}
		if validationStatus == "failed" && request.Run.CurrentRole == RoleTester {
			decoded.Outcome = OutcomeTestsFailed
			if decoded.Handoff == nil {
				return RoleRunResult{}, &StructuredOutputError{Role: RoleTester, Cause: errors.New("validation failure requires a tester handoff")}
			}
			decoded.Handoff.Reason = "allowlisted validation failed"
		}
	} else {
		validationStatus = "deferred_until_applied"
	}
	if decoded.Handoff != nil {
		decoded.Handoff.Artifacts = mergeArtifacts(decoded.Handoff.Artifacts, execution.Artifacts)
	}

	localIterations := execution.LocalIterations
	if localIterations <= 0 {
		localIterations = 1
	}
	return RoleRunResult{
		Outcome:         decoded.Outcome,
		OutgoingHandoff: decoded.Handoff,
		TokenUsage:      execution.Usage,
		LocalIterations: localIterations,
		Retries:         correctiveRetries,
		Metadata: ExecutionMetadata{
			AgentRef:         profile.ID,
			Provider:         profile.Provider,
			Model:            profile.Model,
			WorkspaceID:      workspace.ID,
			ToolCalls:        execution.ToolCalls,
			DeniedToolCalls:  execution.DeniedToolCalls,
			ValidationStatus: validationStatus,
			ApprovalStatus:   string(approvalStatus),
			Attempt:          request.Run.Visit,
			StartedAt:        startedAt,
			FinishedAt:       finishedAt,
		},
		Proposals: proposals,
		FanOut:    cloneFanOutPlan(decoded.FanOut),
	}, nil
}

func governedDeveloperTools(configured []string, proposalTool string) []string {
	allowed := map[string]bool{
		"echo": true, "list_dir": true, "read_file": true, "read_project": true,
		"search_files": true, "project_overview": true, "git_status": true,
		"git_log": true, "git_diff": true, "git_branch_list": true,
		"write_file_dry_run": true, "web_search": true, "memory_search": true,
		"use_skill": true, "apply_patch_proposal": true, "sandbox_propose_artifact": true,
	}
	out := make([]string, 0, len(configured)+1)
	seenProposalTool := false
	for _, name := range configured {
		if !allowed[name] {
			continue
		}
		if (name == "apply_patch_proposal" || name == "sandbox_propose_artifact") && name != proposalTool {
			continue
		}
		if name == proposalTool {
			seenProposalTool = true
		}
		out = append(out, name)
	}
	if !seenProposalTool {
		out = append(out, proposalTool)
	}
	return out
}

// ValidateApprovedRole validates a saved developer result after its exact
// approved proposal is applied. It is intentionally separate from RunRole so
// the durable runtime can checkpoint the pre-apply result before pausing.
func (r *AgentRoleRunner) ValidateApprovedRole(ctx context.Context, request RoleRunRequest, result RoleRunResult) (RoleRunResult, error) {
	if request.Run.CurrentRole != RoleDeveloper || len(result.Proposals) == 0 || len(request.RoleConfig.ValidationProfiles) == 0 {
		return result, nil
	}
	validationResults, validationStatus, err := r.runValidations(ctx, request)
	if result.OutgoingHandoff != nil {
		result.OutgoingHandoff.ValidationResults = append([]validation.Result(nil), validationResults...)
	}
	result.Metadata.ValidationStatus = validationStatus
	if err != nil {
		return result, err
	}
	return result, nil
}

// Reflect runs the dedicated reflector role through the same profile,
// workspace, approval, timeout, and bounded executor seams as normal roles.
func (r *AgentRoleRunner) Reflect(ctx context.Context, request ReflectionRequest) (ReflectionResult, error) {
	if err := ctx.Err(); err != nil {
		return ReflectionResult{}, err
	}
	profile, err := r.profiles.ResolveAgent(request.RoleConfig.AgentRef)
	if err != nil {
		return ReflectionResult{}, fmt.Errorf("resolve reflection agent profile %q: %w", request.RoleConfig.AgentRef, err)
	}
	if err := requireCapabilities(profile, request.RoleConfig.Capabilities); err != nil {
		return ReflectionResult{}, err
	}
	workspace, err := r.workspaces.ResolveWorkspace(ctx, request.Run.RunID)
	if err != nil {
		return ReflectionResult{}, fmt.Errorf("resolve reflection workspace: %w", err)
	}
	if strings.TrimSpace(workspace.ID) == "" || strings.TrimSpace(workspace.Path) == "" {
		return ReflectionResult{}, errors.New("multiagent: reflection workspace requires id and path")
	}
	roleRequest := RoleRunRequest{Run: request.Run, RoleConfig: request.RoleConfig}
	roleRequest.Run.CurrentRole = RoleReflector
	if _, err := r.checkApproval(ctx, roleRequest, profile); err != nil {
		return ReflectionResult{}, err
	}
	prompt, err := BuildReflectionPrompt(request)
	if err != nil {
		return ReflectionResult{}, err
	}
	startedAt := r.now().UTC()
	executionContext := ctx
	cancelExecution := func() {}
	if request.RoleConfig.TimeBudget != UnlimitedDuration {
		executionContext, cancelExecution = context.WithTimeout(ctx, request.RoleConfig.TimeBudget)
	}
	defer cancelExecution()
	execution, err := r.executor.ExecuteAgent(executionContext, AgentExecutionRequest{
		RunID: request.Run.RunID, WorkflowID: request.Run.WorkflowID, TaskID: request.Run.Task.ID, ExecutionKey: request.Run.ExecutionKey,
		Role: RoleReflector, Visit: request.Run.Visit, Profile: profile, Prompt: prompt,
		Workspace: workspace, AllowedTools: append([]string(nil), request.RoleConfig.AllowedTools...),
		RequiredCapabilities: append([]string(nil), request.RoleConfig.Capabilities...),
		MaxIterations:        request.RoleConfig.MaxLocalIterations, MaxTokens: request.RoleConfig.TokenBudget,
		Deadline: deadline(startedAt, request.RoleConfig.TimeBudget),
	})
	if err != nil {
		return ReflectionResult{}, err
	}
	if _, _, err := r.runValidations(ctx, roleRequest); err != nil {
		return ReflectionResult{}, err
	}
	return decodeReflectionOutput(execution.Output)
}

// BuildRolePrompt renders only the current task, limited run accounting,
// incoming structured handoff, and the role's strict JSON contract.
func BuildRolePrompt(request RoleRunRequest) (string, error) {
	return buildRolePromptForProposalTool(request, "apply_patch_proposal")
}

// nativeEditLaneEnabled mirrors the executor's env gate (the lane is enabled
// per deployment, not per-request): when on, prompt instructions must teach
// the structured intent form, not the unified-diff form.
func nativeEditLaneEnabled() bool {
	value, ok := os.LookupEnv("PRIZM_SUBAGENT_NATIVE_EDIT")
	return ok && value == "1"
}

func buildRolePromptForProposalTool(request RoleRunRequest, proposalTool string) (string, error) {
	handoffJSON := "null"
	if request.Run.IncomingHandoff != nil {
		data, err := json.Marshal(request.Run.IncomingHandoff)
		if err != nil {
			return "", fmt.Errorf("marshal incoming handoff: %w", err)
		}
		handoffJSON = string(data)
	}
	reflectionJSON := "null"
	if request.Run.LatestReflection != nil {
		data, err := json.Marshal(request.Run.LatestReflection)
		if err != nil {
			return "", fmt.Errorf("marshal latest reflection: %w", err)
		}
		reflectionJSON = string(data)
	}
	schema, err := roleSchemaInstructionForRequest(request)
	if err != nil {
		return "", err
	}

	taskPrompt := request.Run.Task.Description
	if request.ParentTask != nil {
		taskPrompt = fmt.Sprintf("ORIGINAL TASK REQUIREMENTS (apply to this delegated lane):\n%s\nLANE TASK: %s", request.ParentTask.Description, taskPrompt)
	}
	prompt := fmt.Sprintf(
		"ROLE: %s\nTASK ID: %s\nTASK: %s\nVISIT: %d\nTRANSITIONS USED: %d\n"+
			"INCOMING HANDOFF JSON: %s\nLATEST REFLECTION JSON: %s\n\n%s\n"+
			"Return exactly one JSON object. Do not wrap it in Markdown and do not add prose.",
		request.Run.CurrentRole,
		request.Run.Task.ID,
		taskPrompt,
		request.Run.Visit,
		request.Run.TransitionCount,
		handoffJSON,
		reflectionJSON,
		schema,
	)
	if request.Run.CurrentRole == RoleDeveloper {
		if proposalTool == "sandbox_propose_artifact" {
			prompt += "\n\nDEVELOPER TOOL PROTOCOL: Before returning the developer role-schema JSON, emit exactly one separate JSON tool_request for sandbox_propose_artifact with an empty input object. Do not include a host path, artifact path, patch, or base_sha. Do not combine the tool request with the role-schema JSON. After Prizm returns the tool result, return only the developer role-schema JSON."
		} else if nativeEditLaneEnabled() {
			// Native-edit lane (Batch 11/12): the authorized input form is the
			// structured edit intent — the unified-diff instruction actively
			// fought the intent lane (models merged protocols; Run 4 preflight
			// repro). The executor (subagent_worker execFn) validates the
			// same intent envelope downstream; authorization stays there.
			prompt += "\n\nDEVELOPER TOOL PROTOCOL: Before returning the developer role-schema JSON, emit exactly one separate JSON tool_request for apply_patch_proposal whose input is EXACTLY {\"path\": <target file>, \"edits\": [{\"find\": <exact current text from the provided source>, \"replace\": <new text>}]}. Do NOT send a unified diff, patch, or base_sha. Do not combine the tool request with the role-schema JSON. After Prizm returns the tool result, return only the developer role-schema JSON."
		} else {
			prompt += "\n\nDEVELOPER TOOL PROTOCOL: Before returning the developer role-schema JSON, emit exactly one separate JSON tool_request for apply_patch_proposal. Its input must contain the complete unified diff in patch and the exact observed git HEAD in base_sha. Do not combine the tool request with the role-schema JSON. After Prizm returns the tool result, return only the developer role-schema JSON."
		}
	}
	if request.ResourceExtensionEnabled {
		prompt += fmt.Sprintf("\n\nRESOURCE NEGOTIATION: The host-fixed transition allowance is %d. Your current role consumes one unit. If this is the last allowed role and more work is needed, you may include `handoff.resource_extension_request` with a short `reason`. This requests only an owner decision; it does not change the allowance, authorize the next role, or grant tools. Omit it when no extension is needed.", request.ResourceTransitionsAllowance)
	}
	if feedback := boundedRecoveryFeedback(request.RecoveryFeedback); feedback != "" {
		prompt += "\n\nRECOVERY CORRECTION: " + feedback
	}
	return prompt, nil
}

const (
	maxRecoveryFeedbackBytes      = 512
	recoveryFeedbackTruncationTag = " [truncated]"
)

// boundedRecoveryFeedback preserves valid feedback up to the prompt budget.
// Schema corrections put their field and allowed values first; UTF-8-safe
// prefix truncation keeps that actionable detail when it fits and marks the
// omission explicitly instead of dropping the correction.
func boundedRecoveryFeedback(feedback string) string {
	feedback = strings.TrimSpace(strings.ToValidUTF8(feedback, "�"))
	if len(feedback) <= maxRecoveryFeedbackBytes {
		return feedback
	}
	maxPrefixBytes := maxRecoveryFeedbackBytes - len(recoveryFeedbackTruncationTag)
	prefixEnd := maxPrefixBytes
	for prefixEnd > 0 && !utf8.ValidString(feedback[:prefixEnd]) {
		prefixEnd--
	}
	prefix := strings.TrimRightFunc(feedback[:prefixEnd], unicode.IsSpace)
	return prefix + recoveryFeedbackTruncationTag
}

func BuildReflectionPrompt(request ReflectionRequest) (string, error) {
	input, err := json.Marshal(request.Input)
	if err != nil {
		return "", fmt.Errorf("marshal reflection input: %w", err)
	}
	schema, err := roleSchemaInstruction(RoleReflector)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("ROLE: reflector\nTASK ID: %s\nTASK: %s\nREFLECTION INPUT JSON: %s\n\n%s\nReturn exactly one JSON object. Do not wrap it in Markdown and do not add prose.", request.Run.Task.ID, request.Run.Task.Description, input, schema), nil
}

func (r *AgentRoleRunner) checkApproval(
	ctx context.Context,
	request RoleRunRequest,
	profile AgentProfile,
) (ApprovalStatus, error) {
	if !request.RoleConfig.Approval.Required {
		return ApprovalNotRequired, nil
	}
	check := ApprovalCheck{
		RunID:     request.Run.RunID,
		Role:      request.Run.CurrentRole,
		AgentID:   profile.ID,
		Approvers: append([]Role(nil), request.RoleConfig.Approval.Approvers...),
		Visit:     request.Run.Visit,
	}
	if r.approvals == nil {
		return ApprovalPending, &ApprovalRequiredError{Check: check, Status: ApprovalPending}
	}
	status, err := r.approvals.CheckApproval(ctx, check)
	if err != nil {
		return status, fmt.Errorf("check approval: %w", err)
	}
	switch status {
	case ApprovalApproved:
		return status, nil
	case ApprovalPending, ApprovalDenied:
		return status, &ApprovalRequiredError{Check: check, Status: status}
	default:
		return status, &GovernanceError{Kind: "approval", Reason: "unknown approval status"}
	}
}

func (r *AgentRoleRunner) runValidations(
	ctx context.Context, request RoleRunRequest,
) ([]validation.Result, string, error) {
	if len(request.RoleConfig.ValidationProfiles) == 0 {
		return nil, "not_required", nil
	}
	if r.validation == nil {
		return nil, "unavailable", &GovernanceError{
			Kind:   "validation",
			Reason: "validation profiles configured but no validation runner is available",
		}
	}
	results := make([]validation.Result, 0, len(request.RoleConfig.ValidationProfiles))
	status := "passed"
	for _, profile := range request.RoleConfig.ValidationProfiles {
		r.emitValidationEvent(event.EventValidationStarted, request, profile, "started", "")
		var result *validation.Result
		var err error
		if workspaceRunner, ok := r.validation.(WorkspaceValidationRunner); ok {
			workspace, resolveErr := r.workspaces.ResolveWorkspace(ctx, request.Run.RunID)
			if resolveErr != nil {
				return results, "failed", fmt.Errorf("resolve validation workspace: %w", resolveErr)
			}
			result, err = workspaceRunner.RunValidationInWorkspace(ctx, profile, request.Run.RunID, workspace)
		} else {
			result, err = r.validation.RunValidation(ctx, profile, request.Run.RunID)
		}
		if result != nil {
			results = append(results, *result)
			if result.Status != "passed" {
				status = "failed"
			}
		}
		if err != nil && request.Run.CurrentRole != RoleTester {
			r.emitValidationEvent(event.EventValidationFailed, request, profile, "failed", err.Error())
			return results, "failed", fmt.Errorf("validation profile %q: %w", profile, err)
		}
		if err != nil {
			status = "failed"
			r.emitValidationEvent(event.EventValidationFailed, request, profile, "failed", err.Error())
		} else if result != nil && result.Status != "passed" {
			r.emitValidationEvent(event.EventValidationFailed, request, profile, result.Status, "validation result did not pass")
		} else {
			r.emitValidationEvent(event.EventValidationCompleted, request, profile, "passed", "")
		}
	}
	if status == "failed" && request.Run.CurrentRole != RoleTester {
		return results, status, &GovernanceError{
			Kind:   "validation",
			Reason: "allowlisted validation failed",
		}
	}
	return results, status, nil
}

func (r *AgentRoleRunner) emitValidationEvent(typ string, request RoleRunRequest, profile, status, message string) {
	if r.events == nil {
		return
	}
	payload := map[string]any{"run_id": request.Run.RunID, "workflow_id": request.Run.WorkflowID,
		"role": request.Run.CurrentRole, "profile": profile, "status": status}
	if message != "" {
		payload["error"] = message
	}
	r.events.Emit(event.NewEvent(typ, "prizm-multi-agent-validation", payload).WithCorrelationID(request.Run.RunID))
}

func requireCapabilities(profile AgentProfile, required []string) error {
	available := make(map[string]struct{}, len(profile.Capabilities))
	for _, capability := range profile.Capabilities {
		available[capability] = struct{}{}
	}
	for _, capability := range required {
		if _, ok := available[capability]; !ok {
			return &GovernanceError{
				Kind:   "capability",
				Reason: fmt.Sprintf("agent %q lacks required capability %q", profile.ID, capability),
			}
		}
	}
	return nil
}

func deadline(start time.Time, limit time.Duration) time.Time {
	if limit == UnlimitedDuration {
		return time.Time{}
	}
	return start.Add(limit)
}

// remainingLimit derives the allocation for the one permitted corrective
// provider turn. A correction never expands a configured role budget.
func remainingLimit(limit Limit, used int) (Limit, bool) {
	if limit == Unlimited {
		return Unlimited, true
	}
	remaining := int(limit) - used
	if remaining <= 0 {
		return 0, false
	}
	return Limit(remaining), true
}

func roleSchemaInstruction(role Role) (string, error) {
	switch role {
	case RolePlanner:
		return `JSON schema: {"schema_version":1,"understanding":"...","implementation_plan":["..."],"task_breakdown":["..."],"acceptance_criteria":["..."],"risks":["..."],"assumptions":["..."],"handoff":{"objective":"...","reason":"...","evidence":[{"kind":"file","uri":"path"}],"unresolved_issues":[{"id":"issue-1","summary":"...","blocking":false}],"notes":"..."}}. Every element of implementation_plan, task_breakdown, acceptance_criteria, risks, and assumptions must be a JSON string, never an object or array. Use [] when there is no evidence or unresolved issue.`, nil
	case RoleDeveloper:
		return `JSON schema: {"schema_version":1,"summary":"...","commands_executed":["..."],"known_limitations":["..."],"handoff":{"objective":"...","reason":"...","evidence":[{"kind":"file","uri":"path"}],"unresolved_issues":[{"id":"issue-1","summary":"...","blocking":false}],"notes":"..."}}. After a write proposal, omit changed_artifacts: Prizm derives that field from the persisted proposal. Use [] when there is no evidence or unresolved issue.`, nil
	case RoleTester:
		return `JSON schema: {"schema_version":1,"result":"passed|failed","tests_executed":[{"name":"...","status":"passed|failed|timeout|error","evidence":[{"kind":"validation","uri":"path"}]}],"failure_evidence":[],"reproduction":["..."],"handoff":{"objective":"...","reason":"...","evidence":[{"kind":"validation","uri":"path"}],"unresolved_issues":[{"id":"issue-1","summary":"...","blocking":false}],"notes":"..."}}. You must execute at least one allowed validation and include it in the non-empty tests_executed array. If validation cannot run, report it as an error or timeout; never omit tests_executed. Use [] when there is no evidence or unresolved issue.`, nil
	case RoleReviewer:
		return `JSON schema: {"schema_version":1,"decision":"approved|changes_requested","findings":[{"severity":"info|low|medium|high|critical","summary":"...","evidence":[{"kind":"validation","uri":"path"}]}],"required_corrections":["..."],"evidence":[{"kind":"validation","uri":"path"}],"handoff":{"objective":"...","reason":"...","evidence":[{"kind":"validation","uri":"path"}],"unresolved_issues":[],"notes":"..."}}. Every evidence item must be an object with kind and uri; use [] when there is no evidence. For changes_requested, handoff must be a non-null object or concise string summary. Examples: {"handoff":{"objective":"fix","reason":"finding"}} or {"handoff":"Fix the finding"}. For approved, omit handoff or set it to null.`, nil
	case RoleReflector:
		return `JSON schema: {"schema_version":1,"verdict":"success|partial|failure|uncertain","confidence":0.0,"failure_class":"none|policy|tool|environment|model|verification|unknown","evidence":[],"lesson_candidate":{"summary":"...","content":"...","category":"decision|feedback|project|reference","topics":[]},"replan_requested":false,"replan_reason":"..."}`, nil
	default:
		return "", fmt.Errorf("multiagent: unsupported role %q", role)
	}
}

func roleSchemaInstructionForRequest(request RoleRunRequest) (string, error) {
	if request.Run.CurrentRole == RoleTester && request.RoleConfig.ValidationProfilesExplicit && len(request.RoleConfig.ValidationProfiles) == 0 {
		return `JSON schema: {"schema_version":1,"result":"skipped","tests_executed":[],"failure_evidence":[],"reproduction":[],"handoff":{"objective":"...","reason":"...","evidence":[],"unresolved_issues":[],"notes":"..."}}. Automated validation profiles were explicitly configured as empty. Do not execute or claim tests; return result "skipped" with an empty tests_executed array and explain the skip in the handoff.`, nil
	}
	schema, err := roleSchemaInstruction(request.Run.CurrentRole)
	if err != nil {
		return schema, err
	}
	if request.Run.CurrentRole == RolePlanner && request.FanOutAvailable {
		schema = strings.Replace(schema,
			`"handoff":{"objective":"...","reason":"...","evidence":[{"kind":"file","uri":"path"}],"unresolved_issues":[{"id":"issue-1","summary":"...","blocking":false}],"notes":"..."}}.`,
			`"fan_out":{"tasks":[{"lane":"research","role":"planner","description":"..."},{"lane":"implementation","role":"developer","description":"..."},{"lane":"review","role":"reviewer","description":"..."}]}, optional when three independent lanes are useful; omit for a simple plan. `+
				`"handoff":{"objective":"...","reason":"...","evidence":[{"kind":"file","uri":"path"}],"unresolved_issues":[{"id":"issue-1","summary":"...","blocking":false}],"notes":"..."}}.`, 1)
	}
	switch request.Run.CurrentRole {
	case RoleReviewer:
		schema += ` Prizm derives routing from the compiled graph.`
	case RolePlanner, RoleDeveloper, RoleTester:
		schema += ` Handoff may be this object or a concise descriptive JSON string. Prizm derives routing from the compiled graph.`
	}
	return schema, nil
}

func mergeArtifacts(primary []ArtifactRef, additional []ArtifactRef) []ArtifactRef {
	merged := append([]ArtifactRef(nil), primary...)
	seen := make(map[string]struct{}, len(merged))
	for _, artifact := range merged {
		seen[string(artifact.Kind)+"\x00"+artifact.URI] = struct{}{}
	}
	for _, artifact := range additional {
		key := string(artifact.Kind) + "\x00" + artifact.URI
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		merged = append(merged, artifact)
	}
	return merged
}
