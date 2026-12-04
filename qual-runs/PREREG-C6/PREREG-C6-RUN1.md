# Criterion-6 Qualification — Pre-Registration (c6run1)

**Date:** 2026-12-02 · **Authorized by:** Ema in-channel approval ("Approved, just to make sure we are testing the Prizm harness capability right") following the proposed envelope in D-B12-10.
**Purpose:** prove criterion 6 — a genuine independent reviewer verdict plus durable `run.completed`, in-register — under the D7 deterministic accounting (per-role invocation budgets + reviewer tail reserve).

## Fixed envelope (immutable once the ledger first saves)

| Field | Value |
|---|---|
| Ledger | `qual-runs/PREREG-C6/ledger-c6run1.json` |
| Fingerprint | suffix `c6run1` over `LimitsFingerprint(limits, file bytes)` |
| MaxAttempts (INVOCATION ceiling, global) | 8 |
| MaxInputTokens | 14,000 |
| MaxOutputTokens | 3,000 |
| WallMinutes | 20 |
| HeadroomInputPct | 25 |
| RoleAttemptBudgets | planner 2 · developer 3 · tester 4 · reviewer 2 |
| ReviewerReserve | 2 (guaranteed reviewer tail; non-reviewer refusal bills nothing) |

## Why these numbers (measured, not guessed)

From run5's ledger counters (6/16K/3.5K/20m, stop=max_attempts, 6/15,145/1,595):
- planner ≈ 2.1K input / ≤ 2 invocations
- developer ≈ 5.2K input across ≤ 2-3 invocations (intent-first lane, PRIZM_SUBAGENT_NATIVE_EDIT=1)
- tester ≈ 5.2K across ≤ 4 invocations (2 tool-loop turns + final valid run)
- reviewer reserve ≈ 1.5K expected tail, ≤ 2 invocations
- projected total ≈ 12.5K in < 14K with 1.5K headroom ≥ reviewer reserve

## Pre-registered rules (binding)

1. **Refusal anywhere → final stop.** No amendments, no envelope edits, no resume-by-state-edit. A new attempt requires a new explicit authorization + new tranche id.
2. **Zero fallback/direct-model launches.** Only the gated Prizm multiagent path runs.
3. **Compact reviewer ON** (`PRIZM_REVIEWER_COMPACT=1`, `PRIZM_SUBAGENT_NATIVE_EDIT=1`): first live consumption of the compact reviewer package; if it fabricates or errors, reviewer falls back per gate rules (never fabricates).
4. **Acceptance criteria (independent):** (a) reviewer role actually invoked (ReserveRoleWithID "reviewer"), (b) genuine verdict event recorded, (c) `run.completed` durable projection written, (d) every provider invocation reconciled exactly-once in the ledger (unknown_usage_events == 0), (e) stop reasons mechanical only.
5. **Success ≠ benchmark pass:** verdict content is the reviewer's own; pass/fail of code fitness is the reviewer's call, recorded as-is.

## Harness-capability framing (Ema's question)

This run tests the **Prizm harness**, not the answer quality: budget governance, role attribution, exactly-once accounting, D6 recovery, terminal refusal behavior, independent reviewer authority. The model is the worker; the harness is the thing under test.

## Launch contract

- Binary: D7-branch build `/tmp/prizm-d7` (poc/d7-accounting @ db72d94 — includes limits-file parsing for role budgets + reviewer reserve).
- Env: `PRIZM_EVAL_BUDGET_LEDGER=…/ledger-c6run1.json`, `PRIZM_EVAL_BUDGET_LIMITS=…/limits-c6run1.json`, `PRIZM_EVAL_BUDGET_FINGERPRINT=c6run1`, `PRIZM_SUBAGENT_NATIVE_EDIT=1`, `PRIZM_REVIEWER_COMPACT=1`.
- Fresh fixture repo (no real run ids/paths), synthetic task identical in shape to run5's.
- Evidence goes to `qual-runs/PREREG-C6/` + `.development/evidence/C6-QUALIFICATION-…md`; return package posted with counters + verdict excerpt after the run.
