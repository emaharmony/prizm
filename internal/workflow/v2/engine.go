// Package v2 implements the Natural Gates Workflow System.
// Each phase has a natural gate — a real condition that must be met before
// the phase exits, not just an iteration count. The system tracks assumptions
// and confidence as first-class state, supports multi-agent delegation through
// NATS, and has real feedback checkpoints that pause work until approval.
package v2

import (
	"context"
	"fmt"
	"log"
	"time"
)

// Engine is the core Natural Gates workflow engine.
// It runs a phase graph with cyclic transitions (e.g., FEEDBACK_POST → EXECUTION for fixes),
// stateful gates, external event waiting, and multi-agent delegation.
type Engine struct {
	phases        []Phase
	phaseMap      map[string]int
	gates         map[string]Gate
	state         *WorkflowState
	eventEmitter  EventEmitter
	delegation    *DelegationManager
	config        *WorkflowConfig
	externalEvent chan ExternalEvent     // events from Discord/NATS during feedback gates
	verify        VerificationFunc       // optional objective build/test runner (see driver.go)
	publishTask   func(TaskPacket) error // optional publisher for delegated task packets
	rollback      RollbackFunc           // optional V57 rollback runner (see SetRollbackRunner)
	configErr     error                  // invalid safety-critical config rejected before execution

	// budgetClock tracks active (non-paused) wall-clock time so feedback-gate
	// waits do not consume the max_total_time budget. Set by Drive.
	budgetClock *budgetClock
}

// RollbackFunc discards a failing run's work (e.g. git reset --hard to the
// run's start SHA). reason describes why the rollback fired.
type RollbackFunc func(ctx context.Context, reason string) error

// SetTaskPublisher wires the transport used to dispatch delegated task packets
// (e.g. a NATS publish). When nil, delegation still records state and marks the
// task in_progress but no packet is sent — keeping the engine usable in tests.
func (e *Engine) SetTaskPublisher(fn func(TaskPacket) error) { e.publishTask = fn }

// SetRollbackRunner wires the V57 auto-rollback action. It only fires when
// GlobalConfig.AutoRollback is true AND the run ends in a failing state; when
// nil, rollback is skipped even if configured — keeping the engine usable in
// tests and callers that cannot roll back.
func (e *Engine) SetRollbackRunner(fn RollbackFunc) { e.rollback = fn }

// SetVerificationRunner wires an objective build/test runner into the engine.
// When set, phases that declare a verification profile have it run automatically
// before they complete (see PhaseConfig.Verification and runVerification). When
// nil, verification is skipped — keeping the engine usable in tests and for
// projects that have not configured a validation profile.
func (e *Engine) SetVerificationRunner(fn VerificationFunc) { e.verify = fn }

// Phase is the core abstraction. Each phase encapsulates its own gate logic,
// tool permissions, and interaction patterns.
type Phase interface {
	Name() string
	Description() string
	Enter(ctx context.Context, state *WorkflowState) error
	RunIteration(ctx context.Context, state *WorkflowState, llmResponse string) (PhaseAction, error)
	CheckGate(state *WorkflowState) GateResult
	Exit(ctx context.Context, state *WorkflowState) error
	AllowedTools() []string
	MaxIterations() int
}

// PhaseAction is what the engine should do after processing an LLM response.
type PhaseAction struct {
	Type         PhaseActionType
	ToolRequest  *ToolRequest
	FinalContent string
	Continue     bool
}

type PhaseActionType int

const (
	ActionContinue PhaseActionType = iota
	ActionToolCall
	ActionFinal
	ActionPhaseComplete
	ActionWaitExternal
)

// Gate is the enforcement mechanism. Gates are pluggable.
type Gate interface {
	Name() string
	Evaluate(state *WorkflowState) GateResult
}

// GateResult is the output of a gate evaluation.
type GateResult struct {
	Passed  bool
	Score   float64
	Reason  string
	Missing []string
}

// EventEmitter handles event emission for observability.
type EventEmitter interface {
	Emit(eventType string, payload map[string]any)
}

// ExternalEvent is an event from Discord or NATS during feedback gates.
type ExternalEvent struct {
	Type          string // approval, review, task_accepted, task_progress, task_complete, agent_status
	CorrelationID string
	Source        string // "discord", "nats"
	Data          map[string]any
	Acknowledge   func() error `json:"-"`
}

// NewEngineWithState creates an engine with an existing workflow state (for resumption).
func NewEngineWithState(config *WorkflowConfig, state *WorkflowState, emitter EventEmitter, delegation *DelegationManager) *Engine {
	e := NewEngine(config, emitter, delegation)
	e.state = state
	if e.state != nil {
		e.state.ApplyBudgetConfig(config)
	}
	// Set the current phase index based on the state's current phase
	for i, phase := range e.phases {
		if phase.Name() == state.CurrentPhase() {
			e.state.CurrentPhaseIdx = i
			break
		}
	}
	return e
}

// NewEngine creates a new Natural Gates workflow engine.
func NewEngine(config *WorkflowConfig, emitter EventEmitter, delegation *DelegationManager) *Engine {
	// Validate before normalization. Invalid negative values must not become the
	// unlimited sentinel when callers construct configs without LoadConfig.
	var configErr error
	if config != nil {
		configErr = validateTokenBudgets(config)
		if configErr == nil {
			NormalizeTokenBudgets(config)
		}
	}
	e := &Engine{
		phases:        make([]Phase, 0),
		phaseMap:      make(map[string]int),
		gates:         make(map[string]Gate),
		state:         NewWorkflowState(config),
		eventEmitter:  emitter,
		delegation:    delegation,
		config:        config,
		configErr:     configErr,
		externalEvent: make(chan ExternalEvent, 100),
	}

	// Register phases AND their gates from config. Previously gates were never
	// registered, so every gate check in Run()/Drive() fell through to the
	// no-gate path and gates never fired.
	for _, phaseCfg := range config.Phases {
		phase := NewPhaseFromConfig(phaseCfg)
		e.RegisterPhase(phase)
		e.RegisterGate(phase.Name(), NewGateFromConfig(phaseCfg.Gate))
	}

	return e
}

// RegisterPhase adds a phase to the engine.
func (e *Engine) RegisterPhase(p Phase) {
	idx := len(e.phases)
	e.phases = append(e.phases, p)
	e.phaseMap[p.Name()] = idx
}

// RegisterGate associates a gate with a phase name.
func (e *Engine) RegisterGate(phaseName string, g Gate) {
	e.gates[phaseName] = g
}

// GetExternalEventChannel returns the channel for receiving external events.
func (e *Engine) GetExternalEventChannel() chan<- ExternalEvent {
	return e.externalEvent
}

// Run executes the workflow through all phases.
// It handles phase transitions, gate checks, external event waiting, and delegation.
func (e *Engine) Run(ctx context.Context) (*WorkflowState, error) {
	if err := e.configValidationError(); err != nil {
		return e.state, fmt.Errorf("invalid workflow budget configuration: %w", err)
	}
	e.state.Status = StatusInProgress
	e.state.StartedAt = time.Now().UTC().Format(time.RFC3339)
	e.emitEvent("workflow.started", map[string]any{"workflow": e.config.Name})

	for e.state.CurrentPhaseIdx < len(e.phases) {
		phase := e.phases[e.state.CurrentPhaseIdx]
		phaseName := phase.Name()

		e.emitEvent("phase.entered", map[string]any{"phase": phaseName})
		e.state.SetPhaseStatus(phaseName, PhaseStatusInProgress)

		// Enter the phase
		if err := phase.Enter(ctx, e.state); err != nil {
			return e.state, fmt.Errorf("phase %s enter failed: %w", phaseName, err)
		}

		// Run phase iterations
		completed := false
		guard := newStuckGuard(phaseName)
		stuckLimit := e.config.stuckLimitFor(phaseName)
		for iter := 0; phase.MaxIterations() <= 0 || iter < phase.MaxIterations(); iter++ {
			if err := ctx.Err(); err != nil {
				return e.state, err
			}
			e.state.IncrementPhaseIteration(phaseName)

			// Check for external events (for feedback gates)
			select {
			case evt := <-e.externalEvent:
				e.handleExternalEvent(evt, phaseName)
			default:
			}

			// The actual LLM interaction happens in the caller (wake handler)
			// which calls Engine.ProcessLLMResponse. For now, we check the gate
			// after each iteration.
			gate, ok := e.gates[phaseName]
			if !ok {
				// No gate for this phase — check if phase signaled completion
				if ps, ok := e.state.PhaseStates[phaseName]; ok && ps.Status == PhaseStatusCompleted {
					completed = true
					break
				}
				continue
			}

			result := gate.Evaluate(e.state)
			e.emitEvent("phase.gate_check", map[string]any{
				"phase":  phaseName,
				"passed": result.Passed,
				"score":  result.Score,
				"reason": result.Reason,
			})

			if result.Passed {
				e.state.SetPhaseStatus(phaseName, PhaseStatusCompleted)
				e.state.SetPhaseGateResult(phaseName, result)
				completed = true
				break
			}

			// V60 stuck-phase guard: after StuckAfter consecutive failures with
			// zero score movement, stop burning iterations on an unbeatable gate.
			if guard.observe(result, stuckLimit) {
				e.emitEvent("phase.stuck", map[string]any{
					"phase":      phaseName,
					"reason":     guard.fireReason(stuckLimit),
					"gate_score": result.Score,
				})
				log.Printf("[V2] phase %s stuck: %s", phaseName, guard.fireReason(stuckLimit))
				// Fall through to the same fallback path as max_iterations.
				break
			}

			// Gate not met — inject guidance for the LLM
			if result.Reason != "" {
				e.state.AddSystemMessage(phaseName, result.Reason)
			}
		}

		if !completed {
			// Phase didn't complete within its iteration budget (or the V60
			// stuck-phase guard fired first)
			e.emitEvent("phase.fallback", map[string]any{
				"phase":  phaseName,
				"reason": "max_iterations_reached",
			})
			e.state.SetPhaseStatus(phaseName, PhaseStatusFallback)

			// Check if this is a blocking phase
			if phaseCfg := e.config.GetPhase(phaseName); phaseCfg != nil && phaseCfg.Fallback.Blocks {
				e.state.Status = StatusBlocked
				e.emitEvent("workflow.blocked", map[string]any{
					"phase":  phaseName,
					"reason": "blocking phase fallback",
				})
				return e.state, fmt.Errorf("blocking phase %s failed", phaseName)
			}
		}

		// Exit the phase
		if err := phase.Exit(ctx, e.state); err != nil {
			log.Printf("[V2] phase %s exit error: %v", phaseName, err)
		}

		e.emitEvent("phase.exited", map[string]any{"phase": phaseName})

		// Check if workflow is paused (e.g., waiting for approval)
		if e.state.Status == StatusPaused {
			e.emitEvent("workflow.paused", map[string]any{
				"phase":  phaseName,
				"reason": e.state.PauseReason,
			})
			// Persist state and wait for external event
			e.WaitForResume(ctx)
		}

		// Check for phase cycling (e.g., FEEDBACK_POST → EXECUTION for fixes)
		if nextPhase := e.state.NextPhase; nextPhase != "" {
			idx, ok := e.phaseMap[nextPhase]
			if ok {
				e.state.CurrentPhaseIdx = idx
				e.state.NextPhase = ""
				continue
			}
		}

		e.state.CurrentPhaseIdx++
	}

	// All phases complete
	e.state.Status = StatusCompleted
	e.state.CompletedAt = time.Now().UTC().Format(time.RFC3339)
	e.emitEvent("workflow.completed", map[string]any{
		"workflow": e.config.Name,
	})

	return e.state, nil
}

func (e *Engine) configValidationError() error {
	if e.configErr != nil {
		return e.configErr
	}
	return validateTokenBudgets(e.config)
}

// WaitForResume blocks until an external event resumes the workflow.
// This is used during feedback gates that pause for approval.
func (e *Engine) WaitForResume(ctx context.Context, stateDir ...string) {
	for {
		select {
		case evt := <-e.externalEvent:
			e.handleExternalEvent(evt, e.state.CurrentPhase())
			dir := ""
			if len(stateDir) > 0 {
				dir = stateDir[0]
			}
			if err := e.persistAndAcknowledge(evt, dir); err != nil {
				log.Printf("[V2] external event persistence/ack failed: %v", err)
			}
			if (evt.Type == "approval" || evt.Type == "review") && e.state.Status == StatusInProgress {
				return // resumed
			}
		case <-ctx.Done():
			return // context cancelled
		case <-time.After(time.Hour * 8):
			// Max wait — mark as blocked
			e.state.Status = StatusBlocked
			e.state.PauseReason = "max wait time exceeded"
			return
		}
	}
}

func (e *Engine) persistAndAcknowledge(evt ExternalEvent, stateDir string) error {
	if evt.Acknowledge == nil {
		return nil
	}
	if stateDir == "" {
		return fmt.Errorf("workflow state directory is required before acknowledging durable external event")
	}
	if err := SaveWorkflowState(e.state, stateDir); err != nil {
		return err
	}
	if err := SaveCurrentWorkflowState(e.state, stateDir); err != nil {
		return err
	}
	return evt.Acknowledge()
}

// handleExternalEvent processes an external event (approval, review, task completion).
// Approval and review events are AUTHORIZED here (V62): the claimed identity in
// evt.Data must match a configured approver/required-reviewer (with alias
// equivalence), fail-closed. Unmatched identities are logged and ignored — an
// unconfigured participant can never release a human gate.
func (e *Engine) handleExternalEvent(evt ExternalEvent, phaseName string) {
	switch evt.Type {
	case "approval":
		if mismatch := e.gateEventMismatch("approval", phaseName); mismatch != "" {
			log.Printf("[V2] approval event rejected at %s: %s", phaseName, mismatch)
			e.emitEvent("gate.unauthorized", map[string]any{
				"run_id": e.state.RunID, "phase": phaseName, "gate": "approval", "reason": mismatch,
			})
			return
		}
		decision, _ := evt.Data["decision"].(string)
		claimant, _ := evt.Data["reviewer"].(string)
		if claimant == "" {
			claimant, _ = evt.Data["requested_by"].(string)
		}
		claimant, _ = e.normalizeIdentity(claimant)
		if !e.identityAllowed(claimant, e.gateApprovers(phaseName)) {
			log.Printf("[V2] approval REJECTED for %s: identity %q is not a configured approver (approvers=%v)", phaseName, claimant, e.gateApprovers(phaseName))
			e.emitEvent("gate.unauthorized", map[string]any{
				"run_id":   e.state.RunID,
				"phase":    phaseName,
				"gate":     "approval",
				"claimant": claimant,
			})
			// M5.3: keep the correction visible on the next pause card.
			e.state.RecordRejectedFeedback("approval", claimant, decision, "unauthorized_identity")
			e.emitEvent("feedback.rejected", map[string]any{"gate": "approval", "claimant": claimant, "decision": decision, "reason": "unauthorized_identity"})
			return
		}
		switch decision {
		case "approved":
			e.state.SetFeedbackPreStatus("approved", claimant)
			e.state.Status = StatusInProgress
			e.state.PauseReason = ""
		case "changes_requested":
			e.state.SetFeedbackPreStatus("changes_requested", claimant)
			e.state.NextPhase = "PLAN"
			e.state.Status = StatusInProgress
			e.state.PauseReason = ""
		case "rejected":
			e.state.SetFeedbackPreStatus("rejected", claimant)
			e.state.NextPhase = "PLAN"
			e.state.Status = StatusInProgress
			e.state.PauseReason = ""
		default:
			// M5.3: unknown decision vocab is a dead signal no longer — the
			// correction renders on the next pause card.
			log.Printf("[V2] approval with unknown decision %q from %q at %s: no effect", decision, claimant, phaseName)
			e.state.RecordRejectedFeedback("approval", claimant, decision, "unknown_decision")
			e.emitEvent("feedback.rejected", map[string]any{"gate": "approval", "claimant": claimant, "decision": decision, "reason": "unknown_decision"})
		}
	case "review":
		if mismatch := e.gateEventMismatch("review", phaseName); mismatch != "" {
			log.Printf("[V2] review event rejected at %s: %s", phaseName, mismatch)
			e.emitEvent("gate.unauthorized", map[string]any{
				"run_id": e.state.RunID, "phase": phaseName, "gate": "review", "reason": mismatch,
			})
			return
		}
		decision, _ := evt.Data["decision"].(string)
		reviewer, _ := evt.Data["reviewer"].(string)
		acceptedReviewers := e.gateReviewers(phaseName)
		// Bug-⑥ fix: reviews submitted under an accepted alias (e.g. Discord
		// username "rhemma" for required reviewer "ema") must be recorded
		// under the CANONICAL reviewer key, otherwise AllReviewersApproved
		// never fires — the alias-approved review is invisible to the gate and
		// the run pauses forever with no rejection logged.
		reviewer = canonicalIdentity(reviewer, acceptedReviewers, e.identityAliases())
		reviewer, _ = e.normalizeIdentity(reviewer)
		if !e.identityAllowed(reviewer, acceptedReviewers) {
			log.Printf("[V2] review REJECTED for %s: identity %q is not a required reviewer (reviewers=%v)", phaseName, reviewer, e.gateReviewers(phaseName))
			e.emitEvent("gate.unauthorized", map[string]any{
				"run_id":   e.state.RunID,
				"phase":    phaseName,
				"gate":     "review",
				"claimant": reviewer,
			})
			// M5.3: keep the correction visible on the next pause card.
			e.state.RecordRejectedFeedback("review", reviewer, decision, "unauthorized_identity")
			e.emitEvent("feedback.rejected", map[string]any{"gate": "review", "claimant": reviewer, "decision": decision, "reason": "unauthorized_identity"})
			return
		}
		switch decision {
		case "approved":
			e.state.SetReviewStatus(reviewer, "approved", evt.Data)
			if e.state.AllReviewersApproved() {
				e.state.Status = StatusInProgress
				e.state.PauseReason = ""
			}
		case "changes_requested":
			e.state.SetReviewStatus(reviewer, "changes_requested", evt.Data)
			e.state.NextPhase = "EXECUTION"
			e.state.Status = StatusInProgress
			e.state.PauseReason = ""
		default:
			// M5.3: unknown review decision must visibly correct, not vanish.
			log.Printf("[V2] review with unknown decision %q from %q at %s: no effect", decision, reviewer, phaseName)
			e.state.RecordRejectedFeedback("review", reviewer, decision, "unknown_decision")
			e.emitEvent("feedback.rejected", map[string]any{"gate": "review", "claimant": reviewer, "decision": decision, "reason": "unknown_decision"})
		}
	case "task_complete":
		if e.delegation != nil {
			if completion, ok := evt.Data["completion"].(TaskCompletion); ok {
				e.delegation.HandleTaskCompletion(completion, e.state)
			} else {
				taskID, _ := evt.Data["task_id"].(string)
				status, _ := evt.Data["status"].(string)
				summary, _ := evt.Data["output_summary"].(string)
				e.delegation.HandleTaskCompletion(TaskCompletion{TaskID: taskID, Status: status, OutputSummary: summary}, e.state)
			}
		} else {
			taskID, _ := evt.Data["task_id"].(string)
			status, _ := evt.Data["status"].(string)
			e.state.UpdateTaskStatus(taskID, status, evt.Data)
		}
	case "task_accepted":
		if e.delegation != nil {
			taskID, _ := evt.Data["task_id"].(string)
			delegationID, _ := evt.Data["delegation_id"].(string)
			key, _ := evt.Data["delivery_key"].(string)
			e.delegation.AcknowledgeTask(taskID, delegationID, key, e.state)
		}
	case "task_progress":
		if e.delegation != nil {
			taskID, _ := evt.Data["task_id"].(string)
			delegationID, _ := evt.Data["delegation_id"].(string)
			key, _ := evt.Data["delivery_key"].(string)
			e.delegation.ProgressTask(taskID, delegationID, key, e.state)
		}
	case "agent_status":
		agentName, _ := evt.Data["agent"].(string)
		availability, _ := evt.Data["availability"].(string)
		e.state.UpdateAgentAvailability(agentName, availability)
	}
}

// emitEvent sends an event through the event emitter.
func (e *Engine) emitEvent(eventType string, payload map[string]any) {
	if e.eventEmitter != nil {
		e.eventEmitter.Emit(eventType, payload)
	}
}

// ProcessLLMResponse processes an LLM response and returns the action to take.
// This is called by the wake handler after getting a response from the LLM.
func (e *Engine) ProcessLLMResponse(response string) (PhaseAction, error) {
	if err := e.configValidationError(); err != nil {
		return PhaseAction{}, fmt.Errorf("invalid workflow budget configuration: %w", err)
	}
	phase := e.phases[e.state.CurrentPhaseIdx]
	return phase.RunIteration(context.Background(), e.state, response)
}

// GetPhase returns the phase at the given index.
func (e *Engine) GetPhase(idx int) Phase {
	if idx < 0 || idx >= len(e.phases) {
		return nil
	}
	return e.phases[idx]
}

// GetGate returns the gate for a given phase name.
func (e *Engine) GetGate(phaseName string) (Gate, bool) {
	g, ok := e.gates[phaseName]
	return g, ok
}

// GetState returns the current workflow state.
func (e *Engine) GetState() *WorkflowState {
	return e.state
}
