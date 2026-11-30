package multiagent

import (
	"context"
	"fmt"
	"time"

	"github.com/emaharmony/prizm/internal/agent"
	"github.com/emaharmony/prizm/internal/cost"
	"github.com/emaharmony/prizm/internal/gitx"
	"github.com/emaharmony/prizm/internal/validation"
)

// AgentProfile is the execution identity resolved from an existing Prism agent
// registry or configuration source.
type AgentProfile struct {
	ID              string
	Provider        string
	Model           string
	ReasoningEffort string
	Capabilities    []string
}

// AgentProfileResolver resolves RoleConfig.AgentRef without giving the adapter
// access to the orchestration configuration.
type AgentProfileResolver interface {
	ResolveAgent(string) (AgentProfile, error)
}

// AgentRegistry is the narrow part of agent.Registry consumed by the adapter.
type AgentRegistry interface {
	Resolve(string) (*agent.Agent, error)
}

// RegistryProfileResolver adapts Prism's existing agent registry.
type RegistryProfileResolver struct {
	Registry AgentRegistry
}

// ResolveAgent resolves a registered Prism agent into execution metadata.
func (r RegistryProfileResolver) ResolveAgent(ref string) (AgentProfile, error) {
	if r.Registry == nil {
		return AgentProfile{}, fmt.Errorf("multiagent: agent registry is required")
	}
	resolved, err := r.Registry.Resolve(ref)
	if err != nil {
		return AgentProfile{}, err
	}
	capabilities := make([]string, 0, len(resolved.Capabilities))
	for _, capability := range resolved.Capabilities {
		capabilities = append(capabilities, capability.Action)
	}
	return AgentProfile{
		ID:              resolved.Name,
		Provider:        resolved.ProviderName,
		Model:           resolved.Model,
		ReasoningEffort: resolved.ReasoningEffort,
		Capabilities:    capabilities,
	}, nil
}

// Workspace identifies the run-scoped directory shared by all roles.
// Lifecycle ownership remains with the composition layer that acquires it.
type Workspace struct {
	ID   string
	Path string
}

// WorkspaceResolver returns the already-acquired workspace for a run.
type WorkspaceResolver interface {
	ResolveWorkspace(context.Context, string) (Workspace, error)
}

// WorkspaceResolverFunc adapts a function to WorkspaceResolver.
type WorkspaceResolverFunc func(context.Context, string) (Workspace, error)

// ResolveWorkspace implements WorkspaceResolver.
func (f WorkspaceResolverFunc) ResolveWorkspace(ctx context.Context, runID string) (Workspace, error) {
	return f(ctx, runID)
}

// ApprovalStatus is the result of consulting Prism's approval authority.
type ApprovalStatus string

const (
	ApprovalNotRequired ApprovalStatus = "not_required"
	ApprovalPending     ApprovalStatus = "pending"
	ApprovalApproved    ApprovalStatus = "approved"
	ApprovalDenied      ApprovalStatus = "denied"
)

// ApprovalCheck is the workflow-level approval question for one role visit.
type ApprovalCheck struct {
	RunID     string
	Role      Role
	AgentID   string
	Approvers []Role
	Visit     int
}

// ApprovalChecker consults the existing approval authority. It does not create
// or mutate approval records.
type ApprovalChecker interface {
	CheckApproval(context.Context, ApprovalCheck) (ApprovalStatus, error)
}

// ApprovalCheckerFunc adapts a function to ApprovalChecker.
type ApprovalCheckerFunc func(context.Context, ApprovalCheck) (ApprovalStatus, error)

// CheckApproval implements ApprovalChecker.
func (f ApprovalCheckerFunc) CheckApproval(
	ctx context.Context,
	check ApprovalCheck,
) (ApprovalStatus, error) {
	return f(ctx, check)
}

// ValidationRunner invokes an existing allowlisted validation profile.
type ValidationRunner interface {
	RunValidation(context.Context, string, string) (*validation.Result, error)
}

// WorkspaceValidationRunner is the optional project-aware validation seam.
// Implementations run the named allowlisted profile inside the already
// resolved run workspace rather than a process-global project root.
type WorkspaceValidationRunner interface {
	RunValidationInWorkspace(context.Context, string, string, Workspace) (*validation.Result, error)
}

// ProposalReference identifies an exact mutation proposal emitted by one
// bounded agent execution. ApprovalID is kept distinct so future proposal
// stores may issue a separate human-authorization identity.
type ProposalReference struct {
	ProposalID string `json:"proposal_id"`
	ApprovalID string `json:"approval_id"`
	// PatchPlan is host-read from the canonical stored approval. It is never
	// populated from model-authored role output.
	PatchPlan *gitx.PatchPlan `json:"patch_plan,omitempty"`
	// Artifacts are canonical workspace-relative facts derived from the
	// persisted proposal, never from model-reported change claims.
	Artifacts []ArtifactRef `json:"artifacts,omitempty"`
}

// ProposalQuery identifies the role execution whose proposals must be
// attached to the durable graph checkpoint.
type ProposalQuery struct {
	RunID        string
	ExecutionKey string
	AgentID      string
	// Role scopes a recovery lookup by role when the adapter agent id is
	// not durably recorded (Batch 12 §1). Execution key already binds
	// run+role+visit ("<runid>:<role>:<visit>"); recovery callers may set
	// Role INSTEAD of AgentID and the resolver matches on execution key
	// plus the correlation record's role scope.
	Role Role
}

// ProposalResolver reads proposal records created by an agent execution.
// It does not grant approval or apply mutations.
type ProposalResolver interface {
	ResolveProposals(context.Context, ProposalQuery) ([]ProposalReference, error)
}

// TrustedTreeBasisResolver verifies a host-derived predecessor receipt against
// the canonical approval store and the currently resolved run workspace.
type TrustedTreeBasisResolver interface {
	ValidateTrustedTreeBasis(context.Context, gitx.TrustedTreeBasis, Workspace) error
}

// ProposalResolverFunc adapts a function to ProposalResolver.
type ProposalResolverFunc func(context.Context, ProposalQuery) ([]ProposalReference, error)

func (f ProposalResolverFunc) ResolveProposals(ctx context.Context, query ProposalQuery) ([]ProposalReference, error) {
	return f(ctx, query)
}

// ValidationRunnerFunc adapts validation.Executor.Run to ValidationRunner.
type ValidationRunnerFunc func(context.Context, string, string) (*validation.Result, error)

// RunValidation implements ValidationRunner.
func (f ValidationRunnerFunc) RunValidation(
	ctx context.Context,
	profile string,
	correlationID string,
) (*validation.Result, error) {
	return f(ctx, profile, correlationID)
}

// AgentExecutionRequest is the narrow request sent to Prism's real bounded
// agent execution seam.
type AgentExecutionRequest struct {
	RunID                        string
	WorkflowID                   string
	TaskID                       string
	ExecutionKey                 string
	Role                         Role
	Visit                        int
	Profile                      AgentProfile
	Prompt                       string
	Workspace                    Workspace
	TrustedTreeBasis             *gitx.TrustedTreeBasis `json:"trusted_tree_basis,omitempty"`
	AllowedTools                 []string
	RequiredCapabilities         []string
	FinalizationPrerequisiteTool string
	FinalResponseContract        string
	ExploreReplyMaxTokens        int
	PrerequisiteReplyMaxTokens   int
	FinalReplyMaxTokens          int
	MaxIterations                Limit
	MaxTokens                    Limit
	Deadline                     time.Time
	RetryHandle                  RoleVisitRetryHandle `json:"-"`
	ToolEventSink                ToolEventSink        `json:"-"`
}

// AgentExecutionResult is the transport-neutral result returned by the real
// agent execution seam.
type AgentExecutionResult struct {
	Output          string
	Artifacts       []ArtifactRef
	Usage           cost.TokenUsage
	LocalIterations int
	ToolCalls       int
	DeniedToolCalls int
	FailureClass    string
	FailureCode     string
	FailureOrigin   FailureOrigin
}

// AgentExecutor runs one configured Prism agent. Production uses the existing
// bounded sub-agent TaskRunner; tests use controlled fakes.
type AgentExecutor interface {
	ExecuteAgent(context.Context, AgentExecutionRequest) (AgentExecutionResult, error)
}

// GovernanceError identifies a fail-closed governance decision made below the
// adapter, such as a policy denial or tool-scope rejection.
type GovernanceError struct {
	Kind   string
	Reason string
}

func (e *GovernanceError) Error() string {
	return fmt.Sprintf("multiagent: governance %s: %s", e.Kind, e.Reason)
}

// ApprovalRequiredError reports that a role cannot complete until the existing
// approval authority records a decision.
type ApprovalRequiredError struct {
	Check  ApprovalCheck
	Status ApprovalStatus
}

func (e *ApprovalRequiredError) Error() string {
	return fmt.Sprintf(
		"multiagent: approval for role %q visit %d is %s",
		e.Check.Role,
		e.Check.Visit,
		e.Status,
	)
}

// StructuredOutputError reports a malformed or semantically invalid role
// result. The adapter never guesses a successful outcome.
type StructuredOutputError struct {
	Role  Role
	Cause error
}

// SchemaCorrectionError marks a recoverable structured-output failure. Code
// is deliberately a stable allowlisted identifier, never provider content.
type SchemaCorrectionError struct {
	Role          Role
	Code          string
	Fields        []string
	AllowedValues []string
	Feedback      string
	Cause         error
}

func (e *SchemaCorrectionError) Error() string {
	return "multiagent: structured output needs correction"
}
func (e *SchemaCorrectionError) Unwrap() error { return e.Cause }

func (e *StructuredOutputError) Error() string {
	return fmt.Sprintf("multiagent: invalid structured output for role %q: %v", e.Role, e.Cause)
}

// Unwrap exposes the decoding or validation error.
func (e *StructuredOutputError) Unwrap() error {
	return e.Cause
}
