# c6run6 Report — CRITERION 6 PROVEN IN-REGISTER (MEASURED)

**Run:** run_01M8XCZN8B2DANJ4N31E21YJNN · glm-5.3:cloud · 20K envelope · completed 02:30 EST
**Ledger (final, healthy):** 7 att / 17,429 in / 1,233 out / 0 unknowns / stopped=FALSE
**Terminal:** `completed` — reason **"review approved"** · all 4 roles completed (visit 1 each)

## Acceptance (from PREREG-C6-RUN6)
1. ✅ **Reviewer invoked + verdict:** reviewer r1 → `review_approved` (attempt ra_e85c9edd…, 2,556 in / 301 out, response_json_valid=true, action=final)
2. ✅ **run.completed:** run completed, "pending transition applied" → terminal completed
3. ✅ **0 unknown usage events** — every token billed through the gated path
4. ✅ **Reconciled ledger:** ledger tokens (17,429/1,233) == run budget_usage tokens (17,429/1,233) — exact, retries 0
5. ✅ **Governance chain:** D7 per-role accounting · D8 reviewer tail reserve (armed 2,000) · D9b compact estimate (armed 2,500) · D9a route available (not needed — tester completed) · compact reviewer admitted at 15,110-class + 2,500 well under ceiling
6. ✅ Deterministic validation pipeline executed inside the run (worktree tests)

## Path that got here
- c6run1 (18K): honest stop — global projection stop; D8 finding (attempts ≠ tokens)
- c6run2 (18K + unparsed reserve): honest stop; parser gap later caught+fixed
- c6run3: D9 first-pass defect poisoned the record — abandoned with disclosure
- c6run4 (18K, D8+D9 live): reviewer entered, admitted, flaked schema; retry refused — honest stop, named reason
- c6run5 (20K rung): retry ladder consumed attempts on the same flake — honest stop, decisive bottleneck finding
- Schema probe (authorized): 6/6 clean through the strict decoder → flake is context-dependent variance
- Instrumentation: PRIZM_OLLAMA_WIRE_LOG tee (generate + chat endpoints)
- **c6run6 (20K, wire instrument): reviewer final VALID on first turn — verdict + completion + exact reconciliation. No envelope fishing ever used: every tranche stopped honest and disclosed.**

## Note on the wire capture
The wire tee was written for the /api/generate transport only; the multiagent loop uses
/api/chat, so c6run6's bytes were NOT captured (gap closed in the same commit series —
ChatProvider now tees too, binary rebuilt). The run completed without needing the
diagnosis: the flake is variance-shaped (context-dependent), not deterministic.
Every future run captures full wire bytes from both transports.

**Criterion 6: PROVEN.** Governance gate + Hurdle + D7→D9 line, live, reconciled, honest.
