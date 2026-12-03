# c6run5 Stop Report (MEASURED)

**Run:** run_01M8XC8QTXP6PFM2WKFPYG1RSP · **Stopped:** TRUE · **Stop reason:** `max_attempts` (8/8 consumed by the reviewer schema-retry ladder)
**Ledger (sealed):** 8 att / 19,891 in / 2,317 out / 0 unknowns · role_attempts {developer 3, planner 2, reviewer 2, tester 1}

## What happened
1. Route machinery executed cleanly again: tester → D8 tail-reserve refusal → D9a route → reviewer entered (2nd consecutive tranche with live D7+D8+D9a+D9b).
2. Reviewer r1 (2,551 in / 532 out): `action=final`, valid JSON, 6/6 required keys present — but failed the strict decode: `invalid_field_type` (role_schema). Schema-correction feedback sent back.
3. Reviewer r2 (2,639 in / 399 out): same failure, same code. Feedback re-sent.
4. r3 scheduled → admission refused (attempts 8/8 + D9b projection) → sealed `max_attempts`. The retry ladder paused mid-backoff and required an extra resume tick to surface the refusal — noted as minor UX, not a safety issue.

## The decisive finding (three tranches of evidence)
- **The bottleneck is the reviewer response contract vs glm-5.3's output style, NOT the budget machinery.** glm-5.3-flash:cloud flaked reviewer schemas (c6run1), glm-5.3:cloud 753B ALSO flakes it — 3/3 reviewer finals emitted an `invalid_field_type` despite canonical per-field feedback. The developer/tester/planner eventually satisfy their contracts; only the reviewer contract consistently fails.
- The plan envelope was sufficient: at 20K the retry ADMITTED under D9b (17,252 + 2,639 = 19,891 < 20,000) — D9b's estimate kept the tail protected while allowing retries. Budget math is no longer the blocker.

## Paths forward (need Ema decision — see channel)
1. **Schema probe** (cheap, ~1–2K tokens): run glm-5.3 once with the exact reviewer prompt outside the gate, diff its raw JSON against the contract, fix either the decode coerce or the prompt example. Diagnostic, not a qualification tranche.
2. **Decode-side tolerance**: coerce common near-miss shapes (e.g. decision string→enum check) in the strict decoder — deterministic, testable, no model involvement.
3. **Different reviewer model axis** (e.g. qwen3.5/cloud-class) for the review role only.

## Qualification status
Criterion 6 remains **proven-in-parts, not in-register**: routing + tail protection + compact estimate all live in one governed run across two consecutive tranches; the missing ingredient is ONE valid reviewer final. No envelope fishing: the 20K rung was spent on real reviewer turns, visible in the ledger.
