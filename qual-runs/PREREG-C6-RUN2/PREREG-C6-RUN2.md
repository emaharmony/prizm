# Criterion-6 Qualification — Pre-Registration c6run2 (fresh tranche)

**Date:** 2026-12-02 · **Authorized by:** Ema in-channel "Yes approved" (10:12 EST) —
approval of the c6run2 proposal (input ceiling 18K + ReviewerReserveTokens=2000 after
the c6run1 stop report). New fingerprint `c6run2`; c6run1 ledger remains sealed
(stopped, immutable).

## Fixed envelope (immutable once the ledger first saves)
- Ledger: `qual-runs/PREREG-C6-RUN2/ledger-c6run2.json`
- MaxAttempts 8 · MaxInput 18,000 · MaxOutput 3,000 · Wall 20m · Headroom 25%
- RoleAttemptBudgets {planner 2, developer 3, tester 4, reviewer 2}
- ReviewerReserve 2 (attempts) · ReviewerReserveTokens 2,000 (NEW D8, token tail)
- Binary: D8 build from poc/d7-accounting @ 9623be1

## Sizing (MEASURED from c6run1: 12,538 in / 5 att + reviewer tail estimate)
- Normal path ≈ 12.5K + reviewer ≈ 2.1K ≈ 14.6K < 18K with ≥ 1.5K margin above the
  reviewer's 2K tail.
- Model flake tax (2 extra developer turns ≈ 1.9K) fits INSIDE the envelope's margin;
  if it recurs the run still completes rather than starving the reviewer.

## Rules (unchanged, binding)
1. Refusal anywhere → final stop. No envelope edits; further runs need new authorization.
2. Zero direct-model launches; only the gated Prizm multiagent path.
3. PRIZM_SUBAGENT_NATIVE_EDIT=1, PRIZM_REVIEWER_COMPACT=1 (reviewer compact lane live).
4. Acceptance: reviewer role invoked (ReserveRoleWithID "reviewer"), genuine verdict
   event, durable run.completed, exactly-once reconciliation (unknown_usage_events==0),
   stops mechanical only; verdict content recorded as-is (success ≠ benchmark pass).
5. Fixture: same fresh qualrepo (slugify double-dash). Stop report + evidence to
   `qual-runs/PREREG-C6-RUN2/` + `.development/evidence/C6-QUALIFICATION-…md`.
