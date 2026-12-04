# Criterion-6 Qualification — Pre-Registration c6run3 (fresh tranche)

**Date:** 2026-12-03 · **Authorized by:** Ema in-channel "D9" (01:22 EST) — approval to
build D9 (a: route-to-reviewer on tail refusal; b: compact-reviewer admission estimate)
and run c6run3 on the SAME 18K envelope. "Glm-5.3" (00:19 EST) directs the model axis.

## Fixed envelope (immutable once the ledger first saves)
- Ledger: `qual-runs/PREREG-C6-RUN3/ledger-c6run3.json`; fingerprint `c6run3`
- MaxAttempts 8 · MaxInput 18,000 · MaxOutput 3,000 · Wall 20m · Headroom 25%
- RoleAttemptBudgets {planner 2, developer 3, tester 4, reviewer 2}
- ReviewerReserve 2 · ReviewerReserveTokens 2,000 (NOW verified armed: limits-file
  parsing covered by tests after the c6run2 silent-unarm catch)
- **ReviewerEstimateInput 2,500 (D9b NEW)** — compact-reviewer projection
- Model: `glm-5.3:cloud` all four roles (per Ema); binary D9 build @ f9663ea

## D9 mechanics under test (deterministic, live)
- D9a: tester tail-refusal → reviewer_tail_route → tests_skipped → reviewer enters
  with its reserved tail; budget warning event emitted (telemetry trail).
- D9b: reviewer admission projects in + in-flight + 2,500 instead of session-mean
  compounding; even if refused, named stop reviewer_estimate_exceeded.

## Rules (unchanged, binding)
1. Refusal anywhere → final stop; no envelope edits; further runs need new authorization.
2. Zero direct-model launches; only the gated multiagent path.
3. PRIZM_SUBAGENT_NATIVE_EDIT=1 + PRIZM_REVIEWER_COMPACT=1.
4. Acceptance: reviewer role invoked + genuine verdict event + durable run.completed +
   exactly-once reconciliation (0 unknowns) + mechanical-only stops. Verdict content
   recorded as-is; success ≠ benchmark pass.
5. Latency disclosure: 753B model on a 20m wall — wall_clock_deadline is a MEASURED
   finding if it binds first.
