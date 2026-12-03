# c6run4 Stop Report (MEASURED)

**Run:** run_01M8X9EE86RFF2XXMG45BC3XWE · **Stopped:** TRUE · **Stop reason:** `reviewer_estimate_exceeded` (D9b role-local, named)
**Ledger (sealed):** 7 att / 17,124 in / 1,415 out / 0 unknowns · role_attempts {developer 3, planner 1, tester 2, reviewer 1}

## What was proven (live, billed)
1. **D8 (reviewer token tail reserve)** — tester turn-3 admission refused by `reviewer_token_reserve_needed`; ledger stayed OPEN (no poisoning), refusal billed nothing.
2. **D9a (route-to-reviewer)** — tail-refused tester converted to `tests_skipped` with an objective-carrying handoff; reviewer **entered** (first reviewer entry in any qualification tranche). Event trail: `reviewer_tail_route` retry → tester completed tests_skipped → reviewer role running.
3. **D9b (compact reviewer admission estimate)** — reviewer admitted at 15,110 + 2,500 = 17,610 < 18,000 (the compounding session-mean estimator would have refused: 15,110 ≥ ~18,000 with headroom math). Reviewer turn 1 billed 2,547 in / 462 out — actual input ≈ the D9b estimate (2,500): **the estimate is accurate within ~2%.**
4. **D9b named refusal** — reviewer schema-retry admission projected 17,124 + 2,500 = 19,624 ≥ 18,000 → refused with `reviewer_estimate_exceeded`; ledger sealed cleanly (stopped=true, 0 unknowns), no telemetry drift.

## Why the run did not reach a verdict
Reviewer turn 1 (glm-5.3:cloud) returned `action=final` but failed the reviewer response-shape contract (missing discriminator — the same GLM schema-flake family seen in c6run1/c6run2). The schema-correction retry was then correctly refused by D9b at the envelope ceiling. The verdict content exists only as an unvalidated final; per honesty rules it is NOT counted as a criterion-6 verdict.

## Qualification status
Criterion 6 remains **proven-in-parts, not yet in-register**: D7+D8+D9a+D9b all executed live in one governed run with exact reconciled accounting, but the end-to-end "reviewer verdict → run.completed" needs either (a) one more envelope rung (e.g. 20K) or (b) a model/schema-flake fix. Per the no-fishing rule, the envelope is NOT self-amended; next tranche requires explicit Ema approval.

## c6run3 note
c6run3's durable record was terminally poisoned by D9c (routing handoff missing the required objective — D9 first-pass defect, fixed in code). Backward record surgery was rejected (revision-tracking blast radius); c6run4 was run fresh under the same authorization and envelope. c6run3 ledger kept sealed/stopped (5 att / 14,437 in / 1,046 out as of its final save).
