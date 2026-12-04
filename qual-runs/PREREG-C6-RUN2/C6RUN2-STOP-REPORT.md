# Criterion-6 Qualification — c6run2 STOP REPORT (honest)

**Date:** 2026-12-02 22:05 EST · **Status:** STOPPED, NOT QUALIFIED. Criterion 6 remains OPEN.
**Zero unknown-usage events; ledger left OPEN (stopped=false) — D8 did exactly its job.**

## Envelope (immutable, as approved)
8 att / 18K in / 3K out / 20m · roles {p2,d3,t4,r2} · ReviewerReserve 2 (attempts) ·
ReviewerReserveTokens 2,000 (D8, NEW) · fingerprint c6run2 · binary @ 9623be1.

## Measured consumption at stop (ledger + logs, reconciled exactly)
| Role | Attempts | Notes |
|---|---|---|
| planner | 1/2 | one-shot plan_ready |
| developer | 3/3 | read_file + valid apply_patch_proposal (slightly different shape than the prereg plan but functionally correct; approved + applied via the pause) |
| tester | 2/4 | search_files + read_file; turn 3 REFUSED |
| reviewer | 0/2 | never entered |
| totals | 6/8 | in 14,976/18,000 · out 1,187/3,000 · 0 unknown |

## What D8 PROVED live (the win)
- The tail refusal fired role-locally: refusal was free, telemetry recorded
  (`reviewer_token_reserve_needed`), and the **ledger stayed OPEN** — in c6run1 the
  equivalent moment POISONED the ledger globally (`max_input_tokens_projection`,
  stopped=true). D8's ordering fix (reserve check BEFORE the global projection stop)
  is confirmed live.
- Exactly-once reconciliation held across run→pause→approve→resume without unknowns.

## Why the run still stopped (D9, structural, now precisely characterized)
The tester's 3rd tool-loop turn was refused at in 14,976 + est 3,120 = 18,096 > 18,000.
D8 protected the reviewer's tail — but the gate refusal surfaces as
`SafeFailureError{budget_exhausted}`, which the durable runtime (by design since B11,
documented D5) treats as TERMINAL for the whole run. The reviewer — the role the tail
was protected FOR — never gets a turn. Two coupled findings:
1. **D9a (routing):** a role-local tail refusal should signal the durable runtime to
   route to the reviewer (tests outcome: not executed / reserve-engaged) instead of
   terminal exhaustion. The reviewer is the only role that can spend the tail.
2. **D9b (projection):** the admission estimator (session mean × 1.25 per call)
   compounds with each tool turn; at the refusal point the same math blocks the
   reviewer itself (14,976 + 3,120 = 18,096 ≥ 18,000). Reviewer entry needs a
   role-specific estimate (the compact-reviewer package ≈ 2-2.5K — the prereg already
   budgeted for it) via the existing FinalizationProjection pattern rather than the
   session-mean estimate. Raw growth-curve: c6run1 12.5K@5att, c6run2 15.0K@6att +
   tester-unfinished — envelope inflation alone (22K+) would "fix" this only by
   over-authorizing; the deterministic fix is D9a+D9b.

## Cost honesty
c6run2 spent 14,976 in / 1,187 out across 6 invocations, all ledgered, 0 unknowns.
c6run1+run2 combined qualification spend this session: 27,514 in / 2,337 out.
No further live calls made after the stop; ledger sealed open (no poison).

## Recommendation (for Ema's decision, NOT self-authorized)
Build D9 (a+b, deterministic, fixture-testable) on the D7/D8 branch:
a) gate refusal carries role-intent; durable runtime routes to reviewer when the
   tail is intact and no non-reviewer admission remains;
b) reviewer admissions project with the compact-package estimate (role-specific
   admission estimate override, persisted in limits as `reviewer_estimate_input`),
   instead of session-mean compounding.
Then c6run3 = fresh tranche, SAME 18K envelope (no fishing), D9 in place. Expected:
tester refusal at ~15K routes to reviewer; reviewer enters at ~15.0K + compact 2.5K
within 18K; verdict + run.completed → criterion 6 finally provable.
