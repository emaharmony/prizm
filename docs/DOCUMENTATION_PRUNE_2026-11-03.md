# Documentation Prune Proposal — 2026-11-03

Sources of truth assumed: `docs/README.md` (hub), `reference/CAPABILITY_STATUS.md`, `architecture/PRIZM_ROADMAP.md`.

## 1. Stale / Superseded — delete or archive

| Doc | Issue | Action |
|---|---|---|
| `docs/history/ROADMAP.md` | Explicitly a historical snapshot (2026-06-09); already points to PRIZM_ROADMAP.md | Delete — pointer note suffices, git keeps history |
| `docs/history/DESIGN.md` | Dated 2026-05-21, based on PRIZM-VISION v2; superseded by `architecture/ARCHITECTURE.md` + `system-overview.md` + ADRs | Delete |
| `docs/architecture/MULTI_AGENT_RUNTIME_ROADMAP.md` | Sep 17; largely absorbed into MULTI_AGENT_LOOP_RUNTIME.md and the V-series milestones | Delete or fold a one-paragraph "direction" note into ARCHITECTURE.md |
| `docs/quality/repository-assessment.md` | Point-in-time baseline from 2026-07-09; inventory has rotted | Delete — QUALITY.md is the live quality doc |
| `docs/quality/repository-hygiene.md` | Checklists absorbed by QUALITY.md | Merge remainder into QUALITY.md, then delete |
| `docs/releases/v0.2.0-preview.1-checklist.md` + `v0.2.0-preview.1.md` + `LINKEDIN_LAUNCH_NOTES.md` | One-off launch artifacts for a past preview | Archive (history dir or out of repo) |
| `docs/getting-started/ONBOARDING.md` | Overlaps GETTING_STARTED.md | Merge the non-duplicate ~30% into GETTING_STARTED.md, delete |
| `docs/dashboard/*` (all 6 files) | Everything Sep 17; `design-system.md` and `ui-ux-audit.md` are 364–369 byte stubs; stubs convey nothing | Delete stubs (`design-system.md`, `ui-ux-audit.md`); consolidate remaining 4 into a single `DASHBOARD.md` |

## 2. Consolidation targets (high value)

1. **Three live roadmaps → one.** `architecture/PRIZM_ROADMAP.md` (authoritative), `architecture/FREEWILL_IMPLEMENTATION_ROADMAP.md` (28 KB implementation roadmap paired with the 78 KB spec in concepts), and `operations/PLAN_OF_ACTION.md` (901 lines of handoff notes). Consolidate: keep PRIZM_ROADMAP.md as the single roadmap; move Plan-of-Action handoff entries into WORK_LOG.md; keep the FREEWILL product spec in concepts but reduce the architecture-side file to a one-page pointer + handoff link.
2. **WORK_LOG.md is 222 KB / 2,797 lines.** It's a log, not a curated doc — cap top-level detail to the most recent entries and move older chunks to `history/` (e.g. `history/work-log-archive-2026H2.md`).
3. **`concepts/V-FREEDOM-MODE-DESIGN.md` vs `PRIZM-FREEWILL-MODE-DESIGN.md`.** "Freedom Mode" is the older name for Freewill Mode. If V-FREEDOM was implemented, that file is a milestones-style design note → move to `history/milestones/` and cross-link; keep only the current Freewill spec in concepts.
4. **`design/memory-store.md`** — a lone file in its own top dir. Relocate to `architecture/decisions/` as an ADR or under `reference/`; delete the `design/` directory.
5. **`operations/ci.md` + `releasing.md`** — tiny (1–2 KB each); could merge into a single `OPERATIONS.md` alongside SCHEDULER/TROUBLESHOOTING (low priority).
6. **`natural-gates-workflow.md`** — legacy top-level doc that overlaps `MULTI_AGENT_WORKFLOW.md`; audit inbound links before merging the distinct content in.

## 3. Fine but review periodically

- `history/milestones/` (70 files) — archival by design; no bulk cleanup needed, but `V6-GATE-TRADING-MOVED.md` is a pure redirect stub worth deleting.
- Top-level legacy docs (`PRIZM-VISION.md`, `EVENT-MANUAL.md`) — naming rule says keep; PRIZM-VISION was touched Nov 3, still current.
- `quality/benchmarks.md`, `stability-matrix.md`, `CAPABILITY_STATUS.md`, `YAML_REFERENCE.md` — recently maintained, fine.

## 4. Estimated impact

Delete/archive: ~10 files (~35 KB). Merge: ~6 files. Largest wins: WORK_LOG split (222 KB), PLAN_OF_ACTION absorbed (98 KB), FREEWILL roadmap condensed (28 KB → ~3 KB), dashboard dir 6→1, `design/` directory removed.


---
## Execution record — 2026-11-28 (Lumi, branch docs/prune-2026-11-03)

Executed: history/ROADMAP+DESIGN, MULTI_AGENT_RUNTIME_ROADMAP, repository-assessment, LinkedIn launch notes (prior partial run + this pass), repository-hygiene → history/repository-hygiene-2026-07-09.md, ONBOARDING → archived w/ unique entry-points merged into GETTING_STARTED, design/memory-store.md → reference/memory-store.md (design/ dir removed), dashboard 6 files → single DASHBOARD.md, PLAN_OF_ACTION → history/PLAN_OF_ACTION-archived-2026-11-28.md, README hub links re-pointed, stray references fixed in FREEWILL_AGENT_HANDOFF / FREEWILL_IMPLEMENTATION_ROADMAP / PRIZM_ROADMAP / MULTI_AGENT_EXECUTION_GRAPH.

Exceptions (deliberate): V-FREEDOM-MODE-DESIGN.md KEPT — the prune assumption was wrong; it is a distinct direct-tool-access mode (not Freewill), security-caveated by FREEWILL_IMPLEMENTATION_ROADMAP. natural-gates-workflow.md KEPT + added to README hub (implemented system w/ unique content, inbound-link audit clean). WORK_LOG split deferred (2797 lines — archive rotation is a separate mechanical task). FREEWILL_IMPLEMENTATION_ROADMAP kept: it is the FW gate ledger referenced by 3 live docs.
