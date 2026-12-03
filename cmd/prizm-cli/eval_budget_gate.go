package main

import (
	"encoding/json"
	"os"
	"strconv"
	"time"

	"github.com/emaharmony/prizm/internal/budgetsup"
	"github.com/emaharmony/prizm/internal/subagent"
)

// evalBudgetEnvLedger selects the governed evaluation budget: when set, every
// provider attempt in the multi-agent run path must pass the session gate.
const evalBudgetEnvLedger = "PRIZM_EVAL_BUDGET_LEDGER"

// evalBudgetLimitsJSON is the optional limits file (otherwise defaults).
const evalBudgetEnvLimits = "PRIZM_EVAL_BUDGET_LIMITS"

// evalBudgetGate is the process-wide session for this evaluation tranche.
// Opened lazily once; reused across resumes in the same process, and durable
// across restarts via the ledger file.
var evalBudgetGate *budgetsup.Session

// openEvalBudgetGate returns the shared gate or nil when evaluation budgeting
// is not enabled for this invocation.
func openEvalBudgetGate() *budgetsup.Session {
	if evalBudgetGate != nil {
		return evalBudgetGate
	}
	path := os.Getenv(evalBudgetEnvLedger)
	if path == "" {
		return nil
	}
	limits := budgetsup.Limits{
		MaxAttempts:      40,
		MaxInputTokens:   40000,
		MaxOutputTokens:  10000,
		WallClock:        90 * time.Minute,
		HeadroomInputPct: 25,
	}
	if raw := os.Getenv(evalBudgetEnvLimits); raw != "" {
		var parsed struct {
			MaxAttempts           int            `json:"max_attempts"`
			MaxInputTokens        int64          `json:"max_input_tokens"`
			MaxOutputTokens       int64          `json:"max_output_tokens"`
			WallMinutes           int            `json:"wall_minutes"`
			HeadroomInputPct      int            `json:"headroom_input_pct"`
			RoleAttemptBudgets    map[string]int `json:"role_attempt_budgets"`
			ReviewerReserve       int            `json:"reviewer_reserve"`
			ReviewerReserveTokens int64          `json:"reviewer_reserve_tokens"`
			ReviewerEstimateInput int64          `json:"reviewer_estimate_input"`
		}
		if data, err := os.ReadFile(raw); err == nil {
			if jerr := json.Unmarshal(data, &parsed); jerr == nil {
				limits.MaxAttempts = parsed.MaxAttempts
				limits.MaxInputTokens = parsed.MaxInputTokens
				limits.MaxOutputTokens = parsed.MaxOutputTokens
				limits.HeadroomInputPct = parsed.HeadroomInputPct
				if parsed.RoleAttemptBudgets != nil {
					limits.RoleAttemptBudgets = parsed.RoleAttemptBudgets
				}
				limits.ReviewerReserve = parsed.ReviewerReserve
				limits.ReviewerReserveTokens = parsed.ReviewerReserveTokens
				limits.ReviewerEstimateInput = parsed.ReviewerEstimateInput
				if parsed.WallMinutes > 0 {
					limits.WallClock = time.Duration(parsed.WallMinutes) * time.Minute
				}
			}
		}
	}
	// Negative tokens mean "unbounded for this axis" per budgetsup convention
	// via string env override path as well.
	if v := os.Getenv("PRIZM_EVAL_BUDGET_MAX_INPUT"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			limits.MaxInputTokens = n
		}
	}
	// Bind the ledger to the EXACT authorization: ceiling values plus the
	// raw limits-file bytes. A restart that selects a different limits
	// file (the B11 run-2 10K/18K mismatch class) fails closed now.
	var rawLimits []byte
	if raw := os.Getenv(evalBudgetEnvLimits); raw != "" {
		if data, err := os.ReadFile(raw); err == nil {
			rawLimits = data
		}
	}
	var fingerprint string
	if openFingerprint := os.Getenv("PRIZM_EVAL_BUDGET_FINGERPRINT"); openFingerprint != "" {
		fingerprint = budgetsup.LimitsFingerprint(limits, rawLimits) + "_" + openFingerprint
	}
	var s *budgetsup.Session
	var err error
	if fingerprint != "" {
		s, err = budgetsup.OpenSessionWithFingerprint(path, limits, fingerprint)
	} else {
		s, err = budgetsup.OpenSession(path, limits)
	}
	if err != nil {
		// Failure to open the ledger must stop work, not run ungoverned.
		panic("eval budget: open ledger failed: " + err.Error())
	}
	evalBudgetGate = s
	return s
}

// gateAdapter adapts budgetsup.Session to subagent.BudgetGate.
type gateAdapter struct{ s *budgetsup.Session }

func (g gateAdapter) Reserve(reason string) (func(subagent.Turn), func(), error) {
	return g.ReserveForRole("", reason)
}

func (g gateAdapter) ReserveForRole(reservationRole string, reason string) (func(subagent.Turn), func(), error) {
	var id int
	var err error
	if reservationRole == "" {
		id, err = g.s.ReserveWithID()
	} else {
		id, err = g.s.ReserveRoleWithID(reservationRole)
	}
	if err != nil {
		return nil, nil, err
	}
	var once sync0
	release := func(turn subagent.Turn) {
		if !once.claim() {
			return
		}
		u := budgetsup.Usage{InputTokens: int64(turn.PromptTokens), OutputTokens: int64(turn.CompletionTokens)}
		if turn.PromptTokens <= 0 && turn.CompletionTokens <= 0 {
			// No observable usage: charge conservative floors, never zero.
			u = budgetsup.Usage{UnknownInput: true, UnknownOutput: true}
		}
		g.s.Complete(id, u)
	}
	cancel := func() {
		if once.claim() {
			g.s.Cancel(id)
		}
	}
	return release, cancel, nil
}

// FinalizationAdmitted projects the finalization call against the
// supervisor WITHOUT holding capacity: observed + in-flight + the projected
// final must fit every ceiling. Used by the loop runner to stop before a
// mutating prerequisite tool (B12 §2). The real final call re-enters full
// admission control, so accounting stays exactly-once.
func (g gateAdapter) FinalizationAdmitted(finalInputTokens, finalOutputTokens int64) (bool, string) {
	return g.s.Supervisor().ProjectAdmission(finalInputTokens, finalOutputTokens)
}

func (g gateAdapter) RefusalReason() string {
	_, _, _, _, _, _, why := g.s.Supervisor().Snapshot()
	return why
}

// ReviewerTailPending (D9a): reports whether the most recent role-local
// refusal was a reviewer-tail protection that left the ledger open —
// i.e. the non-reviewer was stopped so the reviewer could keep its
// allowance. The gated backend turns this into a distinguishable routing
// refusal instead of a blanket budget_exhausted.
func (g gateAdapter) ReviewerTailPending() bool {
	return g.s.Supervisor().LastRoleRefusal() == "reviewer_token_reserve_needed" ||
		g.s.Supervisor().LastRoleRefusal() == "reviewer_reserve_needed"
}

// sync0 is a tiny once-flag for exactly-once reconciliation.
type sync0 struct{ done bool }

func (o *sync0) claim() bool {
	if o.done {
		return false
	}
	o.done = true
	return true
}

// maybeGateBackend wraps a backend with the evaluation budget gate when the
// ledger env is set; otherwise returns the backend unchanged.
func maybeGateBackend(b subagent.Backend) subagent.Backend {
	if s := openEvalBudgetGate(); s != nil {
		return subagent.GatedBackend{Inner: b, Gate: gateAdapter{s: s}}
	}
	return b
}
