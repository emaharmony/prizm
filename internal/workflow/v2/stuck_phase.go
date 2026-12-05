package v2

import (
	"fmt"
	"strings"
)

// --- Stuck-phase guard (V60) ---

// StuckPhaseConfig controls the per-phase no-progress guard. A phase is
// "stuck" when its gate has failed StuckAfter consecutive gate checks with
// zero reduction in the weighted assumption score (for assumption gates) or
// zero state change. When detected, the engine emits phase.stuck and applies
// the configured action instead of iterating to the full budget.
type StuckPhaseConfig struct {
	// StuckAfter is the number of consecutive gate failures with no score
	// improvement before the guard fires. 0 disables the guard.
	StuckAfter int `json:"stuck_after,omitempty"`
	// On: "fallback" (default) applies the phase fallback as if max_iterations
	// was reached; "escalate" additionally blocks with a clear error.
	On string `json:"on,omitempty"`
}

const (
	// DefaultStuckAfter keeps the loop from spinning far past the point of
	// no progress while still giving the LLM room to act on guidance.
	DefaultStuckAfter = 12
)

// stuckGuard tracks consecutive no-progress gate failures per phase.
type stuckGuard struct {
	phase        string
	lastScore    float64
	sinceImprove int
	fired        bool
}

func newStuckGuard(phase string) *stuckGuard {
	return &stuckGuard{phase: phase, lastScore: -1}
}

// observe records a gate result and returns true when the phase is stuck.
// "Progress" for assumption gates = weighted score strictly decreasing;
// other gates: progress = score increase (plan completeness, confidence,
// report sections, etc.). First observation never counts as stuck.
func (g *stuckGuard) observe(result GateResult, limit int) bool {
	if limit <= 0 {
		return false
	}
	if result.Passed {
		g.reset(result.Score)
		return false
	}
	if g.lastScore < 0 {
		// first failed observation — baseline
		g.lastScore = result.Score
		g.sinceImprove = 1
		return false
	}
	improved := result.Score < g.lastScore // lower score = closer to passing (assumption gate)
	if !improved && result.Score > g.lastScore {
		improved = true // some gates want higher scores
	}
	if improved {
		g.reset(result.Score)
		return false
	}
	g.sinceImprove++
	return g.sinceImprove >= limit
}

// fireReason returns a human-readable explanation for the event log.
func (g *stuckGuard) fireReason(limit int) string {
	return fmt.Sprintf(
		"stuck %d consecutive gate failures with no score change (threshold %d). "+
			"Resolve assumptions with ASSUMPTION_RESOLVED markers or adjust the workflow config.",
		g.sinceImprove, limit)
}

func (g *stuckGuard) reset(score float64) {
	g.lastScore = score
	g.sinceImprove = 0
	g.fired = false
}

// stuckLimitFor resolves the effective stuck-phase threshold for a phase:
// phase config override > DefaultStuckAfter. Values < 0 disable the guard.
func (cfg *WorkflowConfig) stuckLimitFor(phaseName string) int {
	if pc := cfg.GetPhase(phaseName); pc != nil {
		if pc.StuckAfter != 0 {
			return pc.StuckAfter
		}
		return DefaultStuckAfter
	}
	return DefaultStuckAfter
}

// openAssumptionSummary renders the still-open assumption IDs for guidance.
func openAssumptionSummary(state *WorkflowState) string {
	ids := state.OpenAssumptionIDs()
	if len(ids) == 0 {
		return ""
	}
	return strings.Join(ids, ", ")
}
