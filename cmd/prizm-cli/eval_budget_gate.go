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
			MaxAttempts      int   `json:"max_attempts"`
			MaxInputTokens   int64 `json:"max_input_tokens"`
			MaxOutputTokens  int64 `json:"max_output_tokens"`
			WallMinutes      int   `json:"wall_minutes"`
			HeadroomInputPct int   `json:"headroom_input_pct"`
		}
		if data, err := os.ReadFile(raw); err == nil {
			if jerr := json.Unmarshal(data, &parsed); jerr == nil {
				limits.MaxAttempts = parsed.MaxAttempts
				limits.MaxInputTokens = parsed.MaxInputTokens
				limits.MaxOutputTokens = parsed.MaxOutputTokens
				limits.HeadroomInputPct = parsed.HeadroomInputPct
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
	s, err := budgetsup.OpenSession(path, limits)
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
	id, err := g.s.ReserveWithID()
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

func (g gateAdapter) RefusalReason() string {
	_, _, _, _, _, _, why := g.s.Supervisor().Snapshot()
	return why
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
