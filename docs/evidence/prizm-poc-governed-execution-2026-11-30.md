# POC: Governed Multiagent Execution — Evidence Summary (2026-11-30)

> Sanitized tracked summary for review. Raw artifacts (run dirs, durable per-run DBs, ledgers) are local-only and git-ignored by design; this document carries the review-relevant numbers only.

## Scope
Batch 8–12 POC: deterministic budget supervision, exactly-once turn telemetry, immutable fingerprint-bound spend ledgers, native-edit intent lane, durable mutation recovery (D6), compact reviewer package — qualified live on the real Prizm multiagent path with GLM-5.3-flash:cloud.

## Qualification totals (derived from durable ledger files, not channel notes)
- Grand total: **51 attempts / 133,957 input tokens / 25,362 output tokens** across 12 tranches.
- Governed-only: **47 / 123,206 / 23,244**.
- Unmetered exception (disclosed at occurrence, never resumed): run3a — 4 att / 10,751 / 2,118 (ledgers absent because the gate env var was not set; root cause fixed by immutable fingerprint-bound ledgers that fail closed on mismatch).
- Unknown-usage events: **0** across all ledgers. Stop reasons observed: max_input_tokens_projection, max_input_tokens_observed, max_output_tokens_observed, max_attempts, rule-based malformed-intent stop — every stop mechanical, none overridden.
- Channel-reported interim totals during the day contained arithmetic errors; the ledger-derived figures in this document are authoritative and supersede them.

## Proven (durably, in-register)
1. Mechanical budget enforcement (8 distinct stop classes; per-tranche ledgers sha256-recorded).
2. Exactly-once per-turn telemetry under replay (deterministic event ids; live-verified).
3. Immutable, fingerprint-bound ledger limits (mismatched reopen poisons ledger fail-closed).
4. Protocol-safe execution: hash-anchored approvals by name, tree-hash reconciliation, zero duplicate mutations across 10 governed qualification runs.
5. Independent validation: `go test ./...` PASS recorded durably in-run by the tester role (run3d).
6×. D6 recovery chain healed live twice from the tool→final uncertainty pause (host-derived reconciliation without model calls) and the healthy no-heal path proven (turn-1 valid intent).

## Explicitly blocked / pending
- **Criterion 6** (independent reviewer verdict + durable `run.completed` in-register): PENDING — the reviewer never entered any qualifying run. Defect **D7** blocks entry: (a) GLM schema-flake/protocol-merge tax (0–3.6K input per run, unpredictable); (b) each tool-loop turn consumes a full provider attempt (run5 stopped at 6/6 attempts with 15,145/16,000 input used). Fix direction (separate local branch, deterministic workstream): independent bounded limits for role attempts, retries, tool-loop turns, host tool executions, tokens, elapsed time; every provider invocation (continuations incl.) reserves+reconciles exactly-once; polling/approval operations without provider calls consume nothing.
- Reviewer-compact package (`PRIZM_REVIEWER_COMPACT=1`) is built, wired, env-gated; live consumption unproven (reviewer never entered).

## Baseline failures (not regressions at this integration tip)
`internal/sandbox`: TestCanonicalSandboxRootsRejectOverlapAndLinkedParents, TestPeriodicReaperIncludesStaleTaskRoots, TestExportArtifactIsReviewOnlyAndSurvivesSessionClose — reproduced identically at `origin/staging` (3e16b1c). All other packages green at tip 9256559 (94 packages ok; build + vet clean).

## Opt-in flags (all default-off)
`PRIZM_SUBAGENT_NATIVE_EDIT=1` (intent lane + prompt protocol), `PRIZM_REVIEWER_COMPACT=1` (compact reviewer evidence package), `PRIZM_EVAL_BUDGET_LEDGER` + `PRIZM_EVAL_BUDGET_LIMITS` + `PRIZM_EVAL_BUDGET_FINGERPRINT` (supervised spend ledger; absent ledger env = unmetered, disclosed above).
