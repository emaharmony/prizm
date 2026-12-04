# Criterion-6 Qualification — Pre-Registration c6run5 (20K rung)

**Date:** 2026-12-03 ~02:15 EST · **Authorization:** Ema's "yes go ahead" (02:15 EST),
approving the proposed 20K input rung after c6run4 stopped 1,624 tokens short of a
full verdict (`reviewer_estimate_exceeded` on the reviewer's schema-retry admission).

## Fixed envelope (immutable once the ledger first saves)
- Ledger: `qual-runs/PREREG-C6-RUN5/ledger-c6run5.json`; fingerprint `c6run5`
- MaxAttempts 8 · **MaxInput 20,000** (+2,000 vs c6run4 — exactly the observed
  reviewer tail spend; NOT brute-force inflation) · MaxOutput 3,000 · Wall 20m
- Headroom 25% · Roles {planner 2, developer 3, tester 4, reviewer 2}
- ReviewerReserve 2 · ReviewerReserveTokens 2,000 · ReviewerEstimateInput 2,500
- Model glm-5.3:cloud · D9 binary a8f5cb6 (D7+D8+D9a+D9b+D9c armed)
- Compact reviewer on (PRIZM_REVIEWER_COMPACT=1)

## Expected path (c6run4 replay + headroom)
Reviewer r1 (2,547 in) → schema-retry r2 NOW ADMITS (17,124 + 2,500 = 19,624 < 20,000)
→ valid reviewer final → verdict → run.completed = criterion 6 in-register.
Worst honest case: r2 also flakes the response contract → next admission refuses
(named stop, ledger sealed) — same failure mode as c6run4, one rung later.

## Disclosure
Admission projection uses the 2,500 estimate; the retry's ACTUAL input may push the
final billed total to ~19.8–20.1K. The envelope governs admission projections (as in
all prior tranches); this band is disclosed, not hidden.

## Rules: unchanged (refusal→final; gated path only; verdict content as-is;
acceptance = reviewer verdict + run.completed + 0 unknowns + reconciled ledger).
