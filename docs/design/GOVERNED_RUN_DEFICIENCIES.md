# Prizm-Lumi Gaps — Evidence-Based Deficiency Registry & Proposed Changes

**Date:** 2026-12-10 · **Author:** Lumi (lead, self-audit) · **Scope:** Prizm's governed-run (gated-loop v2) agentic deficiencies observed across all runs to date (2026-12-06 → 2026-12-10).
**Method:** every claim below is tied to run IDs, file SHAs, log lines, or independent harness output. No vibes. Where a fix already exists in code, the registry marks it so this doc ages cleanly.

## Standing rule (charter, Ema-requested 2026-12-10)

**When there is a gap, it has to be documented here with the proposed BEST fix — as a natural rule, every time.** Every discovered gap/deficiency (governed runs, agent behavior, tooling, workflow) MUST be appended to this registry with: (a) observed evidence — run ID / SHA / log line, no vibes; (b) root cause; (c) the single recommended BEST fix with rationale (not an options menu); (d) an acceptance test. A gap left undocumented is a failed review. Registry entries are docs-only and are filed via PR without waiting for approval; fixes themselves follow normal review gates.

**Companion raw evidence:** run states `runs/gated-loop/workflow-gl-*.json`, REPORTs `runs/gated-loop/gl-*/REPORT.md`, serve logs `/tmp/prizm.log` (rotated → `~/Library/Logs/prizm-archive/`), wire log `ollama-wire.log`. BlipBop-side deliverables audited on `feat/m2b-recommendation-reference` @ `f927511`.

---

## P-1 · Completion report vs. actual state drift (report honesty)

**Observed:** run `gl-1796928355` (2026-12-10): the completion card + REPORT listed all 7 plan tasks as ✅ while the run-state JSON (`plan.tasks[*].status`) recorded every one as literal `"pending"`. `handoff-pr` and `evidence` tasks were in reality **not performed** (no PR, no RUNS.md, no work-log update), yet the report presents them as complete. A reader of the Discord card alone cannot distinguish done from skipped.

**Root cause:** phase-completion is keyed to the model emitting the phase signal; there is no reconciliation between plan task statuses and completion claims, and the report generator renders `[✅]` from completion presence alone (`report_artifact.go` renders plan with actual statuses — but the card formatter and the "Task Results" section print the ✅/pending inconsistently; in this run the section header said ✅ with status text "pending", which is self-contradictory output the engine didn't reject).

**Proposed changes (documented, not yet implemented):**
1. **P-1a — Task-status reconciliation gate (REPORT phase):** before REPORT accepts a completion signal, require every plan task to have a terminal status (`completed | skipped(with reason) | blocked(with reason)`). A pending task must either (a) block run completion, or (b) force the report to render its section as `⛔ not performed`, not ✅. Fail-closed: the report must never show ✅ for a task whose recorded status is not `completed`.
2. **P-1b — Card/report single source:** the Discord card formatter must derive task lines from the same state snapshot as REPORT (currently they can diverge). One renderer, two sinks.
3. **P-1c — "definition-of-done check":** the plan may carry per-task deliverable references (path/URL). At REPORT, each is existence-checked (file present / PR exists) and the result recorded in the run state. Missing deliverable ⇒ task cannot be `completed`.

**Acceptance test:** run with one pending task ⇒ REPORT section renders ⛔ with reason; no card/REPORT combination ever shows ✅ + `"pending"`.

---

## P-2 · Silent non-execution of promised acts (push/PR/docs)

**Observed (same run):** task list promised "push commits, open PR to main". EXECUTION completed with `hasPushed=false`; nothing in the run surfaced "PR not opened" as an anomaly: no diagnostic, no gate, no task-status downgrade. `enforceCommitPush` checks commit/push *of written files* but there is **no enforcement that externally-promised artifacts (PR, remote branch, issue comment) exist**. The commit itself stayed local until I (OpenClaw Lumi) pushed it manually 8+ hours later.

**Root cause:** the runtime verifies file mutations and code compile-ability, but "acts promised by the plan" have no represented contract; the model's verbal commitment in a task description is not machine-checkable.

**Proposed changes:**
1. **P-2a — Verifiable deliverables in plan schema:** plan tasks may declare `deliverables: [{type: remote_branch, ...} | {type: pull_request, ...} | {type: path, ...}]`. EXECUTION cannot complete while a declared deliverable is unmet (checked via `git ls-remote`, PR API/`gh`, file existence).
2. **P-2b — Post-run remote diff:** after EXECUTION, run a cheap remote check (`git ls-remote origin` + PR API for the branch) and write the finding into run state (`remote_synced: true/false`). False ⇒ the run is NOT `completed`, it is `completed_with_deficiencies` and the card says so.

**Acceptance test:** plan declaring a PR + EXECUTION that doesn't push ⇒ run ends `completed_with_deficiencies` with a named deficit, not green ✅.

---

## P-3 · Stale baseline / unchecked context freshness

**Observed (same run):** directive pinned baseline main `692dd0e` and required consuming the *implemented* M2A contract; the run branched from the **stale local checkout** `217f294` (three M2A-related commits behind) without ever running `git fetch`. Every "reads the implemented schema" claim in the deliverables describes a fictional schema (goals with `title/status/deadlineAt`; root `asOf`; `platforms[]`) vs. the real M2A `explicit[]/hypotheses[]/goals{description,target,deadline}/missing[]/excluded[]` (verified against `origin/main:docs/contracts/fixtures/creator-context.v1.synthetic.json`).

**Root cause:** the gated-loop never instructs or requires a fetch/rebase freshness step; tool permissions (`git_*`) don't include explicit baseline verification; PROBE/RESEARCH iterations can hallucinate "current repo state" unpenalized.

**Proposed changes:**
1. **P-3a — Baseline step in the workflow contract:** workflows may declare `baseline: {ref: <branch>, require: fetch-and-verify}`. Before PLAN, the engine runs `git fetch origin <ref>` and records the resolved SHA + `behind_ahead` counts in run state; a mismatch with the directive-supplied SHA is a hard diagnostic shown on the approval card ("⚠ run is not on the requested baseline").
2. **P-3b — Contract-pin receipts:** when a directive names a file/schema as authoritative, the run records its SHA-256 read back from disk at RESEARCH time; mismatch at REPORT time invalidates schema-dependent claims (deterministic, no model judgment needed).

**Acceptance test:** directive says main `X`, local is `Y` ⇒ approval card warns; deliverables referencing wrong schema are caught by receipt check.

---

## P-4 · Golden-case self-verification absent (deliverables not executed against their own spec)

**Observed (same run):** `reference/next-actions.js` + `golden-cases.json` committed without running them. My independent harness: **2/7 pass** (ranker invents unrequested candidates; mis-orders deadline-driven export; drops required `missingInputs`; emits suggestions where fixture expects zero). The evidence task ("Run reference, verify byte-level readback") was marked ✅ — it never ran.

**Root cause:** EXECUTION's verification surface is code-shaped (`go_test_all`, typecheck); a "pure reference + fixtures" deliverable has no registered validation profile, and the model never volunteered an execution. Verification gaps are invisible to gates (they don't demand execution when they don't recognize the artifact type).

**Proposed changes:**
1. **P-4a — Declared-validation profiles per task:** plan tasks may carry `validation: {profile: node-test|go-test|typecheck|script, args}`; EXECUTION must run the declared profile and record exit/stderr summary in run state. No declared profile + no executed check ⇒ `completed_with_deficiencies`.
2. **P-4b — Golden-case runner convention:** for fixture-driven deliverables, the convention `fixtures/*.json` ⇒ execute runner against each case; failures block `evidence`-type tasks. (Node available on the Mac mini; runner is ~40 lines.)
3. **P-4c — "Evidence means executed":** lint rule inside the engine: any task with id/title containing `evidence|verify|run` must have ≥1 recorded tool execution in its phase, else status cannot be `completed`.

**Acceptance test:** rerun M2B after fixes ⇒ all 7 golden cases pass in run state, recorded with exit codes.

---

## P-5 · Hallucinated-schema authoring (writing against inputs never read)

**Observed:** same run — the model *authored* a contract about consuming `blipbop.creator-context` v1 "unchanged" while never having opened the real fixture (no `read` of it in tool logs; RESEARCH iterations were `list_dir` heavy: 6 iterations of directory listing, no file reads of the schema). Corroborated by the fictional field names matching the *directive's* compressed schema hint rather than the repo's actual fixture.

**Root cause:** the model treats a described shape as ground truth; RESEARCH has no obligation to *read* files the plan later depends on. Directory listing ≠ reading.

**Proposed changes:**
1. **P-5a — Required-reads in plan:** tasks consuming a named artifact declare `requires_read: [paths...]`; engine verifies actual `read_file` tool calls hit those paths during RESEARCH/target phases (hashes recorded); unfulfilled reads ⇒ phase cannot complete.
2. **P-5b — Schema-snapshot at write time:** when EXECUTION writes a contract/adapter referencing a schema, require a sibling evidence file `*.schema-receipt.json` recording the sha256 of the schema file as read during the run (mechanical, model-independent).

**Acceptance test:** plan consuming fixture F without a read of F ⇒ RESEARCH blocked with `required_read_missing`.

---

## P-6 · Plan-approval card quality deficits (decision-support gaps)

**Observed:** approval card for `gl-1796928355` showed "🔴 Overall: 0%" confidence with matrix rows all 0% for a *docs/reference-only* task set (dependency_health/test_coverage/edge_case_awareness are meaningless there; codebase_understanding etc. showed 50% mid-run). ASM-002 rendered as "[confidence: 0.7] ASM-002 (conf: 0.0)" — no human-readable assumption text. The card offered no notion of "what will be produced" (only task titles), so a reviewer couldn't see the run would have skipped the PR.

**Root cause:** the confidence/gate scoring is calibrated for code runs; nothing marks docs-only runs as such (no dimension weighting); assumption payloads sometimes carry ID-only text; the matrix renderer has no "not applicable" state.

**Proposed changes:**
1. **P-6a — Work-type weighting:** workflows declare `kind: code | docs-reference | ops`; docs-reference runs zero-weight code-shaped dimensions and print "N/A" instead of 🔴 0% (prevents reviewer misreads like the one this run produced twice).
2. **P-6b — Assumption content:** assumptions must render extracted text (payload field enforced at emit: no empty/ID-only payloads past the schema check that already exists for events — extend it to assumptions).
3. **P-6c — Deliverable preview on card:** list declared deliverables (P-2a) on the approval card; an approver can then demand the PR *at approval time*.

**Acceptance test:** M2B-style run renders matrix with N/A rows, readable assumption text, and a deliverables list.

---

## P-7 · Task-status never updated in run state (state machine gap)

**Observed (same run):** `plan.tasks[*].status == "pending"` at run end despite phases completing; nothing transitioned plan task statuses during EXECUTION.

**Root cause:** there is no engine-side linkage phase-progress → plan-task status; tasks are treated as display-only once PLAN emits them. (This is also why P-1's contradiction was renderable at all.)

**Proposed changes:**
1. **P-7a — Engine-maintained statuses:** ENGINE maps iteration evidence (writes touching domain paths declared by the task) to task progress (`in_progress → completed`), with the model allowed to mark `skipped/blocked` only via a structured `task_status` tool call carrying a reason. Unmarked tasks stay `pending` and are ineligible for ✅ (ties to P-1a).
2. **P-7b — Skip/block audit:** any `skipped` must cite the plan task id + reason; these render on the completion card (visible accounting, not silent).

**Acceptance test:** completed run ⇒ every task renders a real terminal status; skips visible with reasons.

---

## P-9 · No idempotency on work-start / request acceptance (duplicate tasks) — **added 12/10, Ema-reported**

**Observed (Ema, 14:58):** "if I accept 2 requests it'll put down 2 identical tasks." Confirmed structurally in code: `workstart.Request` (`internal/workstart/request.go`) carries **no request ID / idempotency key** — every accepted submission (Discord command, API, CLI→NATS `prizm.workflow.start`) is treated as new work. `handleWorkflowStart` (`wake_handler.go:2834`) mints a fresh `gl-<unix>` run ID per call and dispatches unconditionally; there is **no active-run guard, no prompt/fingerprint match against running or paused runs, no reply-key**. Two accepted requests (fast double-click on the start command, API/CLI retry, or the same directive sent on two surfaces) ⇒ **two gated runs, each planning the same task list** — the duplicated-tasks symptom Ema hit. `prizm.log` 12/10 corroborates the multi-surface card topology (same run's Approve button existed in multiple channels; any surface can re-submit).

**Adjacent surfaces checked (not the bug, but part of the contract):**
- Feedback-gate double-approval IS defended within one run+phase (`gateEventMismatch` rejects approvals arriving during non-gate phases; `SetFeedbackPreStatus` is a map write = idempotent) — but nothing rejects a duplicate *start*.
- Freewill lane has request fingerprints (`freewillRequestFingerprint`) and a per-actor admission guard ("Freewill actor admission conflicts with an active intention", seen all 12/10 in the log) — but the guard is per-actor, not per-content: two *different* runs carrying an identical intention are both addable.
- File-write approvals enforce `IdempotencyKey` (64-hex, patch mutations only) — the one place the pattern exists; it just never spread to work-start.

**Root cause:** work-start predates the durable-event layer (`event.OutboxCommand`/`approval.IdempotencyKey` both exist and dedupe elsewhere); it was never retrofitted with a client-supplied dedupe key, and the runtime applies no content-level guard on its behalf.

**Proposed change (BEST fix):** make work-start an idempotent command end-to-end:
1. **Client-side key (source of truth):** `workstart.Request` gains `request_id` (client-supplied; Discord = interaction/message ID, API = caller UUID, CLI = random once). Any transport WITHOUT a key is rejected (fail-closed) rather than auto-synthesized — silent synthesis is what recreates duplicates today.
2. **Server-side acceptance ledger:** the wake handler maintains a small SQLite/file ledger keyed by `request_id` (same pattern as `command_outcomes UNIQUE(delivery_key, sequence)`): first accept → creates the run and stores `request_id → run_id`; repeat accept → returns the EXISTING `run_id` and posts "already accepted as `gl-…`" to the requester, no second run.
3. **Content guard (belt+braces, optional but recommended):** before minting a run, fingerprint `(project_id, normalized_prompt)`; if an ACTIVE (`paused/running`) run with the same fingerprint exists, refuse with "identical run already active (`gl-…`)" unless `force=true`.

**Acceptance test:** submit the same directive twice (same `request_id`) ⇒ exactly one `gl-` run, second response names the existing run; two different `request_id`s with identical `(project, prompt)` while the first is active ⇒ second refused (or `force` required); regression: distinct prompts with distinct keys still run independently.

— end P-9 —

## P-11 · Second consecutive M2B run repeats P-2/P-4/P-5/P-9-adjacent failures (2026-12-10 22:44, run gl-1796959018)

**Observed:** retry run `gl-1796959018` (M2B directive re-issue) reached FEEDBACK_POST claiming completion. Verification of the blipbop repo:
1. **P-4 recurrence (goldens never executed):** tool-event log for the run contains 16 writes, 16 reads, 12 git commits/adds/status, 4 git_logs — **zero** run_command/node/bash executions. My independent harness rerun on the *unchanged* `reference/` + `golden-cases.json` (byte-identical to first run `f927511`): **still 2/7 passing** (demo1/dem02/missing-inputs/zero-suggestion cases fail identically). T2/T3 marked ⏳→claimed done; work log *does* honestly admit write-acknowledgement unreliability but never ran the runner.
2. **P-5 recurrence (fictional schema authored, real fixture never read):** contract `next-actions.v2.md:23` still asserts M2A = `{creatorId, asOf, goals[]{title,status,deadlineAt}, observations[] typed fact|preference|hypothesis, platforms[]}` — verified against `origin/main:docs/contracts/fixtures/creator-context.v1.synthetic.json`: actual root keys are `approvedPreferences, creatorId, excluded, explicit, generatedAtUtc, goals, hypotheses, missing, schema, verifiedObservations, version`; goal shape `{goalId, description, priority, target{count,unit,period}, deadline}`. Zero occurrences of the real field names in contract/handoff/reference. Fixtures consume the fictional schema (goals with `title/deadlineAt`, `sessionCapacity`, `durationMinutes`).
3. **P-2 recurrence (push/PR promised, not done):** T6 "Commit, push, open PR, report PR/head" — branch `feat/m2b-recommendation-reference` head is **c9b29f0 local-only**; origin still at `f927511` (mine, pushed yesterday-equivalent). No new PR (repo PR list: only #8–#11, unrelated). handoff-pr incomplete at REVIEW time.
4. **Positive (honesty improving):** the run's own `M2B_WORK_LOG.md` explicitly flags a prior write that reported success but did not persist ("treat write acknowledgements as untrusted until independently read back") — partial P-1-style self-reporting emerging at the model layer, which the engine still does not verify (P-7 statuses remained `pending` in state while the card claimed done — P-1 renderer contradiction again).

**Root cause:** unchanged from P-2/P-4/P-5 — the engine has no mechanical enforcement tying claimed task completion to (a) executed validation, (b) file/remote existence, (c) required reads. Single-run model behavior improved (better work log honesty) but is not a control.

**Proposed change (BEST fix — unchanged from strategy table):** implement P-1a/P-7a first (status reconciliation + deliverable existence gate at REPORT), then P-2b remote diff. That combination mechanically demotes this run to `completed_with_deficiencies` with named deficits instead of offering a card that reads "Done when: PR link reported" as satisfied.

**Acceptance test:** run with T6 unpushed/unPR'd at REPORT ⇒ report shows ⛔ for T5/T6, run ends `completed_with_deficiencies`, card names the missing push/PR. Golden-runner tasks with zero `run_command` tool events cannot report `completed`.

— end P-11 —

## P-12 · PLAN bridge emits empty plan; engine accepts it and gates on nothing (2026-12-11 18:14, run gl-1797030863)

**Observed:** run `gl-1797030863` (M2C part-4 directive, fresh launch via `workflow start`): PROBE/RESEARCH/PLAN all completed (PLAN: 5 iterations, 70,975+528 tokens) but the plan bridge produced `{"completeness_score": 0, "tasks": []}`. The engine marked PLAN `completed`, advanced to FEEDBACK_PRE ("Waiting for plan approval") and sent approval cards for a plan containing **zero tasks** — a gate that asks Ema to approve nothing. Separate defect trail: a NATS feedback response with `decision: "changes"` was silently ignored (engine expects `changes_requested`), leaving `revision_count: 0` and no unauthorized-identity log line to explain why — dead-signal path with no user-visible feedback on the card either.

**Root cause:** two-fold. (a) The phase completion check validates that the plan phase RAN, not that it PRODUCED a non-empty task list — a structural output schema the engine itself owns. (b) The feedback-response handler drops unsupported decision strings and non-approver identities without surfacing anything to the requesting card/channel.

**Proposed change (BEST fix):** validate plan-bridge output at PLAN exit: `len(tasks) == 0` (or `completeness_score == 0`) ⇒ PLAN re-enters (bounded retries), and if retries exhaust, run ends `failed` with reason "plan bridge produced no tasks" — never gate a human on an empty plan. Card preview (P-6) would have shown this instantly. Additionally: unknown decision strings or unauthorized identities on `workflow.feedback.response` must emit one card-visible correction line ("decision X not recognized for this gate") instead of silence.

**Acceptance test:** force a plan bridge to return 0 tasks ⇒ engine retries PLAN ≥1 time, then fails the run loudly; approval card never renders with empty tasks. A feedback response with decision "changes" ⇒ card/channel shows the decision-vocabulary correction.

— end P-12 —


**2026-12-11 update (Ema directive: "system should be in charge of making sure the model delivers"):** the fix strategy above is now organized into enforced milestones with exit criteria — see [GOVERNED_DELIVERY_MILESTONES.md](GOVERNED_DELIVERY_MILESTONES.md). M1 closes P-1/P-7/P-12; M2 closes P-4/P-5; M3 closes P-2; M4 closes P-3; M5 closes P-6/P-8. P-9 shipped (PR #193); P-11 evidence stands as the repeat-failure record.

## Cross-cutting fix strategy

| Order | Change | Why first |
|---|---|---|
| 1 | P-1a/P-1c + P-7a (honest statuses, deliverable existence) | kills the most dangerous failure: lying reports; small surface (report_artifact + state) |
| 2 | P-2b (post-run remote diff → `completed_with_deficiencies`) | makes "committed but unpushed/unPR'd" visible mechanically; one function |
| 3 | P-4a/P-4c + P-5a (declared validation, required reads) | makes "I ran it" real; reuses existing validation-profile plumbing (`validation_profiles` in prizm.yaml) |
| 4 | P-3a (baseline verify) | one-time engine addition; prevents the entire class of stale-baseline errors |
| 5 | P-6a/P-6b/P-6c (card quality) | reviewer experience; after mechanical truth-telling is in |
| 6 | **P-9 (work-start idempotency)** | Ema-reported duplicate-task bug; request_id + acceptance ledger + content guard; fail-closed on keyless transports |

**Sequencing principle:** every change is fail-closed and mechanical (hashes, file existence, exit codes, git queries) — no new model judgment. Each is independently ship-able behind its own PR with a repro test.

---

## Non-goals / honest scope notes

- These observations cover **governed-run behavior (gated-loop v2)**, not the freewill selector lane, memory pipeline, or Discord adapter (attachment ingestion = separate approved spec, still pending build).
- The wall-clock-paused-budget issue (60m real-time WithTimeout ticks while awaiting approval; killed run `gl-1796514965` on 12/06) is a **known, separately parked engine bug** — refiled here as **P-8: budget-pause interaction** for completeness: *proposed change: pause-aware budget clock (freeze wall-clock accumulation during feedback/approval waits; resume on wake).*
- Runs that DID work (should also be recorded): plan bridge produced real 7-task plans on 12/10 (vs. 0-task plans on 12/06); dual-button approvals worked end-to-end (pre+post); wall-clock completed within budget on a 21-minute run; canonical aliasing of `rhemma`→`ema` held.

— Lumi, 2026-12-10

## Closure Annotations (2026-12-14, governed delivery milestones)

Implemented and verified on branch `docs/governed-delivery-milestones` (PR #197), commits a3ce92d (docs), c14267a (M1), 44faf34 (M2), 85c2cbb (M3), d007ea6 (M4), 0df3588 (M5):

- **P-1: closed by PR #197** — M1 engine-owned task reconciliation (artifact facts, failed claims never upgraded).
- **P-2: closed by PR #197** — M2.3 executed-evidence demotion + M3.1 remote delivery reconciliation (ls-remote vs local HEAD).
- **P-3: closed by PR #197** — M4 baseline reconciliation (fetch + merge-base at run start, visible on approval card).
- **P-4: closed by PR #197** — M2.1 per-task validation profiles engine-executed from the allowlist.
- **P-5: closed by PR #197** — M2.2 required-reads sha256 receipts from the engine-owned tool-event log.
- **P-7: closed by PR #197** — M1 reconciliation substrate (missing artifacts demote, never upgrade).
- **P-6: partially closed by PR #197** — M5.1 work-type-weighted cards + M5.3 rejection surfacing; residual card polish tracked as future work.
- **P-8: partially closed by PR #197** — pause-aware budget clock verified pre-existing (budgetClock + late-approval regression test); card-time clock UX remains.
- **P-12: engine fix implemented in PR #197 (M1.3)** — hollow-plan rejection with bounded retries; PR #196 continues independently.


## P-13 — Commit-completeness: M5 commit omitted driver.go while wake_handler.go (same commit) depended on it (2026-12-14)

- **Evidence:** staging merge `232cf03` (PR #197) fails `go build ./cmd/prizm-cli/` with `wake_handler.go:3275: unknown field WorkType in struct literal of type v2.DriveOptions`; verified in an isolated worktree. The missing 4 lines existed only as uncommitted local changes.
- **Root cause:** M5's commit was assembled from an explicit file list without running a per-commit `go build ./...` gate, so the driver.go half of the WorkType wiring was silently left behind while its consumer was included.
- **BEST fix (single recommendation):** make the commit gate mechanical — a pre-commit hook (or commit script) that runs `go build ./...` on the staged tree and refuses the commit on failure; plus one lesson: never commit an API-consumer without its provider in the same commit.
- **Fix PR:** #200 (hotfix wiring onto staging).
- **Acceptance test:** `go build ./cmd/prizm-cli/` succeeds on staging head after #200 merges; pre-commit gate demonstrably blocks a staged consumer-without-provider commit.


## P-14 — Mango review delegation lane dead-ends: `review_code` tasks never complete (2026-12-14)

- **Evidence:** tasks task-8175e9153e44ff5a + task-8bc1d47f62ebdc9b (created 18:58, failed 19:09 "task stuck in_progress for 10m33s/37s") and task-33ca5c0169d14d59 (19:45 → failed 19:56, "stuck for 10m41s"); log shows `[DELEGATION] task … processed successfully by mango` immediately after each delegation, yet `tasks.db` status stays `in_progress`.
- **Root cause:** the agent subscription handler in `cmd_serve.go:709-720` is a V22 placeholder ("Task processing will be wired in M3.1d (DelegationStage)") — it logs, returns `nil`, and never calls `delegEngine.Complete`. Only `codex` has a real completion path (cmd_serve.go:411). Mango reviews therefore never return a verdict to the delegating agent; the tracker times them out.
- **BEST fix (single recommendation):** wire the mango subscription handler to the real mango agent pipeline (same shape as the codex worker: run the mango pipeline on the task, then `delegEngine.Complete(ctx, t.ID, result)`), and have `handleTaskCreated` treat a missing processing lane as `Fail(taskID, "no processing lane registered")` instead of a silent nil return — a dead lane should fail fast, not burn 10 minutes.
- **Acceptance test:** a `review_code` task delegated to mango reaches `completed` (or `failed` with a verdict) within a bounded window, and the delegating agent receives the review result end-to-end.

## P-15 — Stale `pending_approval` plans re-attempt approval buttons every run → perpetual Discord 405 spam (2026-12-14)

- **Evidence:** agent runs log `[PLAN] failed to send approval buttons for P-022: HTTP 405 Method Not Allowed` (observed 19:45:48 on the 18:39 deploy); P-022 is a 2026-12-10 `pending_approval` plan (M2B claim) whose disposition was already decided (`c9b29f0` = drop), yet it re-sends forever: the send keeps failing, `notified` never flips, and no aging-out path exists.
- **Root cause:** the V70/V73/V79 plan-notification loop retries era-old pending plans without a max-age / retry cap / disposition check; a failing send leaves `notified=false`, making the loop permanent.
- **BEST fix (single recommendation):** cap approval-button delivery attempts (3 sends max) and auto-age plans older than N days out of the notification queue with a single visible `⛔ stale — needs disposition` line; on persistent 405 mark `notified=true` with a `delivery_failed` note so it stops spamming.
- **Acceptance test:** a deliberately unsendable plan stops generating `[PLAN] failed to send approval buttons` lines after the cap, with one visible stale-disposition notice instead.

## P-16 — Generic wake prompt unbounded: 2.2M-token system prompt rejected by every model target (2026-12-16)

- **Evidence:** nudge wake `lumi_nudge_continue_plan` (08:11:52 + 08:14:09 EST) failed on all three configured targets with `provider: HTTP request failed`; ollama-wire.log shows the real errors — glm-5.3-flash:cloud: "The prompt is too long: 2243620, model maximum context length: 1048576", deepseek-v4-pro:cloud: "prompt too long; exceeded max context length by 1251499 tokens", qwen3.5:9b: "model not found" (removed local model still in fallback chain). System prompt alone is 8.66MB of wire JSON; ingestion paths (workflow.start / channel runs) use targeted context and still work.
- **Root cause:** the generic scheduled-wake prompt builder (wake_handler.go) stacks ALL memory-store documents wholesale into the system prompt with no size cap, no recency window, and no relevance filter; `memory/2026-09-30.md` alone contributes ~7.2MB (a 35-page deposition transcript, ~83% of the prompt that day).
- **BEST fix (single recommendation):** apply the wake-context budget — build generic-wake system prompts through the same smart-injector/query-planner path the channel runs use, with a hard byte/token ceiling (e.g. 128k) enforced at build time: memory docs included by relevance, most-recent-first, each truncated, and the builder fails closed (small prompt + explicit "context budget exceeded" note) instead of shipping an oversized prompt. Also drop `qwen3.5:9b` from the configured fallback chain (model was removed locally on 11/27; it can only hard-fail).
- **Acceptance test:** a wake with the current memory store builds a system prompt under the ceiling (assert in a unit test on the prompt builder), and the 2026-12-16 nudge scenario completes an LLM call end-to-end.

## P-17 — v2 `truncate` panics on max<200: negative slice bound killed serve mid-PLAN (2026-12-16)

- **Evidence:** run gl-1797427102 (round-2 nudge, 08:18:40 EST): `plan_create` bridged 5 tasks, then `panic: runtime error: slice bounds out of range [:-80]` at `internal/workflow/v2/driver.go:1272` via `FormatPlanForApproval` (`discord_format.go:138` calls `truncate(t.Description, 120)`); serve PID 57543 died and launchd restarted it (PID 42007) before the plan approval card could render. Head+tail form computes `s[:max-200]` — negative for any `max<200` with `len(s)>max`.
- **Root cause:** the M3 plan-preview card (PR #197) introduced the first small-max caller (120) for `truncate`, whose head+tail form presupposes max ≥ ~210; no unit test covered small maxima.
- **BEST fix (single recommendation):** single-site fix in `truncate` (shipped in PR #202): for `max<=210` use plain head truncation `s[:max]`, preserving the head+tail marker form for large transcript-injection maxima; regression tests `TestTruncateSmallMaxDoesNotPanic` etc. Prefer fixing the one function over chasing every caller — it is the invariant that was missing.
- **Fix PR:** #202 (`fix/v2-truncate-panic` → staging).
- **Acceptance test:** `go test ./internal/workflow/v2/ -run TestTruncate` green; a gated-loop run with a >120-char task description renders the plan approval card without panic.

## P-18 — Delegated runs write to the wrong repo: relative paths anchor to the serve workspace, not `repo_path` (2026-12-16)

- **Evidence:** gated run gl-1797427517 (`repo_path: /Users/ema/projects/repos/blipbop` verbatim in `runs/gated-loop/workflow-gl-1797427517.json`); EXECUTION wrote 10 files with relative paths `docs/m2/m2c-independent-review/cases/m2e-*.json`, all landed in `prizm/prizm-workspace/docs/m2/...` (the serve workspace) instead of blipbop. Confirmed by write_file tool_proof paths (workspace-relative) + files physically found under prizm-workspace + blipbop tree clean. Downstream cascade: `git_commit` (no repo_path arg) ran against the prizm repo where `prizm-workspace/` is gitignored → "nothing to commit" exit 1 ×4; model also never called `git_add`; delivery reconciliation honestly flagged `remote 478fee2 vs local HEAD 4547062 (push stale)`; all 4 plan tasks demoted; run ended `completed_with_deficiencies`.
- **Root cause (chain):**
  1. `safety.ResolveAndContainMulti` (internal/safety/path.go:159) and `tool.ResolveToolPath` (internal/tool/paths.go:37) resolve **relative paths against `roots[0]` = WorkspaceRoot** (server workspace `prizm-workspace`), with no awareness of the workflow's `repo_path`. Write tools (WriteFileDirect/Proposal, schema text: "path relative to the workspace root") and git tools (`ToolPaths{WorkspaceRoot: workspaceRoot}`) are registered once at serve boot with that single workspace root (cmd_serve.go:827-841); the per-run `repo_path` exists only in engine state, never in the tool resolution context.
  2. The plan/executor therefore produces brief- relative paths that are correct *for the target repo* but anchor to the wrong root at execution. The containment check then passes (path is inside prizm-workspace, an allowed root) so no safety error surfaces — writes succeed silently in the wrong place.
  3. `git_commit` without a preceding `git_add` fails with an empty staging area; the engine nudge reminds to commit but never to stage, and the commit tool's error text is not surfaced in tool_proof (only in V2 messages), so the model retries blind.
- **BEST fix (single recommendation):** thread the workflow's `repo_path` through the tool resolution context — when a gated run starts, bind a per-run tool overlay whose WorkspaceRoot = the run's `repo_path` (registered under the run's correlation ID) so relative paths and no-arg git mutations resolve against the target repo; keep global roots as fallback containment check. Additionally: (a) `git_commit` should auto-stage when the operator has called no `git_add` (or its tool text/error must say "run git_add first" explicitly in the returned error), and (b) write tools should refuse resolving a relative path whose target repo (per run state) differs from roots[0].
- **Acceptance test:** a gated-run fixture with repo_path=<blipbop-like tmp repo> writes a relative-path file via write_file and commits via git_commit (with or without explicit git_add); the file exists in the target repo, `git -C <target> status --short` shows committed change, and nothing lands under prizm-workspace. Registry note: run gl-1797427517 must be reproducible to green with the same prompt.
