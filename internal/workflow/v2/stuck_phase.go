package v2

import "fmt"

// Stuck-phase guard (V60). Semantics live in PhaseConfig.StuckAfter (config.go):
// 0 = DefaultStuckAfter, negative = disabled, externally-fed gates (approval,
// review_pass) always exempt (their wait is legitimate, not model inaction).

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
	passedSeen   bool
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
		// Full re-arm: the pass clears the streak AND drops the baseline so the
		// next failure re-baselines at sinceImprove=1 (a higher failing score
		// after a pass would otherwise misread as "improvement" on the
		// rising-gate heuristic and silently erase the guard's memory).
		g.lastScore = -1
		g.sinceImprove = 0
		g.passedSeen = true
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
}

// stuckLimitFor resolves the effective stuck-phase threshold for a phase:
// phase config override > DefaultStuckAfter. Values < 0 disable the guard.
// Externally-fed gates (approval, review_pass) are always exempt — their
// "failure" is a legitimate wait, not model inaction. Returned 0 = exempt.
func (cfg *WorkflowConfig) stuckLimitFor(phaseName string) int {
	if pc := cfg.GetPhase(phaseName); pc != nil {
		if pc.Gate.isExternalGate() {
			return 0
		}
		if pc.StuckAfter != 0 {
			return pc.StuckAfter
		}
		return DefaultStuckAfter
	}
	return DefaultStuckAfter
}
