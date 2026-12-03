# Criterion-6 Qualification — c6run1 STOP REPORT (honest)

**Date:** 2026-12-02 · **Status:** STOPPED, NOT QUALIFIED. Criterion 6 remains OPEN.
**Zero unknown-usage events; every stop mechanical; ledger intact.**

## What ran

- Envelope (pre-registered, immutable): 8 attempts / 14K input / 3K output / 20m,
  `RoleAttemptBudgets{planner:2, developer:3, tester:4, reviewer:2}`, `ReviewerReserve 2`.
- Fixture: fresh qualrepo (`/tmp/prizm-c6run1/qualrepo` @ f3b851f) — slugify double-dash bug,
  same class as run5. Failing test verified pre-run (`a--b` vs `a-b`).
- Binary: D7 branch build (poc/d7-accounting @ db72d94 — includes a **new wiring commit**
  that lets the eval-budget limits file carry `role_attempt_budgets` + `reviewer_reserve`;
  parsing only).
- First launch (run1) failed pre-provider on agent-profile binding (my config lacked
  role capabilities; **0 tokens billed**, ledger untouched). Fixed config;
  re-launched as run2 — note: this used **no budget** (attempts stayed 0).

## Measured consumption at stop (ledger + turn log, reconciled exactly)

| Role | Attempts | Input tok | Notes |
|---|---|---|---|
| planner | 1/2 | 2,217 | one-shot final, plan_ready |
| developer | 3/3 | 7,979 | read_file ×1; 2 schema-flake unrecognized turns (D7 model-flake tax again, ~1.9K extra input); valid apply_patch_proposal on turn 4 |
| tester | 1/4 | 2,342 | read_file turn, then REFUSED |
| reviewer | **0/2** | 0 | never entered |
| **total** | 5/8 | **12,538** | output 1,150/3,000 |

Stop reason: `max_input_tokens_projection` (budget gate: observed 12,538 + in-flight
tester reservation projection ≥ 14,000 input ceiling). Mechanical, honored.

## What this proves (REAL progress, in-register)

1. **D7 separated accounting works live**: role_attempts ledgered per-role exactly
   (planner 1, developer 3, tester 1), zero unknown-usage events, exactly-once
   reconciliation held across the pause→approve→resume boundary (D2/D6 fix held:
   fingerprint-matched reopen after approval + resume).
2. **Reviewer reserve + role ceilings engaged in the right direction** — the run was
   NOT lost to model-flake attempts this time: the global attempt ceiling (8) had 3
   spare; the failure is now the **input-token ceiling itself**, not the attempt
   budget. D7 moved the failure vector from attempt accounting to token accounting.
3. Approval flow (pause → approve → resume) worked end-to-end under the gate.

## The finding (D8, deterministic, small)

`ReviewerReserve` protects **attempts** but not **input tokens**. The reviewer is the
most expensive role (was 31K in the clean-run baseline; ~1.5-2K compact). With the
global input ceiling shared by all roles, a chatty developer/tester can consume the
token budget and the reviewer still never enters — c6run1 is exactly that shape
(developer burned 2 extra schema-flake turns ≈ 1.9K, leaving < 1.5K).
Deterministic fix options (NOT implemented yet — needs Ema's decision):
a) `ReviewerReserveTokens` symmetric to `ReviewerReserve` (reserve a token tail);
b) per-role input token budgets mirroring `RoleAttemptBudgets`;
c) keep single token pool but count reviewer-in at reservation time.

## Why I am NOT amending the envelope myself

Pre-registered rule #1: refusal anywhere → final stop; a new attempt requires a new
explicit authorization. This report is that request.

## Proposed re-run (c6run2, awaiting Ema)

Same everything, one change: **input ceiling 14K → 18K** (covers measured 12.5K +
reviewer ~2.1K + 3.4K headroom) **plus option (a) ReviewerReserveTokens=2000**
implemented first (deterministic, ledger-persisted, fixture-tested). Expected total
≈ 15.1K in / 5 attempts — within 18K with real margin. Fingerprint `c6run2`.

**Cost honesty: c6run1 spent 12,538 in / 1,150 out across 5 provider invocations,
all ledgered.** Criterion 6 remains blocked; the blocker is now precisely characterized
and the fix is one small deterministic feature + one re-run.
