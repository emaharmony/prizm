// Package budgetsup implements an evaluation-only budget supervisor for
// Batch 8 §1: reserve-before-call admission control over provider attempts.
//
// It is intentionally separate from the runtime BudgetLimits in
// internal/workflow/multiagent/config.go: those bound a single run's internal
// accounting; this supervisor bounds a whole evaluation session across runs,
// including retries and concurrent reservations, and refuses admission when
// any ceiling is reached. Unknown usage is never counted as zero — see
// ReserveUnknown.
package budgetsup

import (
	"errors"
	"sync"
	"time"
)

// Limits are the hard ceilings for one supervised evaluation session.
type Limits struct {
	MaxAttempts      int           // provider invocations (reserved calls + in-flight) — GLOBAL, invocation semantics
	MaxInputTokens   int64         // cumulative observed input tokens
	MaxOutputTokens  int64         // cumulative observed output tokens
	WallClock        time.Duration // session deadline for NEW admissions
	HeadroomInputPct int           // conservative in-flight estimate headroom (default 25)
	// RoleAttemptBudgets bound provider invocations PER ROLE (keyed by the
	// runtime role name, e.g. "planner"/"developer"/"tester"/"reviewer").
	// Independent of MaxAttempts: a role hitting its own bound refuses that
	// role only (stop reason role_attempt_ceiling:<role>), leaving the global
	// invocation allowance for other phases. Absent/zero = unbounded (legacy
	// behavior). This is the D7 split: role attempts ≠ tool-loop turns ≠
	// invocations; the GLOBAL ceiling stays invocation-shaped.
	RoleAttemptBudgets map[string]int
	// ReviewerReserve reserves the last N global invocations for the
	// "reviewer" role: when remaining global allowance <= reserve and the
	// requesting role is NOT the reviewer, admission is refused with
	// reviewer_reserve_needed. The reviewer itself admits normally against
	// global + its own RoleAttemptBudgets entry. Zero = disabled (legacy).
	ReviewerReserve int
	// ReviewerReserveTokens reserves a cumulative input-token tail for the
	// "reviewer" role (D8): a non-reviewer role whose admission would leave
	// less than the reserve is refused with reviewer_token_reserve_needed
	// (role-local refusal; the ledger stays open for the reviewer). The
	// reviewer admits normally against the full token ceiling. Zero =
	// disabled (legacy).
	ReviewerReserveTokens int64
	// ReviewerEstimateInput (D9b) overrides the session-mean input estimator
	// for "reviewer" admissions: the compact reviewer package is a small,
	// stable shape (~2-2.5K) while the estimator compounds with each tool
	// turn, so a mean-based projection can refuse the reviewer at exactly
	// the moment its reserved tail was protected. When > 0, reviewer
	// admission projects in + in-flight + this fixed estimate instead, and
	// refuses with stop reviewer_estimate_exceeded when even that does not
	// fit. Zero = legacy estimator for the reviewer.
	ReviewerEstimateInput int64
}

// DefaultHeadroomInputPct is used when HeadroomInputPct is zero.
const DefaultHeadroomInputPct = 25

// ErrBudgetExhausted is returned when admission is refused. Callers must stop
// issuing new work; no partial reservations are created.
var ErrBudgetExhausted = errors.New("budgetsup: budget exhausted, admission refused")

// ErrRoleExhausted: the ROLE's own invocation bound is spent. The ledger
// stays open for other roles (distinct from the global stop).
var ErrRoleExhausted = errors.New("budgetsup: role attempt budget exhausted")

// ErrReviewerReserveNeeded: admitting this non-reviewer role would consume
// into the invocation tail reserved for the reviewer.
var ErrReviewerReserveNeeded = errors.New("budgetsup: reviewer reserve needed")

// Usage is one completed provider call's observed consumption. A call whose
// usage could not be read must report Unknown=true instead of zero values.
type Usage struct {
	InputTokens   int64
	OutputTokens  int64
	UnknownInput  bool
	UnknownOutput bool
}

// reservation is an in-flight or completed attempt.
type reservation struct {
	id        int
	unknownIn bool
	unknownOt bool
	in        int64
	ot        int64
	done      bool
	role      string
}

// Supervisor gates admission against the configured Limits.
type Supervisor struct {
	mu       sync.Mutex
	limits   Limits
	attempts int
	reserved int
	in       int64
	ot       int64
	unknownN int
	// roleAttempts counts provider invocations per role (D7 accounting).
	roleAttempts map[string]int
	// lastRoleRefusal records the most recent non-terminal role-level
	// refusal for diagnostics (telemetry only; not a ledger stop).
	lastRoleRefusal string
	started         time.Time
	nextID          int
	res             map[int]*reservation
	stopped         bool
	stopAt          time.Time
	stopWhy         string
}

// New starts a supervisor with the given limits; the wall clock starts now.
func New(l Limits) *Supervisor {
	if l.HeadroomInputPct <= 0 {
		l.HeadroomInputPct = DefaultHeadroomInputPct
	}
	return &Supervisor{limits: l, started: time.Now(), res: map[int]*reservation{}, roleAttempts: map[string]int{}}
}

// elapsedReports lets tests inject the clock; production uses time.Now.
var elapsedReports = func(s *Supervisor) time.Duration { return time.Since(s.started) }

// Reserve admits one provider attempt with no role attribution (legacy
// shape; per-role limits and the reviewer reserve are inert for it).
func (s *Supervisor) Reserve() error {
	return s.ReserveRole("")
}

// ReserveRole admits one provider invocation attributed to a role. The role
// carries NO allowance conversion: the GLOBAL MaxAttempts stays an invocation
// ceiling; RoleAttemptBudgets adds an independent per-role bound; the
// reviewer reserve preserves the tail of the global allowance for the
// reviewer role. Unknown/empty role = legacy path (no per-role accounting).
//
// Polling and approval operations without provider calls MUST NOT call this;
// they consume nothing (only provider invocations are charged).
func (s *Supervisor) ReserveRole(role string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped {
		return ErrBudgetExhausted
	}
	if s.limits.WallClock > 0 && elapsedReports(s) >= s.limits.WallClock {
		s.stopped = true
		s.stopAt = time.Now()
		s.stopWhy = "wall_clock_deadline"
		return ErrBudgetExhausted
	}
	if s.limits.MaxAttempts >= 0 && s.attempts+1 > s.limits.MaxAttempts {
		s.stopped = true
		s.stopAt = time.Now()
		s.stopWhy = "max_attempts"
		return ErrBudgetExhausted
	}
	// Per-role invocation bound (independent; refuses this role only).
	if role != "" {
		if cap, ok := s.limits.RoleAttemptBudgets[role]; ok && cap > 0 {
			if s.roleAttempts[role]+1 > cap {
				// NOT a global stop: this role is done; other roles keep
				// their own allowance. Record the reason for diagnostics
				// without halting the ledger for everyone.
				s.lastRoleRefusal = "role_attempt_ceiling:" + role
				return ErrRoleExhausted
			}
		}
		// Reviewer reserve: protect the last ReviewerReserve global
		// invocations for the reviewer role.
		if s.limits.ReviewerReserve > 0 && role != "" && role != "reviewer" && s.limits.MaxAttempts >= 0 {
			remaining := s.limits.MaxAttempts - (s.attempts + 1)
			if remaining < s.limits.ReviewerReserve {
				s.lastRoleRefusal = "reviewer_reserve_needed"
				return ErrReviewerReserveNeeded
			}
		}
	}
	inFlightIn := s.inFlightInputEstimateLocked()
	// D8: reviewer TOKEN tail reserve. A non-reviewer role whose admission
	// would consume into the reviewer's reserved input tail is refused
	// role-locally BEFORE the global projection stop poisons the ledger (the
	// reviewer must stay able to enter; nothing is billed on refusal).
	if s.limits.ReviewerReserveTokens > 0 && role != "" && role != "reviewer" &&
		s.limits.MaxInputTokens >= 0 {
		admittedAfter := s.in + inFlightIn + s.newCallInputEstimateLocked()
		if s.limits.MaxInputTokens-admittedAfter < s.limits.ReviewerReserveTokens {
			s.lastRoleRefusal = "reviewer_token_reserve_needed"
			return ErrReviewerReserveNeeded
		}
	}
	// D9b: reviewer admissions project with the compact-package estimate
	// instead of the compounding session mean. Even if that estimate does
	// not fit, the refusal is a named terminal stop (the reviewer is the
	// last role; nothing after it could spend the tail) — never the silent
	// mean-based poison.
	if role == "reviewer" && s.limits.ReviewerEstimateInput > 0 {
		projected := s.in + inFlightIn + s.limits.ReviewerEstimateInput
		if s.limits.MaxInputTokens >= 0 && projected >= s.limits.MaxInputTokens {
			s.stopped = true
			s.stopAt = time.Now()
			s.stopWhy = "reviewer_estimate_exceeded"
			return ErrBudgetExhausted
		}
		s.attempts++
		s.reserved++
		s.nextID++
		s.roleAttempts[role]++
		s.res[s.nextID] = &reservation{id: s.nextID, role: role}
		return nil
	}
	meanEstimate := s.newCallInputEstimateLocked()
	if s.limits.MaxInputTokens >= 0 && s.in+inFlightIn+meanEstimate >= s.limits.MaxInputTokens {
		s.stopped = true
		s.stopAt = time.Now()
		s.stopWhy = "max_input_tokens_projection"
		return ErrBudgetExhausted
	}
	s.attempts++
	s.reserved++
	s.nextID++
	if role != "" {
		s.roleAttempts[role]++
	}
	s.res[s.nextID] = &reservation{id: s.nextID, role: role}
	return nil
}

// inFlightInputEstimateLocked projects active reservations' input consumption:
// their observed inputs so far plus headroom. Unknown-input reservations are
// conservatively treated as consuming the session average (or 2K floor).
func (s *Supervisor) inFlightInputEstimateLocked() int64 {
	var observed int64
	var observedN int
	var unknownN int
	for _, r := range s.res {
		if r.done {
			continue
		}
		if r.unknownIn {
			unknownN++
			continue
		}
		observed += r.in
		observedN++
	}
	var projected int64
	avg := int64(0)
	if observedN > 0 {
		avg = observed / int64(observedN)
	}
	if avg < 2000 {
		avg = 2000
	}
	projected += observed
	for i := 0; i < unknownN; i++ {
		projected += avg
	}
	if projected > 0 && s.limits.HeadroomInputPct > 0 {
		projected += projected * int64(s.limits.HeadroomInputPct) / 100
	}
	return projected
}

// newCallInputEstimateLocked estimates the not-yet-issued call's input at the
// session average (or the 2K floor when no history) plus headroom.
func (s *Supervisor) newCallInputEstimateLocked() int64 {
	var observed int64
	var observedN int
	for _, r := range s.res {
		if r.unknownIn {
			continue
		}
		observed += r.in
		observedN++
	}
	avg := int64(2000)
	if observedN > 0 {
		if x := observed / int64(observedN); x > avg {
			avg = x
		}
	}
	if s.limits.HeadroomInputPct > 0 {
		avg += avg * int64(s.limits.HeadroomInputPct) / 100
	}
	return avg
}

// Complete records a finished call's actual usage and releases its
// reservation. Unknown dimensions are counted at a conservative floor (2000
// input / 500 output) — never as zero — and logged in the totals' unknown
// counters for disclosure.
func (s *Supervisor) Complete(id int, u Usage) (inCharge, otCharge int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.res[id]
	if !ok {
		return 0, 0
	}
	const unknownInputFloor = int64(2000)
	const unknownOutputFloor = int64(500)
	if u.UnknownInput {
		r.unknownIn = true
		r.in = unknownInputFloor
		s.unknownN++
	} else {
		r.in = u.InputTokens
	}
	if u.UnknownOutput {
		r.unknownOt = true
		r.ot = unknownOutputFloor
		s.unknownN++
	} else {
		r.ot = u.OutputTokens
	}
	s.in += r.in
	s.ot += r.ot
	r.done = true
	s.reserved--
	if s.limits.MaxInputTokens >= 0 && s.in >= s.limits.MaxInputTokens {
		s.stopped = true
		s.stopAt = time.Now()
		s.stopWhy = "max_input_tokens_observed"
	}
	if s.limits.MaxOutputTokens >= 0 && s.ot >= s.limits.MaxOutputTokens {
		s.stopped = true
		s.stopAt = time.Now()
		s.stopWhy = "max_output_tokens_observed"
	}
	return r.in, r.ot
}

// Cancel releases a reservation that will not complete (crash/cancel path).
func (s *Supervisor) Cancel(id int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r, ok := s.res[id]; ok && !r.done {
		delete(s.res, id)
		s.reserved--
	}
}

// Stop halts all future admissions immediately (cancellation path).
func (s *Supervisor) Stop(reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopped = true
	s.stopAt = time.Now()
	s.stopWhy = reason
}

// Snapshot returns a consistent ledger view for evidence.
func (s *Supervisor) Snapshot() (attempts, reserved int, in, ot int64, unknown int, stopped bool, stopWhy string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.attempts, s.reserved, s.in, s.ot, s.unknownN, s.stopped, s.stopWhy
}

// inFlightOutputFloorLocked: unknown-output reservations are conservatively
// charged the 500-token floor each.
func (s *Supervisor) inFlightOutputFloorLocked() int64 {
	var out int64
	for _, r := range s.res {
		if r.done {
			continue
		}
		if r.unknownOt {
			out += 500
		}
	}
	return out
}

// ProjectAdmission verifies (without holding) that one future call
// consuming extraIn input and extraOut output would fit the ceilings given
// observed usage and in-flight reservations. Used to stop BEFORE a mutating
// prerequisite tool when the finalization that must follow it would not be
// admitted (Batch 12 §2). Projections are estimates, never guarantees.
func (s *Supervisor) ProjectAdmission(extraIn, extraOut int64) (bool, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped {
		return false, "supervisor stopped: " + s.stopWhy
	}
	if s.limits.MaxAttempts >= 0 && s.attempts+1 > s.limits.MaxAttempts {
		return false, "attempt ceiling"
	}
	projectedOut := s.ot + s.inFlightOutputFloorLocked() + extraOut
	if s.limits.MaxOutputTokens >= 0 && projectedOut > s.limits.MaxOutputTokens {
		return false, "output ceiling with finalization reserve"
	}
	projectedIn := s.in + s.inFlightInputEstimateLocked() + s.newCallInputEstimateLocked() + extraIn
	if s.limits.MaxInputTokens >= 0 && projectedIn > s.limits.MaxInputTokens {
		return false, "input ceiling with finalization reserve"
	}
	return true, ""
}

// ReservationID is returned by Reserve on success. Reserve returning nil
// error must be paired with exactly one Complete or Cancel.
type ReservationID = int

// State is a JSON-serializable snapshot of the supervisor ledger. Restarted
// processes Load it to avoid silently resetting the tranche ledger.
type State struct {
	Attempts   int       `json:"attempts"`
	In         int64     `json:"input_tokens"`
	Out        int64     `json:"output_tokens"`
	Unknown    int       `json:"unknown_usage_events"`
	Stopped    bool      `json:"stopped"`
	StopReason string    `json:"stop_reason,omitempty"`
	StartedAt  time.Time `json:"started_at"`
	// RoleAttempts: per-role invocation counters (D7). Absent = legacy state.
	RoleAttempts map[string]int `json:"role_attempts,omitempty"`
}

// LastRoleRefusal exposes the most recent role-local refusal reason
// ("reviewer_token_reserve_needed", "reviewer_reserve_needed",
// "role_attempt_ceiling:<role>") for the gate surface: D9a routes on it.
func (s *Supervisor) LastRoleRefusal() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastRoleRefusal
}

// SnapshotState returns the durable ledger state (stopped/reserved excluded:
// in-flight reservations die with the process and are re-projected after
// restart, never forgotten — they count toward attempts when re-admitted).
func (s *Supervisor) SnapshotState() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	ra := make(map[string]int, len(s.roleAttempts))
	for k, v := range s.roleAttempts {
		ra[k] = v
	}
	return State{
		Attempts: s.attempts, In: s.in, Out: s.ot, Unknown: s.unknownN,
		Stopped: s.stopped, StopReason: s.stopWhy, StartedAt: s.started,
		RoleAttempts: ra,
	}
}

// Restore applies a previously saved state into this supervisor: totals and
// stop decision are merged (max for attempts/tokens so neither process
// undercounts); future admissions are refused if the restored state stopped.
func (s *Supervisor) Restore(prev State) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if prev.Attempts > s.attempts {
		s.attempts = prev.Attempts
	}
	if prev.In > s.in {
		s.in = prev.In
	}
	if prev.Out > s.ot {
		s.ot = prev.Out
	}
	if prev.Unknown > s.unknownN {
		s.unknownN = prev.Unknown
	}
	for role, n := range prev.RoleAttempts {
		if n > s.roleAttempts[role] {
			if s.roleAttempts == nil {
				s.roleAttempts = map[string]int{}
			}
			s.roleAttempts[role] = n
		}
	}
	if !prev.StartedAt.IsZero() && prev.StartedAt.Before(s.started) {
		s.started = prev.StartedAt
	}
	if prev.Stopped {
		s.stopped = true
		if prev.StopReason != "" {
			s.stopWhy = prev.StopReason
		}
	}
}

// ReserveWithID is Reserve returning the reservation identity.
func (s *Supervisor) ReserveWithID() (int, error) {
	if err := s.Reserve(); err != nil {
		return 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.nextID, nil
}

// ReserveWithIDRole admits one role-attributed invocation and returns its
// reservation identity (identity is required for exactly-once Complete/Cancel).
func (s *Supervisor) ReserveWithIDRole(role string) (int, error) {
	if err := s.ReserveRole(role); err != nil {
		return 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.nextID, nil
}
