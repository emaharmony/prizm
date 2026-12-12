# Governed Delivery Milestones — making the system enforce model delivery

**Date:** 2026-12-11 · **Author:** Lumi · **Sponsor directive:** Ema, 2026-12-11 19:29 EST:
*"set milestones to fix Prizm. The system should be in charge of making sure the
model delivers. The model does the hard labor."*

**Doctrine:** every milestone converts a promise the model makes into a fact the
system verifies. Evidence = hashes, exit codes, file existence, git queries,
tool-event logs. No new model judgment anywhere. Model = labor; engine = proof.

---

## M1 — Honest state (statuses and reports the engine owns)
**Fixes:** P-1 (report/state drift), P-7 (never-maintained task statuses), P-12 (empty-plan gating)

| # | Deliverable |
|---|---|
| M1.1 | Engine-maintained plan task statuses in run state (engine writes transitions, model observes; audited skip/block reasons) |
| M1.2 | Deliverable-existence verification at EXECUTION→REPORT boundary: every task's declared artifact paths/stat checks; missing ⇒ task demoted, never ✅ |
| M1.3 | PLAN-exit validation: 0 tasks / completeness 0 ⇒ bounded PLAN retries then loud `failed` (never a human-gated empty plan); approval card renders a plan preview (P-6a) |
| M1.4 | REPORT renders from engine state (statuses/deliverables/events), not model narrative; contradictions surface as ⛔ rows |

**Exit criteria (repro test):** a run claiming ✅ on a task whose files don't exist
ends `completed_with_deficiencies` with the deficiency named in REPORT and card;
a 0-task plan retries then fails loudly; card shows plan preview.

## M2 — Executed evidence (claimed work actually ran)
**Fixes:** P-4 (never-executed goldens), P-5 (authored-about-never-read inputs)

| # | Deliverable |
|---|---|
| M2.1 | Declare validation profiles per task in plan schema (`validation_profile: go-test/golden-runner/…`); engine runs them via existing `validation.Executor` (allowlisted commands only) and records exit codes in run state |
| M2.2 | Required-reads receipts: directive-referenced file paths the model must read before EXECUTION; engine records sha256 receipts; writing about an unread file ⇒ blocked at phase entry |
| M2.3 | Evidence-type tasks without ≥1 matching tool-execution event ⇒ automatic ⛔ (tool-event log IS the proof source) |

**Exit criteria:** the 2/7-goldens class of failure is impossible: a run that
never executes its runner cannot pass EXECUTION, with the failure mechanically named.

## M3 — Delivery reconciliation (promised acts reconciled against the world)
**Fixes:** P-2 (silent non-execution of push/PR/worklog)

| # | Deliverable |
|---|---|
| M3.1 | Post-run remote diff: engine queries the git remote for the run's branch head/commit/PR; declared-but-missing ⇒ `completed_with_deficiencies`, deficiency named |
| M3.2 | Directive contracts: directive header declares expected deliverables (files/branch/PR); engine checks each mechanically at REPORT |
| M3.3 | Terminal outcome vocabulary: `completed | completed_with_deficiencies | failed` everywhere (state, REPORT, Discord card); cards show named deficiencies |

**Exit criteria:** run promising push+PR without doing it ends
`completed_with_deficiencies` with "branch unpushed; no PR found" on the card.

## M4 — Context & baseline guarantees (fresh facts only)
**Fixes:** P-3 (stale baseline)

| # | Deliverable |
|---|---|
| M4.1 | Run start: fetch + record merge-base vs pinned baseline; mismatch ⇒ ⚠ on approval card + recorded assumption |
| M4.2 | Approval card render shows baseline SHA vs directive pin (P-6c) |

**Exit criteria:** branching from a stale local main is visible before approval,
not discovered in review.

## M5 — Reviewer-grade cards (decision support)
**Fixes:** P-6 (card quality), P-8 (budget clock while paused)

| # | Deliverable |
|---|---|
| M5.1 | Work-type-weighted cards (docs-only runs don't score 0% code dimensions); deliverable preview + deficiency list on every card |
| M5.2 | Pause-aware budget clock: freeze wall-clock during feedback/approval waits |
| M5.3 | Feedback-response rejection surfacing: unknown decision strings / unauthorized identities ⇒ card-visible correction (dead-signal path removed) |

**Exit criteria:** Ema can judge a card from the card alone; wrong feedback
commands get visible corrections.

---

## Sequencing & rule of engagement
- M1 → M2 → M3 → M4 → M5. Every slice is fail-closed, mechanically verified, one PR each, repro-tested; no merge to staging without Ema review.
- After every milestone: one real gated run against the blipbop directive family; Lumi honest-review loop remains the acceptance oracle. Milestone = exit criteria demonstrated on a real run, not just unit tests.
- Registry P-numbers map 1:1 to milestones; each closed P gets a "closed by PR #…" annotation in GOVERNED_RUN_DEFICIENCIES.md.

**Out of scope here:** R9 routing, R6 memory recall — separate roadmap lines, unaffected.
