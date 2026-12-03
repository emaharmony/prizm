# Reviewer Schema Probe Report (authorized by Ema "1", 2026-12-03 ~02:24 EST)

**Probe spend:** 6 generate calls to glm-5.3:cloud — 331 in (probe 1) + 496×5 in (probes 2–3) ≈ **2.8K in / ~1.3K out total**. MEASURED from response envelopes.

## Method
- Probe 1: fresh reviewer prompt (schema instruction + fix context) — decode OK
- Probe 2: full-fidelity turn (system charter + task + tool feedback + finalization
  instruction with the EXACT reviewer contract) — decode OK
- Probe 3 (×4 at runner-faithful settings temp=0, think=false): all decode OK
- All 6 captures validated through **the runtime's own strict decoder**
  (`decodeRoleOutput(RoleReviewer, …)` — `decodeStrictJSON` + `validateReviewerOutput`) →
  **6/6 review_approved**, not just encoding/json.

## Findings
1. glm-5.3 CAN emit contract-valid reviewer output deterministically in clean reconstructed context.
2. Therefore the c6run4/c6run5 `invalid_field_type` failures originate from **exact in-run context bytes** (real Prizm tool feedback, budget notices, review context) that reconstruction cannot replicate byte-for-byte.
3. Raw in-run responses are not persisted by the runner — no capture existed to diff. **Wire instrument added:** `PRIZM_OLLAMA_WIRE_LOG=<file>` tees every raw request/response body (ollama.go, small + permanent). Probe responses stored at `/tmp/prizm-c6run1/reviewer-probe*` and validated by a permanent regression test (`TestWireProbeDecodeReviewerQualification`).

## Recommended next (needs authorization — new tranche)
Run c6run6 with `PRIZM_OLLAMA_WIRE_LOG` set on the same 20K envelope. First reviewer
failure gets captured raw → exact field mismatch identified → surgical decode/prompt
fix, verified against the captured bytes via the probe regression test. Honest
spend estimate: one reviewer-visit tranche (~3–4.5K in) to certainty.
