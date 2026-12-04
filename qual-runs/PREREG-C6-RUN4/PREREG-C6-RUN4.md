# Criterion-6 Qualification — Pre-Registration c6run4 (fresh tranche)

**Date:** 2026-12-03 (~01:35 EST) · **Authorization:** Ema's "D9" approval covers the
D9 implementation and its qualification tranche. c6run3's record was terminally
poisoned by a D9-implementation defect (D9c: routing handoff lacked the required
objective; first-pass bug, fixed in code at f9663ea+1 — the same defect the
outbox/record repairs exposed). Repairing backward through durable revision tracking
was rejected (deep surgery, high blast radius); a FRESH tranche with the fixed binary
is the deterministic, honest path. Same envelope, no fishing.

## Fixed envelope (immutable once the ledger first saves)
- Ledger: `qual-runs/PREREG-C6-RUN4/ledger-c6run4.json`; fingerprint `c6run4`
- MaxAttempts 8 · MaxInput 18,000 · MaxOutput 3,000 · Wall 20m · Headroom 25%
- Roles {planner 2, developer 3, tester 4, reviewer 2} · ReviewerReserve 2
- ReviewerReserveTokens 2,000 · ReviewerEstimateInput 2,500 (D7+D8+D9 all armed,
  verified in the c6run3 ledger where all three persisted correctly)
- Model glm-5.3:cloud (all roles) per Ema's directive · D9 fix binary (f9663ea + D9c)

## D9c note
Routing handoff now carries Objective: state.CurrentTask.Description (c6run3 proved
the route executes — tester emitted tests_skipped, budget warning event recorded —
and fails ONLY at the handoff contract).

## Rules: unchanged (refusal→final; gated path only; compact reviewer; acceptance =
reviewer invoked + verdict + run.completed + 0 unknowns; verdict content as-is).
