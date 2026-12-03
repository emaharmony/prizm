# Criterion-6 Qualification — c6run3 STAGED PREREG (NOT yet authorized to launch)

**Staged:** 2026-12-03 00:19 EST, on Ema's in-channel "Glm-5.3" directive.

## Model axis change (per Ema)
- Agent model for all four roles: **`glm-5.3:cloud`** (glm_dsa_moe, 753B, FP8, 1M ctx,
  thinking max default) instead of `glm-5.3-flash:cloud` (glm5_next, 321B).
- Rationale (measured pattern): the GLM schema-flake tax — 0–3.6K unpredictable extra
  input from malformed tool-request turns — drove c6run1 (dev 2 flake turns) and the
  D7/D7b finding. The full 5.3 should reduce malformed-turn frequency.
- Config staged at `/tmp/prizm-c6run1/prizm-c6run3.yaml` (verified: 4× glm-5.3:cloud).
- Latency flag (pre-registered honestly): 753B FP8 via cloud engine = higher per-turn
  latency; the 20m wall envelope is unchanged (no fishing) and may bind first. If the
  run dies on wall_clock_deadline, that is a MEASURED envelope finding, not a failure
  to report.

## STILL-GATING DECISIONS (unchanged from the 22:05 status report)
- **D9 (a: route-to-reviewer on tail refusal; b: compact-role admission estimate) is
  NOT yet approved.** Without it, c6run3 repeats the c6run2 wall: role-local refusal
  or projection compounding stops the run before the reviewer enters — regardless of
  model. A stronger model reduces flake waste but cannot change the gate math.
- Envelope for c6run3: SAME 18K/3K/8att/20m + ReviewerReserveTokens 2000 (no
  envelope fishing). Fresh ledger + fingerprint `c6run3` on launch.

## Launch contract (only after Ema's explicit go)
- Env unchanged (ledger/limits/fingerprint c6run3, NATIVE_EDIT=1, REVIEWER_COMPACT=1).
- Fixture: same fresh qualrepo, reset to f3b851f baseline shape.
- Expected if D9 approved + installed: planner→dev→tester at ~12-14K (flake tax
  reduced), tail-refusal or completion routes to reviewer, reviewer enters with the
  compact estimate, verdict + run.completed → criterion 6 provable.
- Expected WITHOUT D9 (model-only swap): same terminal-stop shape as c6run2, cleaner
  spend pattern; NOT a criterion-6 qualification path.
