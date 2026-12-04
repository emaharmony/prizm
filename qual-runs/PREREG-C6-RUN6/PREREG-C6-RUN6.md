# Criterion-6 Qualification — Pre-Registration c6run6 (wire-instrumented, 20K rung)

**Date:** 2026-12-03 ~02:45 EST · **Authorization:** Ema "authorized" (02:30 EST) for
the wire-instrumented c6run6 after the schema probe proved reconstructed contexts
cannot reproduce the flake (SCHEMA-PROBE-REPORT.md).

## Fixed envelope (immutable once the ledger first saves)
- Ledger: `qual-runs/PREREG-C6-RUN6/ledger-c6run6.json`; fingerprint `c6run6`
- MaxAttempts 8 · MaxInput 20,000 · MaxOutput 3,000 · Wall 20m · Headroom 25%
- Roles {planner 2, developer 3, tester 4, reviewer 2} · ReviewerReserve 2
- ReviewerReserveTokens 2,000 · ReviewerEstimateInput 2,500
- Model glm-5.3:cloud · D9 binary (tip 23cc8ae) · PRIZM_OLLAMA_WIRE_LOG captures raw
  provider request/response bodies to wire-c6run6.log (the new instrument)

## Purpose & acceptance
Primary: capture the failing reviewer response bytes raw → pinpoint the exact
`invalid_field_type` mismatch → surgical fix. Secondary (if the wire-lit context
clears the flake like the probes did): reviewer verdict + run.completed = criterion 6.
Both outcomes are honest results. Rules unchanged (refusal→final; 0 = zero ceiling;
verdict content as-is).
