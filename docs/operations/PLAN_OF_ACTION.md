## Current Handoff: FW-P1 exact tracked project context; real Prizm proof not yet achieved (2026-11-16)

**Roadmap IDs:** FW-P1 and CTX-01–05. Baseline is Freewill integration merge
`d369cebb79620faa7462ca6279aa8df751ebc31d`.

The project-context seam now supports an opt-in exact allowlist of tracked
Markdown paths, optional exact heading anchors, bounded excerpts, and
Git-HEAD-pinned v3 provenance. It rejects unsafe, ignored, untracked, symlink,
dirty, and Git pathspec-magic inputs. Project configuration remains the source
of exact remote project/repository binding. Split full-blob revision and
excerpt digest is accepted only for `git_tracked_file`; host facts and local
files retain revision/digest equality. The allowlist pins one HEAD before file
reads. Heading selection ignores fenced and indented code lookalikes.

PR #158 merged into `codex/freewill-integration` at
`98fcbcbb6f4b40110f19f95b79d9f2aa426d2e44`, from exact reviewed head
`d838575f0e9a3a7031a307fb9bf508486efe10fa` and base
`d369cebb79620faa7462ca6279aa8df751ebc31d`. Exact-head CI run
`43981422788` passed all five jobs: Linux tests/race, Linux lint, Windows
build/basic tests/CLI smoke, Python tests, and OCI sandbox. The native CLI
build SHA-256 was
`66CC41019B1D526089D4F890BFBE6707F08E06E5511D23DDB8DCE7172B8DEC3F`.

Two bounded `prizm serve` attempts used `glm-5.3-flash:cloud` with the
machine-scope key assigned only to each isolated serve process. The first used
the public README and two roadmap sections; the second used only the README
and the FW-P1 implementation-roadmap section. Both used temporary
`intention.propose: require_approval` policy and disabled execution. Neither
produced candidates or a proposal: run
`freewill-93783ec34f3975df35041425756f6f1f` ended while selecting after three
schema-correction failures, and
`freewill-1a315d8a3d2c8d6fad8961fd0bcb5537` remained selecting after two.
No approval, dispatch, apply, or tool event occurred. Failed runs did not
persist a project-source manifest, so their source citations and semantic
relevance cannot be claimed. No screenshot was captured because there was no
pending project proposal to show.

**Next action:** retain the exact-read scope and validators. Real-project
grounding remains unproven because the bounded Cloud runs produced no
candidates; investigate the response-contract failures before any further
probe. Do not mark real-project grounding or visible proof complete; do not
stage or deploy.

**Independent model-free recovery check:** E70 adds a synthetic three-process
test of missing actor-admission recovery through `FreewillWakeService.RecoverPending`.
It verifies a durable halt without a selector call and a no-op replay after a
second process restart. This is service-level evidence, not a standalone
`prizm serve` recovery or full CORE-04 acceptance. Keep FW-P3/CORE-04 and R1
recovery open; the next bounded checkpoint should exercise the served recovery
path across process restart without approving or applying a real action.

## Previous Handoff: FW-G2/E69 composed OCI network and host-path boundary probe (2026-11-16)

**Roadmap IDs:** FW-P2 and FW-G2; B1/B2 and R1/G1 remain open. Branch
`codex/freewill-g2-b2-network-host-boundary` starts at current integration
`bfdf1bcf334dff01824eadf222408281ffdca715` (PR #154).

`TestFreewillProductionNetworkAndHostPathBoundariesOCI` composes the served
Freewill dispatcher with a synthetic parent grant and one real OCI child. The
child attempts to read and write a synthetic sentinel outside its authorized
mounts and connect to a local test listener. Before the boundary probe, a
separate no-network cached-image container running as UID 1000 successfully
reads the 0666 sentinel and writes a disposable sibling in its test-owned 0777
directory, ruling out DAC denial as the reason for the composed denial. The host verifies
the sentinel is unchanged and the listener accepted no connection. A small synthetic
`boundary_probe.md` is exported to the sandbox review ZIP and contains the
observed markers. The test confirms one child patch remains pending, the
served parent identifies that child, both source and child worktrees are
clean, the marker was not applied, and the scripted provider trace is bounded
at four calls. It stops before the child patch grant/apply. The harness uses a
test-created synthetic parent grant only to enter the governed child path.

**Verification:** `GOOS=linux GOARCH=amd64 go test -c` passed on Windows. The
native Linux OCI test passed in 1.72s on Docker Engine 29.9.2 with cached image
`debian@sha256:734a72b3d6142a71993b4bc580ca01d8ca687f77a2c422d96a961d3376b179bc`;
the Freewill test run ID was `run_8d6df0c0f83785cb55b586fe0c`. A disposable
runner used a fresh named volume mounted at the daemon-visible mountpoint; a
nested read-only mount preflight confirmed the same marker was visible to the
runner and daemon. A separate UID 1000 DAC-positive preflight read the sentinel
and wrote a disposable sibling before the composed test. The runner and volume were removed, and no image was pulled or deleted. The synthetic child only attempted local loopback; there was no
external probe, secret, private data, or project write. Existing
`TestRunArgsEnforceContainerBoundary` asserts `--network=none`; this composed
test separately verifies the listener outcome. Test binary SHA-256:
`1C11C158079636F4B090B6021FF7F190DA802EDF0C776CD7F62D40E8F861CD4C`.
Visual review is not applicable.

**Limits and next action:** This is one synthetic composed listener/sentinel
proof, not broad B2 acceptance. It does not cover general internet egress,
symlink/traversal attacks, host secret discovery, identity, budgets, tool
chaining, worker loss, or R1/G1 approval/apply/verify/resume. The pending
proposal is evidence only and is not applied. Obtain independent review of the
local commit before any PR; do not target staging or deploy.

## Current Handoff: FW-G2/E68 revoked parent approval before OCI launch (2026-11-15)

**Roadmap IDs:** FW-P2 and FW-G2; R1/G1 remains an upstream acceptance gate.
Branch `codex/freewill-g2-revocation-before-oci` is based on integration merge
`61295cfb1f0505ba8c8e522fe101e2ade9a4e055` (PR #153 includes E45). Test commit
`e1dc64a456e5aeb703deeba16c8552721d7d7749` adds one Linux-only synthetic
served authorization regression; no runtime authority code or package was
changed.

`TestFreewillProductionRevokedApprovalBeforeOCILaunch` creates a pending
synthetic intention approval, uses the authenticated operator-control API to
halt and unhalt the exact agent/project/workspace scope, then attempts the
original grant through the served approval API. The stale grant is rejected
with HTTP 409. SQLite retains the advanced control generation, and a fresh
read-only store/status reader projects the approval as `revoked`, lifecycle
`halted`, and execution-disabled. The stored parent checkpoint and approval
record themselves remain approval-pending; the test does not claim a persisted
terminal run transition. It verifies no dispatch/child ID, no child approval,
apply, validation, provider call, managed OCI container change, source
artifact, or synthetic-source repository mutation. The parent approval remains
pending; no decision is granted.

**Verification:** On the Windows host, the Linux CLI test binary cross-compiled
successfully. The exact test passed on Linux against Docker Engine 29.9.2 and
the cached image
`debian@sha256:734a72b3d6142a71993b4bc580ca01d8ca687f77a2c422d96a961d3376b179bc`,
using `-test.run=^TestFreewillProductionRevokedApprovalBeforeOCILaunch$ -test.count=1 -test.timeout=7m`
in a disposable Debian runner with the existing Docker socket. The runner
installed `docker.io` and `git` only inside its `--rm` container; no image was
pulled or deleted. `git diff --check` passed. Visual review is not applicable.

**Limits and next action:** E68 is a single synthetic pre-dispatch revocation
proof. It does not close broad FW-G2 isolation, budgets, network/secret,
identity, or adversarial-path gates, nor R1/G1 real approval/apply/verify/resume
and worker-loss acceptance. The existing parent status projection derives
revocation from the durable control generation while its stored approval
checkpoint remains pending. Obtain independent review of the local test and
documentation diff before any PR. Keep the branch local; do not stage or
deploy.

## Current Handoff: FW-G2/E45 in-flight OCI halt acceptance (2026-11-15)

**Roadmap IDs:** FW-P2 and FW-G2; R1/G1 remains an upstream acceptance gate.
This local branch `codex/freewill-g2-e45-halt` is based on the exact
`codex/freewill-integration` merge commit `445953cc7e07977654f4989829d9d52a535b77ed`
(PR #152; includes PR #151). No staging merge or deployment is authorized.

**Observed acceptance:** The Linux-only
`TestFreewillProductionOperatorHaltDuringOCI` now runs against the available
Docker Desktop Linux engine (29.9.2) using the already-cached immutable Debian
image `debian@sha256:734a72b3d6142a71993b4bc580ca01d8ca687f77a2c422d96a961d3376b179bc`.
It drives a synthetic parent intention through the local test approval API,
starts a synthetic OCI child, issues a same-scope operator halt while the child
is active, and verifies container removal, durable parent/child cancellation,
preserved wake and selected-intention correlation IDs, no validation or
approved artifact, and no replay or provider work after same-runtime recovery,
unhalt, and recovery through a freshly constructed durable runtime and approval
service backed by reopened SQLite stores. The test stops before child patch
approval/apply; the source fixture is synthetic and unchanged.

**Verification:** The Linux test binary was cross-compiled from the Windows
checkout, then executed on Linux in a disposable runner container with the
existing Docker socket and cached image. Only `docker.io` and `git` were
installed inside that throwaway runner; no Docker image was pulled or deleted.
`TestFreewillProductionOperatorHaltDuringOCI` passed (8.14s). Visual review is
not applicable. The test was extended with assertions for persisted wake and
intention correlation lineage and no provider calls after fresh-runtime
recovery.

**Limits and next action:** This is one synthetic halt/cancellation proof. It
does not close broad FW-G2 isolation, network/secret, identity, budget,
revocation, or adversarial-path gates, nor R1/G1's real approval/apply/verify/
resume and worker-loss acceptance. Obtain independent review of this test and
documentation diff before any PR; keep the milestone on
`codex/freewill-integration` and do not promote to staging.

## Current Handoff: CTX-05 host-owned GLM idea mapper (2026-11-15)

**Roadmap IDs:** FW-003; CTX-01–05. PR #151 merged into `codex/freewill-integration` at `1f31d058bccb5753c7e2558e0aaaab218ef46aa8`, based on PR #150 merge `86701aca71a2f8cdebe6df71b942d5f5861a7379`. Exact-head CI run #296 (`43798511932`) passed all required jobs. The reviewed branch was `codex/freewill-ctx05-host-mapper`. No staging merge or deployment is authorized.

**Reviewed change:** For exact `glm-5.3-flash:cloud`, both idea and choice stages use compact bounded JSON inputs and host-parsed line contracts without native output schemas; local `glm-5.3-flash` keeps its JSON/schema paths. Idea projection sends only egress-authorized source IDs/content and supplied roadmap action ID/text/source ID, gated by existing `SelectorEgressAllowed`; profile, paths, revisions, digests, commit metadata, and unapproved pathless sources remain host-side. The full snapshot remains available to host provenance/action validation. The host maps IDEA/SCORE/FACTORS/optional ACTION_ID/BASIS_REFS/UNCERTAINTY/RATIONALE into typed proposals and constructs candidate IDs. Choice projection sends the objective and host candidate IDs, validated ephemeral model IDEA labels, scores, and factors; it excludes project evidence and optional preference hypothesis/source-pair data because no separate Cloud-egress authorization exists. Local Flash preference influence remains on its existing authorized JSON path. Final proposal titles/goals remain bound to host roadmap action text. Exact source/action binding, rationale and idea safety, scope, budget, and `decision_only` remain host-owned. `NONE` is reserved and rejected as a host candidate ID. Distinct ideas may cite the same exact host action. No package or authority path was added.

**Validation:** Full `internal/workflow/multiagent`, Ollama provider, selected offline E57 binding/fake-serve/egress/metadata tests, and focused served GLM fixture tests passed. Exact-head CI run #296 (`43798511932`) passed Linux build/tests/race, Windows, Python, OCI, and lint. The served synthetic run `freewill-c7cf9b56e8c6c73893d138f4d38c8283` (`TestE57StandaloneLiveGLMSyntheticActionGrounding`) completed 2 wakes/1 recovery within the four-call cap. First attempt failed `invalid_project_basis`; the bounded recovery succeeded with 3 candidates, an allowed choice, exact host action and basis bindings, uncertainty and source manifest present, pending approval, and zero effects. `raw_output_recorded=false`. Visual review is not applicable.

**Open gates and next action:** PR #151 is merged and the bounded synthetic served semantic gate passes for this scenario. Keep the broader CTX slice in progress: this does not establish general semantic entailment, real-project grounding, or live GitHub refresh. Continue the remaining CTX roadmap gates using synthetic/project-safe inputs and existing egress authorization. Do not promote to staging or deploy.

---

## Prior Handoff: FW-02 served event and scheduled-wake acceptance (2026-11-15)

**Roadmap:** FW-P1 / FW-002 (FW-02). Local branch `codex/fw02-served-event-timer` is based on `937a2f10898be4fec5deed23bb12d4f768520c82`, the supplied Freewill integration baseline.

**Change and evidence:** The existing CLI NATS/serve acceptance now runs with both an allowlisted event kind and an enabled scheduled source. It rejects unlisted and subject/envelope-mismatched events, persists distinct decision-only runs for one allowed event and one injected scheduled tick, and proves one wake/selection trace per run. Replaying the event ID after closing and reopening the runtime/store adds no run and no selector call. Both traces have zero approval, dispatch, tool, action, or apply events. The local synthetic-provider test passed: `go test -count=1 ./cmd/prizm-cli -run '^TestFreewillEventWakeNATSServeAllowlistAndDedupeAfterRuntimeReopen$'`; `gofmt` and `git diff --check` passed.

**Limits:** The scheduled tick is injected over NATS, not produced by an actual cron wait. Runtime close/open is in-process, not an OS-process restart. Events delivered while another wake holds actor admission are not buffered; no retry or queue behavior was added. This is backend evidence; visual review is not applicable. FW-02 remains in progress, and this does not close R1/G1, FW-G2, provider-backed semantic acceptance, or serve-process acceptance.

**Next action:** Keep the milestone local. Resolve the earlier GLM/CTX dependency order and obtain independent review before any public PR; do not promote to `staging`.

---

## Previous Handoff: CTX-05 GLM schema/feedback PR4 candidate (2026-11-15)

**Roadmap IDs:** FW-003; CTX-01–05. Restacked on PR3 merge `46f42596275091b2b734344afe6bc8c5102bf9cf` (tree `8b63bd28dc54358b30e016487af2fbdd168512fc`), the exact current `codex/freewill-integration` head.

**Scope:** Local branch `codex/freewill-ctx05-pr4` carries native JSON schemas and stage-correct retry feedback for GLM Flash. The direct Cloud route forwards the selector schema; local Ollama retains its compatibility behavior. The idea schema pairs the only valid candidate/sleep combinations and carries idea/rationale length bounds. Host validation remains authoritative for word count, unsafe content, provenance, and action binding. No package or authority path was added.

**Validation:** Full `internal/provider/ollama` and `internal/workflow/multiagent` package tests passed. Focused synthetic E57 host-binding, fake-serve, and safe-diagnostic tests passed. `gofmt` and `git diff --check` passed. No live Cloud request was made because the process key and explicit opt-in flags were absent.

**Open gates and next action:** Exact-model Cloud compatibility and CTX-05 semantic acceptance remain unverified. Publish only to `codex/freewill-integration`; wait for exact-head required CI and blocking review clearance before merging. Do not promote to staging or deploy.

---

## Current Handoff: FW-P2 approved-reference child-dispatch PR1 candidate (2026-11-13)

**Roadmap IDs:** FW-P2 and FW-G2; R1/G1 remains a prerequisite for served or unattended FW-P2. Candidate branch `codex/freewill-p2-staging-pr1` is local and starts at `947afe43738c72a98f862c49a3f678109e73dff9`, whose merge base is the supplied staging head `4083cb803f6b4ab83cd93d6cc27ef64281f1701e`. The implementation slice is 43 files (`+5915/-303`) covering approved reference-child dispatch, approval, recovery, halt, and reporting. No remote operation was performed.

**Validation:** Focused CLI dispatch/approval/recovery/halt tests passed (8 tests); selected multiagent approval/control/provider tests passed (16 tests); focused API, dashboard, Ollama provider, and orchestrator Freewill tests passed; the sandbox package passed; the Windows CLI build passed; `git diff --check` passed. The full suite was not run.

**Open gates:** The Linux-only production-cycle OCI test requires Linux OCI CI. Require exact-head CI and independent review before publication. Keep R1/G1 and real OCI execution-safety acceptance explicit; no served or unattended P2 acceptance is claimed.

## Current Handoff: FW-G2 opt-in OCI subagent execution slice (2026-11-05)

**Roadmap IDs:** FW-G2, dependent on the still-open R1/G1 execution acceptance. Isolated branch `codex/g2-container-execution-slice` is based on staging `905dee6ec050b048783bc8c5e714d18b43bfe8d6`; keep the primary checkout untouched. This opt-in `PRIZM_SUBAGENT_SANDBOX=oci` lane exposes only `sandbox_exec` to code-capable subagents. It snapshots clean tracked regular files, rejects hidden Git index flags and non-portable paths (including Windows device basenames, forbidden punctuation, ASCII controls and trailing dot/space aliases), and runs commands in a locally available digest-pinned image with a read-only root, network disabled, dropped capabilities, and byte/inode-limited tmpfs. The only host bind is a sanitized read-only source snapshot; output returns as a single tar file validated and extracted into private staging before an atomic workspace swap. Logs use bounded local rotation. Containers have a timeout, auto-removal, owner labels, and stale-container reaping. Review artifacts are never applied and are retained for seven days within a fixed count/byte quota. Freewill remains decision-only and the default executor is unchanged.

**Package justification (for any PR description introducing `internal/sandbox`):**

```text
Package: internal/sandbox
Domain statement: Own the local OCI execution boundary for disposable code workspaces.
Invariants owned: Clean tracked-source snapshot only; reject hidden index flags, linked/non-regular paths, Windows path aliases and device names; locally pinned image and local daemon only; no network; read-only host source mount plus byte/inode-limited writable tmpfs; validated tar return; bounded command/log/artifact storage and cleanup; review-only export.
Primary callers: cmd/prizm-cli opt-in code-capable subagent composition.
Allowed dependencies: Go standard library, Git and Docker CLI as host boundary processes.
Responsibilities explicitly excluded: Agent capability assignment, policy/approval authority, task lifecycle, validation, applying artifacts, provider/model calls.
Existing packages considered: internal/subagent, internal/tool, cmd/prizm-cli.
Why those packages do not own this domain: subagent owns delegation contracts, tool owns generic dispatch/policy integration, and cmd is composition; none should own OCI isolation and filesystem snapshot invariants.
Test boundary: internal/sandbox unit tests with synthetic Git worktrees, index flags, bounded tar parsing, path safety, quotas and Docker argv; cmd/prizm-cli tests for tool registry isolation. Real OCI conformance remains a separate required gate when a local engine and pinned image are available.
```

**Retention/lifecycle limits:** Active task snapshots hold cross-process OS lease locks; the startup/periodic cleanup removes only expired direct `task-*` roots that are not leased. Artifact expiration runs when the provider opens and hourly while a process is alive; a shared OS quota lock serializes reservation publication/scans across processes, while per-reservation OS leases protect active exports and a pessimistic quota scan makes competing exports fail closed. Stale reservations are eligible after 24 hours. Cleanup cannot run while every Prizm process is stopped, so data may exceed its TTL until the next open. Secret filtering is filename-based, not content classification.

**Validation and limits:** After the final code edits, `go test -count=1 ./internal/sandbox`, `go test -race -count=1 ./internal/sandbox`, the two sandbox lane CLI tests, `TestCapabilityToolScope`, native and Linux amd64 CLI builds, `go vet ./internal/sandbox ./internal/subagent ./cmd/prizm-cli ./internal/tool`, and `git diff --check` pass. Both builds emit a non-fatal global Go module stat-cache permission warning. A broader subagent suite previously hit loopback restrictions in two NATS E2E tests and a Windows temp-Git cleanup permission error. Local Ollama is unavailable. Fresh `docker info` failed because `npipe:////./pipe/dockerDesktopLinuxEngine` does not exist; no OCI engine execution/conformance is claimed. No Mac service, provider, approval flow, or deployment was changed.

**OCI conformance gate:** `.github/workflows/ci.yml` now has a dedicated Ubuntu job that requires Docker, pulls official `debian:bookworm-slim`, resolves its repository digest at test runtime, and runs `TestSandboxOCIConformance` with the immutable digest. The test exercises real Provider.Open/Execute behavior for tmpfs writes, host/source isolation, no-network, bounded output, hostile tar paths, cancellation, owner-bound labels, stale managed-container reaping, and preservation of mismatched-owner containers. CI explicitly opts in and the test fails if the engine/image is unavailable or if CI accidentally omits the required flag. Local validation can compile the Linux test but cannot execute it without an OCI engine; the real engine result remains unverified until CI runs.

**Next action:** independent review remains open. Keep the change unpublished and unmerged until review and a passing real OCI integration job; retain R1/G1 and the broader execution-safety acceptance as explicit open gates.

---

## Current Handoff: FW-P1 GLM-5.3-Flash bounded response normalization

**Roadmap IDs:** FW-P1 / FW-002–FW-004 reliability. Isolated snapshot based on live staging head `813305c729b163a22cc5c44800f0cc1e41b056f6`. The Flash parser accepts absent FACTORS, bounded inert preamble/footer text, exact optional BLOCK 1–3 markers, and observed allowlisted `label: N/10` factor annotations (inline or bullet form), while preserving exactly three candidates, model SCORE/RATIONALE, host-bound labels/IDs/scope, and decision-only/no-tools behavior. Factor values and explanations are validated but only canonical labels persist. A concise `invalid_scored_ideas` correction gives a concrete example. The candidate-choice path already forwarded host-bounded CandidateLabels; this was verified and left unchanged.

**Validation and limits:** Added regression cases for the two sanitized observed response shapes, omitted factors, malformed factors, authority/path/control/trailing content, retry feedback, host labels, and no-tools requests. gofmt completed. One focused local Go test attempt did not complete and returned no useful output. Exact-head CI run #261 passed on rerun after its first attempt hit an unrelated fanout timeout. A bounded isolated no-tools conformance attempt was blocked before request because sandbox policy denied `127.0.0.1:11434`; no provider call reached the service. No running runtime was accessed or changed. The independent Luna review found no remaining P2.

**Next action:** Merge PR #131 only after fresh exact-head CI and mergeability checks remain green. Keep runtime decision-only and execution-disabled gates unchanged; the provider conformance check remains blocked by sandbox loopback access.

---

## Current Handoff: FW-004 gate-only policy and approval tests (2026-11-02)

**Roadmap IDs:** FW-P1 / FW-004. Branch codex/fw004-approval-gate-tests starts at merged staging head 8331a6348be07051b2c33893ad65e2fc0be5d522. The tests cover policy-allowed and requires-approval proposals remaining execution-disabled after a human grant, policy denial remaining final and queryable, edited requests invalidating prior approvals, and composition failing when the policy evaluator is unavailable. This is a tests-only milestone; no product code changed.

**Validation and limits:** gofmt -d internal/workflow/multiagent/freewill_approval_test.go produced no diff. The first focused Go test attempt found and fixed an unused test variable. The follow-up normal and workspace-cache-local Go test launches stalled before a Go process became visible and were stopped; no local test pass is claimed. No provider or service was invoked. Exact-head CI remains required.

**Next action:** review the complete PR diff, require exact-head CI to pass, and merge only if all required checks are green. Provider-backed selection, R1/G1, and FW-G2 remain separate open gates.

## Current Handoff: Combined FW-003 scoring and objective PR #126 (2026-11-02)

**Roadmap IDs:** FW-P1 / FW-003. The staging-based combined change includes
model-authored scored candidates and the bounded optional `freewill.objective`
context. It retains decision-only proposals, host-bound identity/scope,
no-tools behavior, and policy-only evaluation. No provider-backed scored
proposal is claimed; R1/G1 and FW-G2 remain separate incomplete gates.

**Branch and review route:** staging is unchanged at `f196a125272afb9d42c117c33916da78811b464e`.
PR #125 now has a conflict-free scoring-only head `6acff1b13ae01d1b32c66cf652412b43bab777a1`
and its exact-head CI passed. The combined worktree starts from the staging-based
scoring replay and adds the existing FW-003 objective change. Publish this
combined tree directly through PR #126 to `staging`; do not merge PR #125. After
the combined PR is green and merged, close #125 as superseded if its diff is
fully redundant. Future Freewill milestones should be committed and reviewed
without a cascading PR chain; create one staging-based review when requested.

**Validation and limits:** retain the prior synthetic fake-provider evidence
and its no-approval/dispatch/tool/action/apply assertions. Re-run the affected
Go tests, build, vet, Staticcheck, and diff check on the combined exact head,
then require exact-head CI before merge. No live model or service was run for
this combined publication. The cross-process loopback limit still prevents a
fresh served provider proof; FW-P1 remains provisional.

**Next action:** finish the combined handoff edits, validate and publish #126
directly to staging with a guarded ref update, then verify its complete diff,
mergeability, and exact-head CI. Merge only #126 after those checks; leave R1/G1
and FW-G2 open.

## Current Handoff: FW-003 bounded selector objective input (2026-11-01)

The new local branch `codex/fw-003-bounded-selection-context` is based on the
scoring checkpoint `519b8b9cda761c6edabe860808a377460f2ab51b`. It adds an
optional host-authored `freewill.objective` field, bounded to 512 UTF-8 bytes
of single-line text. The CLI passes it through the wake service to both the
GLM scored-ideas path and the generic structured selector as subject context;
the compact prompts explicitly say it is context only. The selector continues
to bind identity and scope, use no tools, and keep choices as unapproved
proposals. No objective is synthesized when the field is absent, and absence
does not force a sleep response.

The example config warns that this field is sent to the configured provider,
including remote/cloud providers, and must contain only explicitly approved,
non-secret context. Focused validation passed for the objective bounds and
YAML round-trip, both selector contracts, and the hermetic served GLM policy-
only regression. No live provider request or service was started.

**Next action:** coordinator review of the local commit. Provider conformance,
R1/G1, and FW-G2 remain separate open gates; do not claim a provider-backed
scored proposal from this synthetic test.

## Current Handoff: FW-P1 decision-only served evidence (2026-10-28)

**Roadmap:** R1/G1 remains an upstream dependency for FW-G2. The FW-P1
(FW-002/003/004) implementation now has a served decision-only trace on the
D-backed synthetic workspace. Runs `freewill-510205fe50228fb6d97977628146402f`
and `freewill-7bd2e4853b11c9af7133ca91c81797c9` exercised the post-wiring
service; the same-minute duplicate proof run
`freewill-4cb0cfb07254b56b4ba7702649ed62b4` produced one durable run and one
correlation ID from two scheduled publishes.

The preserved duplicate evidence at
`D:\_projects_\prism\.tmp\fw-p1-acceptance\duplicate-same-minute-manifest.json`
records one `run.created`, one wake claim, one selection start/commit, one
policy denial, zero approval/dispatch/tool events, `ExecutionDisabled=true`,
and exactly two provider requests for the single run's idea and choice phases.
The second publish created no additional run or provider request. The isolated
workspace tree was unchanged during the duplicate test; only the general
service-created `state` directory was present. The owned Prizm and Ollama
processes were stopped after capture.

Local checks on the cumulative FW-P1 stack passed for focused Freewill,
workflow, provider, CLI, and serve-lifecycle tests, plus `go build ./...`,
`go vet ./...`, and `git diff --check`. This is provisional decision-only
7/10 evidence, not full R1 or FW-G2 acceptance. Remaining gates include the
continuous R1 approval -> apply -> configured validation -> verify -> resume ->
reviewer/final-report trace, an in-flight lost-worker/restart proof tied to the
same accepted task, and the FW-G2 governed execution boundary with no
permission widening. FW-P2 remains gated on R1 and FW-G2.

**Next action:** obtain independent review of the preserved served evidence,
then run the smallest remaining FW-G2 safety gate only after the R1/G1
acceptance dependency is resolved. Keep the source and C worktree isolated;
do not treat unit tests or the decision-only trace as execution authorization.
## Current Handoff: R1/G1 hermetic worker-loss continuity slice (2026-11-01)

**Roadmap:** R1/G1 remains incomplete. The unpublished branch
`codex/r1-g1-lost-worker-continuity` is now based directly on fetched
`origin/staging` `b53dd64debeab0db95185efd192f4439af49eb70`; the earlier
`f43180b013` ancestry and launcher-blocked notes are historical and superseded.
The branch adds a hermetic test for a worker disappearing after a real approved
mutation but before the apply result/checkpoint. Restart must reconcile the
expected tree exactly once, preserve approval identity, continue
validation/tester/reviewer, and produce the terminal report without duplicate
apply or unauthorized pre-approval mutation.

Verification passed: the focused lost-worker test, adjacent real atomic
approved-task test, full `internal/workflow/multiagent` package suite,
`go build ./...`, `go vet ./internal/workflow/multiagent`, and
`git diff --check`. The C worktree and untracked `.tmp` evidence remain
untouched.

The served FW-P1 trace remains provisional decision-only evidence. Full R1
still requires the real provider/repository approval -> apply -> configured
validation -> verify -> resume -> reviewer/final-report trace and in-flight
service-worker-loss evidence. FW-G2 remains gated on R1/G1. The isolated
`developer-learning-tracker@4c13e52` acceptance target remains separate.

**Next action:** independently review this small rebased branch before any
publication; do not start write-capable Freewill or claim full R1/G1.

# Prizm Plan of Action

## Current Handoff: R1 acceptance blocked after approved apply (2026-10-22)

**Roadmap:** R1 remains incomplete. PR #91 is open and draft on `staging` at
remote head `905e6d9e5e04d5edca0238c447e07a6770c01383`, which contains the
independently reviewed candidate. Fresh CI run `39881869306` passed
`lint-linux`, `test-linux`, `test-windows`, and `test-python`.

The latest isolated served run `run_6226c7988a6a938aaa4b98873d` used the
unchanged authorized request and configured `ollama/glm-5.2:cloud` mapping.
Proposal `prop_01M5JZA1663JYB9QA2ZZ4M6C15` for
`tests/test_production_e2e_fake.py` was explicitly approved once under
`appr_01M5JZA1665SZ0Y7S9RDRGWFBP` and applied once (`apply_104ded0699efc1de0b022ee552bef8fa`).
The resumed run failed in the Tester provider call with HTTP 403,
`provider_rejected` / `provider_auth_rejected`, before configured validation,
review, or final report. The configured Python 3.12 validation command also
cannot start because `pytest` is absent from that interpreter; other checked
local Python runtimes and the existing uv cache have no usable pytest install.
The approved Factory worktree contains only the intended test modification.

**Next action:** restore the already configured GLM provider authorization and
pytest in the configured validation runtime, then continue only the existing
approved run if the system supports recovery. Do not switch providers or
reapply the proposal. Keep PR #91 draft until R1 completes, then obtain
independent review and fresh CI on the resulting remote head. Do not merge.

## Previous Handoff: R1 served acceptance retry exhaustion (2026-10-18)

**Roadmap:** R1 remains incomplete. Fresh served run
`run_5196b66a70ec7f464b3f65d2cb` used Prizm's API and the isolated
`ollama/glm-5.3:cloud` text-provider configuration. Codex and Claude executors
were disabled. The service binary used code from local commit
`7f925b7f8b3633a59122eeebf0fbab8c593ba69c` (tree
`a9a66b6a6ec64f130c319ab125980b50003b0c1d`). At task time, the full
staging-based PR #91 candidate tree, including documentation changes, was
verified as `e16559f2718e2a6833bb4746aa41676317ee2d3b`. The task targeted only
the isolated Factory clone.

**Evidence:** the exact previously approved request body was submitted once
unchanged (SHA-256
`6BD2CA13898A5EDCA61BA80D8681B606CB85C9FCBE09304E01863FF00B0AA845`). The
durable event stream recorded ten scheduled recoveries and one exhaustion for
Planner. Each retry carried `failure_class=provider_transient`,
`failure_code=provider_turn_failed`, and the allowlisted
`failure_origin=provider_call`; scheduled events also persisted `next_at`,
with the final retry due at `2026-10-18T20:45:44.1697116Z`. No provider
`Retry-After` duration was present in the safe event fields. The terminal
`prism.workflow.multi_agent.role.retry.exhausted` and
`prism.workflow.multi_agent.run.failed` events record attempt 11, recovery 10,
and `reason=retry_exhausted`. The report records 11 local iterations and 10
retries, Planner one visit, Developer zero visits. No proposal, apply,
configured validation, test outcome, or workflow transition occurred. The
terminal report and events are durable in the run directory. The service
process is stopped, and the isolated Factory clone is clean.

**Risk/next action:** this is a second bounded-retry and terminal-reporting
result, not proof of coding delivery, and it does not identify the underlying
provider failure. Preserve the sanitized classification without inferring a
provider root cause. Diagnose provider availability using safe status only,
then run a fresh isolated Prizm task when it can complete a turn. Stop at any
proposal for explicit approval. Keep PR #91 draft and R1 incomplete until
proposal, approval, exactly-once apply, configured validation, review, and
final reporting succeed.

## Previous Handoff: R1 retry terminal-cause authority and event provenance (2026-10-16)

**Roadmap:** R1 remains incomplete. On staging-derived branch
`codex/pr91-r1-failure-origin` (base commit
`bff5a7c38cf216df7167c3680e8af88ce57cf34f`), durable role classification now
uses the terminal error as the retry authority. Earlier safe correction facts
remain in runner recovery state, but cannot replace a later typed provider
failure or turn an unknown terminal error into a retryable known failure.
Scheduled and exhausted retry events now include `failure_origin` only when
the class/code/origin tuple passes the existing allowlist; the exhausted event
schema accepts that optional field. No package boundary changed.

**Evidence:** regressions cover a correctable nonmutating tool error followed
by `provider_turn_failed` with `Retry-After`, preservation of the safe earlier
correction diagnostic, unknown terminal errors staying unknown/nonretryable,
and validated failure origin on scheduled/exhausted events. Focused tests,
`go test ./... -count=1`, `go build ./...`, `go vet ./...`, and
`git diff --check` passed. The full suite required loopback-enabled execution
and workspace-local temp paths; the default sandbox run showed socket and
Windows temp-object cleanup denials.

**Risk/next action:** this is retry correctness and observability evidence,
not a successful R1 acceptance. Independently review the local patch, rebuild
Prizm before the next served acceptance, and keep PR #91 draft until the fresh
isolated task completes proposal, approval, apply, configured validation,
review, and final report.

## Current Handoff: R1 durable fan-out failure provenance (2026-10-16)

**Roadmap:** R1 remains incomplete. Branch `codex/pr91-r1-failure-origin` is
based on staging candidate `6aebb33c356851843d745445e8dbf50235864a00`. The
change carries allowlisted failure class/code/origin from the actual tool
executor correction callsite into durable child state, child and join events,
the top-level persisted join failure, and the reference report. The fixed join
diagnosis is `orchestration/delegation_join_failed/fanout_join`; unknown
failures remain unknown and nonretryable. The authoritative DB audit for
`run_9544229c6a3b2158bf82ddf6e6` shows planner failure after three visits with
`tool/tool_execution_error`, zero developer/reviewer/tester durable visits,
and no persisted child classification/origin despite event-summary lane
failure IDs/statuses.

**Evidence:** focused provenance regressions pass; `go test ./... -count=1`,
`go build ./...`, `go vet ./...`, Staticcheck, and `git diff --check` pass. The
full suite required workspace-local temp paths and loopback access. No live
acceptance task or remote PR update was started.

**Risk/next action:** this is diagnostic coverage, not a successful R1 task.
Review the local diff/commit, then run a fresh isolated Prizm-served acceptance
with Codex disabled and the configured Ollama text provider. Keep PR #91 draft
and R1 incomplete until proposal, approval, apply, configured validation,
fresh review, and final report all succeed.

## Current Handoff: R1 Linux CI fan-out synchronization (2026-10-16)

**Roadmap:** R1 remains incomplete. The current PR #91 head is
`58e8c5d245b9eaec0a944251346ef1ef6c2f5aa1` on `staging`. Its Linux check
failed in `cmd/prizm-cli` at
`TestGraphRoleWorkerEmbeddedNATSRecoversPersistedFanoutJoin`: the test expected
one child success and two deadline outcomes, but observed three deadline
outcomes. The immediate-success child was not synchronized before the test
advanced its fake clock. The test now waits for the child terminal notification
and verifies its durable outbox outcome before advancing time. No runtime
behavior or package boundary changed.

**Evidence:** the focused regression passed 30 consecutive runs with local
loopback sockets enabled; `go test ./cmd/prizm-cli -count=1`,
`go test ./... -count=1`, `go build ./...`, and `go vet ./...` passed. The PR's
other checks at the observed head passed (`test-windows`, `lint-linux`, and
`test-python`); `test-linux` failed on the race described above. This source
fix has not been pushed, so those checks are not evidence about the fixed
commit. The Factory clone stayed unchanged and no new acceptance task was
submitted.

**Risk/next action:** the prior served R1 run
`run_9544229c6a3b2158bf82ddf6e6` failed before proposal, apply, configured
validation, or final review. The authoritative durable DB record shows planner
failure after three visits with `tool/tool_execution_error`; developer,
reviewer, and tester have zero durable visits. The separate event summary
contained lane failure IDs/statuses, but the DB did not classify or persist
child failure origin. Do not describe this run as an implementation
`unknown/unknown` plus reviewer `invalid_field_value` failure. Keep raw errors
unknown/nonretryable and persist only allowlisted diagnoses from trusted
boundaries. After review, run a fresh isolated acceptance through Prizm's
served API with Codex disabled and the configured Ollama text provider. Do not
claim R1 complete based on local checks.

## Current Handoff: R1 actionable recovery and reviewer handoff (2026-10-16)

**Roadmap:** R1 remains incomplete. Starting from PR-local commit
`110dd3d2e7c3b744f342953209b352d907291f4e`, branch
`codex/r1-actionable-corrections` adds fixed allowlisted recovery feedback for
typed `invalid_proposal_diff` failures and clarifies the reviewer handoff shape
based on its decision. The preceding feedback truncation fix remains an
independent improvement; served run `run_92f076e7f909e9c686c15d785d` does not
prove it caused that run's failures. No package boundary changed.

**Evidence:** durable recovery now persists only the fixed safe correction for
`invalid_proposal_diff`; focused Resume coverage checks delivery and confirms
raw patch/error canaries do not enter durable state. Reviewer guidance and
tests cover required non-null object/string handoff for `changes_requested`
and omitted/null handoff for `approved`. A CLI backend regression covers a
text `tool_request` envelope parsed and executed through Prizm's injected
executor. This proves a provider/tool path, not a successful served task.
Ollama was unavailable, so targeted source inspection used the documented
narrow fallback. The earlier served run dispatched three lanes and completed
research, then reviewer `invalid_field_type` and developer
`invalid_proposal_diff` exhausted their retry caps; fan-in failed, no proposal,
apply, or validation occurred, the dashboard emitted a failure event, and the
isolated clone remained unchanged.

**Next action:** complete targeted and full source gates, then rerun the same
isolated R1 gates and verify fresh review, proposal/apply/validation, and a
terminal success report. Keep PR #91 unpushed until reviewed.

## Current Handoff: R1 fan-out retry diagnostics (2026-10-16)

**Roadmap:** R1 remains incomplete. The PR #91 local candidate branch
`codex/pr91-prizm-end-to-end` is based on checkpoint
`d83c686bb0ea18ff1d13dd929de84313f274cd7c` and
contains the exact child/task identity guard and trusted approved-tree receipt
checks. This session adds bounded schema-owned correction metadata to each
scheduled fan-out retry and its retry event: correction field, expected type,
allowed values, and the fixed reason `retry_scheduled`. The retry history keeps
at most 16 entries and never stores raw model output or prompts. Commit
`dede161257e6430f79085f6b59e4d3b4c3f37998` contains this update. No package
boundary changed.

**Evidence:** the focused command identity, trusted-tree basis, and new
fan-out diagnostic tests pass; `go test ./internal/event -count=1`,
`go build ./...`, `go vet ./...`, and `git diff --check` pass. The full
multi-agent suite and focused CLI proposal/reconciliation tests only failed in
`testing.TempDir` cleanup when Windows denied unlinking test-created Git object
files, even with `TEMP`, `TMP`, and `GOTMPDIR` under the workspace. The build
exited 0 with a module download stat-cache write warning. The Ollama scout could
not connect to localhost; targeted inspection followed the documented fallback.
GitHub API access was unavailable, so remote PR state was not refreshed. No
provider task, live run, service, or remote PR was accessed.

**Next action:** coordinator review, then a separately authorized fresh served
R1 acceptance. The full R1 acceptance and roadmap 9/10 gate remain open.

## Current Handoff: R1 validation and terminal-state hardening (2026-10-15)

**Roadmap:** R1 remains incomplete. The source-equivalent scratch branch is
based on `d936950f355b384c1b094746bb9b45eae78f5bae`. Nonzero validation results
now carry a bounded sanitized diagnostic from at most the last 32 KiB of each
output stream. The existing Tester handoff carries the summary into the
Developer's structured incoming context; safe event/report evidence also
includes it. The summary omits raw output, prompt/private-reasoning markers,
structured dumps, and common credential forms. No package boundary changed.

Terminal failure persistence now also clears stale waiting metadata, and the
dashboard read model suppresses waiting controls for terminal records, including
legacy records. `DurableRun.Validate` remains permissive for terminal records
with old waiting metadata to preserve compatibility. Focused denial and
dashboard regressions passed. The first full package run encountered Windows
cleanup denials for temporary Git objects; rerunning with elevated access and
Go/test temp paths under `D:\_projects_\prism\.tmp` passed the full multiagent
package suite and uncached repository-wide tests. Build, vet, Staticcheck, and
`git diff --check` also passed. The local Ollama
context scout was unavailable because the localhost socket was denied; targeted
file discovery and inspection followed the documented fallback. No live run,
pending proposal, service, or remote PR was accessed.

**Next action:** coordinator review of the local implementation and a fresh,
separately authorized R1 served acceptance. R1 remains open; do not resume prior
terminal runs or interact with unapproved proposals.

## Current Handoff: R1 reserved-final schema recovery (2026-10-15)

**Roadmap:** R1 remains incomplete. On the source-equivalent worktree based at
`3eb34564c94a34dd0ecc3d6563a3efd12651980d`, an isolated real-provider run was
durably accepted and the planner completed, but Developer terminated at attempt
4 with recovery 3/10 after a completed `search_files` call. The failure path was
the reserved-final guard in `internal/subagent/runner.go`: parser-classified
schema errors returned as plain errors before the later correction handling,
so the durable role classifier marked them nonretryable. The correction now
preserves those two allowlisted categories (`invalid_final_schema` and
`malformed_tool_input`) as typed safe failures, which schedule one durable role
visit under the existing recovery budget. No raw model output or private
reasoning is stored or reported. No proposal, approval, validation, or mutation
was produced by the failed run; it remains terminal and must not be resumed.

The four-file source diff is under review. Focused tests, the uncached full Go
suite, build, vet, Staticcheck, and `git diff --check` passed on the exact
worktree; the sandbox-only loopback and temp-cleanup failures were resolved by
the authorized elevated run with cache/temp scoped under `D:\_projects_\prism\.tmp\r1g`.
No provider default, approval rule, package boundary, or worktree behavior was
changed. No commit, push, or service restart occurred.

**Next action:** review the exact source diff and keep R1 acceptance open until
a separately authorized fresh served run reaches proposal, approval, apply,
validation, fresh review, and final report. Do not reuse or resume the terminal
run.

## Current Handoff: R1 trusted-tree and parallel child-recovery integration (2026-10-15)

**Roadmap:** R1 remains incomplete. The `codex/r1-owned-worktree-recovery` branch at `215d4904a8ca731216251eb01b00b353f7f9991f` was integrated with local staging checkpoint `07bfa94aa9a4ed45f12c94f921106853296a319f` (parallel child recovery WIP `72766bf` plus staging documentation `b935356`) in a local two-parent merge that resolved 15 conflicts. It preserves the approval-bound trusted post-apply tree basis and exact `ParentTask` identity checks while integrating staging's per-child retry, fanout adoption, worker drain, validation-profile fingerprint, and structured-output behavior. Focused tests passed for `internal/workflow/multiagent`, `internal/gitx`, `internal/approval`, `internal/tool`, `internal/mutation`, and `cmd/prizm-cli`. On the exact R1 worktree, `go build ./...`, `go vet ./...`, `go test -count=1 ./...`, `staticcheck ./...`, and `git diff --cached --check` all passed with exit code 0. The test/cache paths were scoped to the short workspace-local `D:\_projects_\prism\.tmp\r1g` root.

The preserved R1 run `run_54b6a3649a7ab3e9cadd1301d0` remains terminal and immutable after one approved apply, validator result 18 passed/1 failed (missing `BLOCKED` import), ten patch-validation recovery attempts, one delivered failure report/notice, and no fresh Reviewer. Do not resume, resubmit, reuse its approval, or edit its applied tree. R1 acceptance remains open. No live service or PR state was changed by this reconciliation.

FW-P1 (FW-002/003/004) remains a separate served-proof gate, and Recall remains untouched. Local source validation does not establish either served acceptance.

**Next action:** hand the verified local merge head and parent-delta review to the coordinator for guarded PR #91 publication/review. R1 still needs a separately authorized fresh served acceptance.
## Previous handoff: R1 parent-task propagation and proof-v4 recovery (2026-10-14)

PR #91 remains a draft at head `dda3c3118c6b65be4ec023e63648155483f34c08` on `codex/r1-owned-worktree-recovery`, based on `staging`. The reviewed R1 change preserves original parent-task requirements through delegated role requests and prompts, with legacy nil payload compatibility. Local build, vet, full test, Staticcheck (277 test-inclusive package patterns), and diff checks passed before these documentation-only updates. The separate FW-P1 implementation remains outside this R1 checkpoint.

The current real Factory run `run_54b6a3649a7ab3e9cadd1301d0` completed three delegated lanes, retained the reviewed sole proposal across restart, and applied it once. The configured `factory_pytest_selected_recovery_v1` validator exited 1 after 18 passed and 1 failed because the blocked-resume test referenced `BLOCKED` without importing it from `production.evidence`. The corrective Developer visit exhausted ten patch-validation recovery attempts, and the run failed at 2026-10-14T21:09:12.7346034Z (revision 584). Prizm persisted the failure report and delivered exactly one terminal notification; no fresh Reviewer ran. The applied patch remains in its isolated worktree, and no second application is recorded.

The run is terminal and immutable: do not resume it, resubmit it, modify its applied tree, or reuse its approval. Safe terminal metadata did not establish a more specific cause for the final patch-validation recovery exhaustion. R1 acceptance and the roadmap 9/10 gate remain open; a new acceptance requires a reviewed correction, configured validation, a fresh Reviewer, a final report, and exactly one terminal notice. PR #91 remains draft. FW-P1 is separate.

**Next action:** Fix serial approved corrections: current PlanPatch requires a clean worktree after ApplyPlannedPatch leaves approved changes uncommitted; use a durable trusted tree basis and retain approval/out-of-band change checks. This source defect is not attributed to individual hidden retry causes.

This is the current execution plan. It is updated at the end of every project
work session and must cite the active [roadmap](../architecture/PRIZM_ROADMAP.md)
items.

> Prizm is source-available under an all-rights-reserved [license](../../LICENSE)
> and is preview-stage. This plan does not change approval or policy requirements.

## Current Handoff (2026-10-14)

**Active roadmap IDs:** R1 remains the platform priority. FW-001 contract groundwork is complete in its separate review artifact; FW-P1 runtime work is separate from this R1 checkpoint, and FW-P2 remains gated on R1 acceptance and FW-G2.

PR [#91](https://github.com/emaharmony/prizm/pull/91) remains an open draft at head `dda3c3118c6b65be4ec023e63648155483f34c08`. The current run `run_54b6a3649a7ab3e9cadd1301d0` completed three delegated lanes and applied the approved patch once. Its configured test failed with 18 passed and 1 failed because the generated test omitted the `BLOCKED` import; the corrective Developer visit exhausted ten patch-validation recovery attempts, and the run failed at revision 584. Prizm persisted one failure report and delivered exactly one terminal notification; no fresh Reviewer ran. R1 acceptance and the roadmap 9/10 gate remain open, and the run is immutable.

The local R1 source gates passed before this plan-only correction. FW-001 adds only pure intention/candidate contracts, structural lifecycle validation, disabled-by-default `freewill` flags, and ADR 0003 documentation; its config flags have no runtime consumer and do not enable scheduling or execution. PR [#92](https://github.com/emaharmony/prizm/pull/92) remains separate. Recall is a separate repository and was not accessed in this work.

## Previous R1 delivery plan (retained for context)

Recall and R6 reconciliation are intentionally parked for a later stage. The
next slice consolidates graph and NATS action delivery behind one typed command
intake and a durable SQLite outbox. It makes delegation acceptance, progress,
deadlines, and terminal outcomes recoverable and inspectable without changing
the compatibility `workflow/v2` path.

| Order | Work | Done when |
| --- | --- | --- |
| 1 | Define one typed command and outcome contract. | Commands carry correlation, causation, idempotency key, deadline, run, and delegation identity; facts distinguish accepted, progress, succeeded, failed, timed out, and rejected outcomes. |
| 2 | Persist delivery through a SQLite outbox. | A graph transition records its command and state atomically before publish; restart and duplicate delivery preserve one effect and one terminal outcome. |
| 3 | Add delegation acknowledgements and deadline recovery. | A worker accepts or rejects explicitly, emits progress and one terminal result, and an expired or lost worker produces a correlated terminal failure. |
| 4 | Preserve compatibility and compose one report. | `workflow/v2` remains supported; graph and NATS actions use the same intake, and an event-derived report explains each command's disposition. |
| 5 | Prove deterministic delivery behavior. | Embedded NATS and fake-worker tests cover acceptance, duplicate delivery, restart, deadline expiry, lost worker, terminal failure, and correlation continuity. |

## Follow-on R1 Work

After the approval slice passes, unify the graph and NATS action paths behind one
typed intake and durable outbox. Define command, acceptance, progress, and
terminal-outcome events with idempotency keys and correlation IDs. Then add
delegation acknowledgement, worker deadlines, fan-out/fan-in, and event-derived
task/review reports.

## Session Handoff

### Cross-cutting runtime budget follow-up (2026-10-11)

The current no-default-cap request is being implemented across active runtime
entry points alongside the R1 work. The local autopatch model worker now sends
`MaxTokens: 0`, and the CLI text/native tool loops retain their two-minute
context deadlines while running without fixed iteration counts. V2 workflow
defaults and graph visualization already use the unlimited sentinel from the
active change set. The legacy wake loop remains capped by phase counts because
those counts currently drive phase transitions; remove them only after a
semantic completion contract is established. Anthropic requires a positive
`max_tokens` request field, so uncapped Prizm requests map to a 64,000-token
provider allowance; this is separate from Prizm run and workflow budgets.

| Field | Current value |
| --- | --- |
| Active roadmap IDs | R1 (event contract and delegation), with R4 dependent on the completed R1 contract; R2/R6 Recall work is parked. |
| Reviewed baseline | `origin/staging` at `b85f46a` includes the merged R1/R2 staging history; no 9/10 gate is met. |
| Current state | R1 now has a canonical typed command/outcome envelope and SQLite outbox with accept-once idempotency, leases, bounded publish retry, restart replay, deadline failure, and correlated reports. `workflow/v2` remains on its compatible durable path. The canonical graph now publishes a command containing the exact prepared role request and trusted run, role, execution, workspace, delegation, delivery, correlation, and deadline identity. `prizm serve` can compose a graph-owned NATS worker behind `PRIZM_GRAPH_ROLE_DELEGATION=1`; NATS is only a notification channel, and the worker requires the wire command to match the canonical SQLite outbox row byte-for-byte before executing through the governed `AgentRoleRunner`. Mutation proposals now support one bounded atomic multi-file unified diff under one exact approval. The approval persists the trusted base SHA/tree, expected tree, original patch hash, and all canonical paths; proposal and apply both enforce configured write roots, and restart recovery classifies the complete worktree tree as applied, not applied, or ambiguous. Governed Git patch interpretation uses `--recount` consistently for path inspection, precheck, expected-tree calculation, apply, rollback, and direction checks so incorrect model-generated hunk counts do not invalidate otherwise complete diffs; the exact original bytes remain approval-bound and no reject, three-way, unsafe-path, or content normalization mode is enabled. Governed developers expose only the atomic proposal mutation tool and receive the trusted base SHA from the runtime. The governed worker decodes proposal and typed-final envelopes as one complete JSON object, independent of member order and whitespace; atomic proposal input requires exactly non-empty string `patch` and `base_sha` fields, and embedded/fenced/multiple objects fail closed. Legacy embedded-envelope parsing remains compatible only for existing `workflow/v2` callers. A supervised wall-clock scanner wakes expired graph delegations autonomously; local resume serialization plus the durable run claimer prevents competing wake transitions. |
| PR handoff | R1 PR #89 is merged to staging. PR #86 on `codex/r6-memory-reconciliation` is ready for review after resolving the staging conflicts; Recall PR #9 has merged, while deployed-service and public scoped-route acceptance remains open. This does not claim end-to-end Recall service acceptance or completion of the broader R1 gate. |
| Next implementation decision | Live run `run_01M4M68BG82B8PFYHY1TGKNCNE` used the reviewed recount binary, unchanged registered `software-delivery-v5` graph, exact task packet, and clean `6de4579` acceptance clone. It reached canonical `apply_patch_proposal`; recount accepted the diff structure, but the indexed precheck rejected the proposed context at `internal/provider/ollama/chat.go:160` because it did not apply to that exact source. The run failed before approval or mutation, and both the isolated run worktree and source clone remain clean. Do not retry or broaden the task until the stale or incorrect patch-context mechanism is diagnosed from public evidence and a bounded repair is independently reviewed. |
| Estimated focused sessions | The remaining work is blocked on configured-provider output behavior. Once that external condition clears, budget two focused acceptance sessions: one continuous Prizm restart-through-approval/reviewer trace and one independent Roblox Factory preflight-doctor trace, followed by final evidence and PR-readiness verification. This does not complete the broader roadmap or any 9/10 score gate. |
| Evidence required before advancing | Atomic proposal tests cover add/modify/delete, malformed and oversized patches, base drift, `.git` case aliases, unsupported symlink mode, narrow write roots, no mutation before approval, one approval with multiple artifacts, exact-tree apply/recovery, unchanged state on failure, and exact approved-patch evidence. Patch compatibility tests prove trailing-newline and byte/hash preservation through the real proposal tool, wrong-count multi-file plan/apply/reverse/direction behavior with the expected tree and exact paths, and rejection of structurally malformed input. Parser regressions cover pretty and reordered canonical envelopes, patch strings containing braces, exact byte round-trip, typed-final ordering, malformed and extra fields, embedded/prose/fenced/multiple objects, and role JSON isolation. The real deterministic composition test covers pause, restart, grant, apply, post-apply validation, and terminal completion. Fresh `go build ./...`, `go vet ./...`, `go test ./... -count=1`, and `git diff --check` pass with workspace-local caches and temporary storage after the recount change. The live recount trial proves the canonical proposal reached Git semantic precheck without corrupt-patch failure and that a non-applying context fails closed without approval or mutation. Live provider completion, a completed reviewer outcome, the continuous live restart trace, and the independent real-repository acceptance trace remain required before claiming the R1 gate. |

## Update Format

At session end, update the current focus and handoff table, then append one entry
to [Work Log](WORK_LOG.md). Each entry states the roadmap IDs, changes, evidence,
open risks, and next action.

## See Also

- [Prizm Roadmap](../architecture/PRIZM_ROADMAP.md)
- [Work Log](WORK_LOG.md)
- [Multi-Agent Execution Graph](../architecture/MULTI_AGENT_EXECUTION_GRAPH.md)

### Shared-session addendum (2026-10-11)

| Field | Current value |
| --- | --- |
| Active roadmap IDs | R1 autonomous execution behavior; R1 durable delegation/outbox behavior; R4 remains dependent. |
| Completed in this session | V36 wake execution now advances on standalone phase completion signals followed by a final JSON response, with signal parsing before JSON, rejection of signal-plus-tool turns, cancellation checks, and commit/push enforcement retained through its phase. The compatible `workflow/v2` report path now removes private `<think>` blocks before accepting/persisting report content and again at the shared Discord/artifact formatter; incomplete blocks fail closed, and fenced patch/code data is preserved. No package boundary changed. |
| Evidence | Wake focused signal/parser tests pass; its focused CLI test run and `git diff --check` pass. Privacy canary and focused report-format/artifact tests pass via `go test ./internal/workflow/v2 -run 'TestReportOutputAndArtifactExcludePrivateReasoning|TestFinalReport|TestWriteReportArtifact' -count=1` with workspace-local caches. |
| Open risks | The broader CLI package suite remains blocked by unrelated approval/workspace-scope and filesystem ACL failures. Wake completion signals are model-declared; branch-mutation and commit/push gates remain enforced, but an end-to-end fake-provider loop test is still absent. |
| Next action | Coordinator reviews both implementation diffs and decides whether broader validation can run under the current temp-root permissions. |

### Public-output privacy and wake-engine follow-up (2026-10-11)

| Field | Current value |
| --- | --- |
| Active roadmap IDs | R1 autonomous execution behavior; R1 durable delegation/outbox behavior; R4 dependent. |
| Public-output boundaries closed | `internal/run` now derives `output.md` and `agent.completed.summary` from sanitized public response parsing; structured tool inputs remain unchanged and raw tool-request JSON is not copied into reports. `internal/workflow.ExecuteDelegate` sanitizes returned output and `agent.completed` payloads. API invocation sanitizes final content before citation checks and again before session persistence and completion events. `cmd serve` sanitizes resolved replies before send/session/TTS/commitment and extraction events. `internal/stage.LLMStage` sanitizes final result data while retaining raw `RunContext` output for structured tool/delegation parsing. Existing V2 report formatting/artifact sanitization remains in place. |
| Wake and V2 safeguards | Wake parsing validates the standalone completion signal and strict final JSON before sanitizing preamble and decoded prose, preserving literal `<think>` text in unified-diff hunks and rejecting malformed/private-only output. V2 rejects invalid budget values below -1 before execution. |
| Evidence | Focused canaries pass in `internal/run`, `internal/workflow`, `internal/api`, `cmd/prizm-cli` serve response, and `internal/stage` LLM stage. The earlier V2 report/artifact canary passes. Wake focused tests and the full `internal/workflow/v2` package pass. `git diff --check` passes across the changed paths. The full CLI package still has unrelated workspace/ACL and path failures. |
| Open risks | The full CLI suite remains unverified under current filesystem restrictions; no new package was introduced. |
| Next action | Coordinator reviews the combined privacy and wake-engine diff and decides whether broader CLI validation can run in a less restricted environment. |

### Stage persistence and memory-capture addendum (2026-10-11)

`PersistenceStage` now writes only sanitized public output to `output.md`; incomplete or structured tool output removes a stale prior artifact, and removal failure returns a generic stage failure. `RemembranceStage` captures only sanitized final text and skips incomplete or tool-request output. Raw `RunContext` remains unchanged for structured parsing. Canary coverage includes secret removal, fenced diff preservation, stale-artifact removal, and unchanged raw context.

**Evidence:** `go test ./internal/stage -count=1`, focused `TestSanitizeServeResponse` tests, `go build ./...`, `go vet ./...`, and `git diff --check` pass using workspace-local Go caches. No package was added.

**Next action:** coordinator review of the final privacy-boundary diff; broader CLI failures remain unrelated workspace/ACL and path failures.

### Final persistence replacement refinement (2026-10-11)

`PersistenceStage` now reconciles `output.md` even when `LLMResponse` is empty, removing stale output for empty or unsafe content. Safe output is replaced through a same-directory temporary file and rename; temp creation, write, close, or rename failure removes the prior artifact before returning a generic stage failure. Full stage tests pass, including empty-response stale-artifact and injected temp-creation failure cases. The broader CLI suite remains limited by unrelated workspace, ACL, and path failures.

### Patch grounding and reviewer-output security addendum (2026-10-11)

**Roadmap IDs:** R1 (governed proposals, exact patch grounding, and review evidence); R8 (autopatch/self-improvement remains dependent on R1 approval evidence).

- `autopatch.extractDiff` now excludes private fenced diff blocks from proposed public patches.
- Claude verdict parsing ignores verdicts inside private reasoning and fails closed for malformed, nested, or unmatched `<think>` markers.
- `gitx.PatchSourceRanges` now handles `--- ` lines inside hunks while preserving old-side source grounding for add/delete operations.

**Evidence:** focused autopatch privacy tests pass; the full autopatch suite is blocked by Windows temp-root ACL failures. The full `claudeworker` package passes. Full `gitx` and `subagent`, plus focused proposal/graph tests, pass with workspace-local `TMP`/`TEMP`. No secrets or user data were recorded.

**Open risks:** the full autopatch package gate remains unverified because of temp-root ACL restrictions; this is an environment limitation, not a passing suite.

**Next action:** coordinator review of the three security diffs and decide whether the autopatch suite can be rerun with an allowed temp root.

### Final autopatch parser review (2026-10-11)

Autopatch diff extraction also rejects malformed or nested think-like tags before selecting a diff. Focused canaries pass. Independent review found no remaining P1/P2 issues; the local changes are ready for commit review.

### Unlimited-default validation handoff (2026-10-11)

**Roadmap IDs:** R1 runtime execution behavior; R8 autopatch/self-improvement depends on the R1 governed execution path.

A full `go test ./...` attempt exposed stale CLI manifest expectations (60k instead of `UnlimitedTokens`) and two shipped template scenarios that still expected the removed default iteration caps. The CLI assertion now follows the unlimited default. The shipped templates retain explicit `-1` unlimited defaults, and the scenarios now distinguish those defaults from separate opt-in traversal-exhaustion cases. Full `internal/workflow/multiagent` tests pass.

**Next action:** rerun `go test ./...` and record any remaining failures before final validation.

### Full-suite validation resolved (2026-10-11)

The pending full-suite rerun is complete: `go test ./...` exited 0 using workspace-local `GOCACHE`, `GOMODCACHE`, `TMP`, and `TEMP`; 88 packages passed, 5 had no test files, and none failed. This resolves the prior pending validation note. `go build ./...` and `go vet ./...` also passed earlier with workspace-local caches.

**Next action:** proceed with coordinator review and commit preparation for the validated local changes.

### Staticcheck U1000 cleanup handoff (2026-10-11)

**Roadmap IDs:** R1 runtime execution behavior and governed proposal handling; R8 remains dependent on R1 approval and provenance.

Removed two unreferenced compatibility helpers flagged by Linux CI: the singular proposal-artifact wrapper and the superseded unphased prerequisite-budget check. The plural artifact resolver and phased budget checks remain in place, including the no-cap behavior.

**Evidence:** local `staticcheck ./...` (2026.1/v0.7.0), `go vet ./...`, `go build ./...`, `go test ./internal/subagent ./cmd/prizm-cli -count=1`, and `git diff --check` pass. The default Staticcheck cache was inaccessible, so its cache was redirected to a workspace-local directory.

**Open risks:** the CI action resolves its `latest` Staticcheck version on Linux; local validation used v0.7.0 on Windows.

**Next action:** coordinator review, then confirm PR #87's Linux lint job against this commit.

### Local rebuild and test serve (2026-10-11)

**Roadmap IDs:** R1 durable event/outbox runtime and governed execution; R8 remains dependent on R1 approval and provenance evidence.

Built the CLI from checkout `codex/r1-event-outbox` at `c30ca7f` with the existing workspace-local Go caches. Replaced the verified repository-owned service and started the rebuilt executable at PID `6700` from `D:\_projects_\prism\.tmp-prizm-c30ca7f.exe`. The loopback health endpoint at `http://127.0.0.1:8321/health` and API status at `http://127.0.0.1:8322/api/v1/status` both return HTTP 200; the API reports `running` with six agents. Startup diagnostics are in `logs/prizm-local-c30ca7f.out.log` and `logs/prizm-local-c30ca7f.err.log`.

**Open risks:** the process is healthy, but Discord is not ready because the host denied outbound gateway access; Blender MCP initialization also failed, and context compression fell back after Ollama returned 410. The API is bound to loopback with no configured auth token, as expected by the local configuration. No external service or provider completion is claimed.

**Next action:** test the R1 flows through the local API/dashboard. Recheck Discord and Blender MCP only in an environment where their required services are reachable.

### Live real-provider task smoke (2026-10-11)

The requested read-only task did not reach a provider. The service was healthy before and after (`/health` returned `ok`; `/api/v1/status` returned `running`) under unchanged PID 6700 (`.tmp-prizm-c30ca7f.exe`, started 2026-10-11 21:20:09 -04). `POST /api/v1/agents/scout/invoke` returned HTTP 403, `agent "scout" is not invocable via API`; all six configured agents report `invocable_via_api=false`. No invocation/run ID or event trace was created, and status task counters remained unchanged at one pre-existing failed task. `/api/v1/multiagent/definitions` is empty. The alternate workflow-start API launches general project work, so it was not used for a read-only request. Effective task/provider budgets are not exposed by the status/config API response.

**R1/R8 evidence and risk:** this confirms the API refuses before provider execution, but it does not confirm real-provider completion or task-loss recovery. There was no accepted task to silently disappear; no retry, timeout, or termination occurred. R1/R8 live execution confidence remains unverified.

**Next action:** configure an explicit read-only test entry point (agent API opt-in or registered read-only workflow) and rerun with durable task/run ID and event inspection. Keep the opt-in scope limited to the test agent.

### Follow-up: isolated live provider lifecycle (2026-10-11)

A separate, bounded `prizm graph run` used the current `prizm.yaml` provider and an isolated temporary Git workspace. The definition compiled with ceilings of 2 transitions, 2,000 tokens, 2 local iterations, 1 global retry ceiling (0 retries for this role), 5 minutes total, and 4 minutes for the role. It persisted run ID `run_01M4PWAZFPZPDS82VJF95VAGE6` before provider execution. The provider returned HTTP 429 on model turn 1; Prizm recorded `run.started` (`evt_01M4PWAZV5WS1F6R86817TXCW4`), `role.entered` (`evt_01M4PWAZVARRSG0XM7ENV52VZJ`), and terminal `run.failed` (`evt_01M4PWB6AQYX862HTDA6734B78`) with the same reason. Status and report both show terminal `failed`; no provider output or file-tool call completed, and no retry or timeout occurred.

**Updated R1/R8 evidence:** the accepted CLI graph task was not silently lost; it became a durable, queryable terminal failure before the five-minute run cap. This still does not demonstrate successful real-provider work or full recovery. The live service remained unchanged and healthy. Effective model usage is unavailable because the provider rejected the request before returning usage.

**Next action:** retry one bounded read-only run after the provider stops returning HTTP 429; then inspect success/failure events and workspace cleanliness before claiming provider work completion.

### Follow-up: isolated local Ollama lifecycle (2026-10-11)

The local installed `qwen3.5:9b` was available and used through a temporary minimal config without changing the running service or its configuration. A one-role reviewer graph allowed only `read_file`; token and iteration budgets were explicitly unlimited, with two transitions, one global retry ceiling but zero retries on the role, a 3-minute run deadline, and a 2-minute role deadline. Run `run_01M4PWEE6MX1FCE76G3WYANSKF` was persisted before provider execution. The model emitted a `read_file` request, but tool execution failed; the CLI log exposed only `execution_error=true`, and the canonical events do not preserve the underlying tool error. The later reviewer response did not satisfy the strict output contract; the durable terminal reason is `multiagent: invalid structured output for role "reviewer": invalid character 'T' looking for beginning of value`.

The run has `run.started`, `role.entered`, and terminal `run.failed` events (`evt_01M4PWEEE60V25QWRV6YETY9T8`, `evt_01M4PWEEEAEPPE2629AAPSTPY3`, `evt_01M4PWF669HAN44YZYBKJFDHZN`). No retry or timeout occurred. Runtime logs show three model turns, while the durable failed role state reports zero local iterations and no token usage. The main service remained PID 6700 and healthy with unchanged task counts.

**Updated R1/R8 evidence:** the graph task remained observable and reached an explicit terminal failure, but the real provider task did not complete. Failed-run observability loses useful tool-error and usage/iteration details, so this evidence does not establish recovery or successful work.

**Next action:** inspect the read-file tool request contract and preserve tool failure and partial usage/iteration data in the durable failed-role record. Rerun one bounded read-only task only after those failure causes are understood; do not infer success from provider output alone.

### Final follow-up: successful isolated local-provider response (2026-10-11)

A third isolated graph run used local Ollama `qwen3.5:9b` with a reviewer role configured with `allowedTools: []`, one visit, and zero role retries. The graph's token, iteration, and global retry caps were omitted (reported by `graph inspect` as unlimited); transitions were capped at 2, graph wall time at 3 minutes, and role time at 2 minutes. Run `run_01M4PWJHYXC7SH5E0N1PB47ZNT` completed in one model turn with 1,689 prompt and 37 completion tokens. Durable status/report give `completed`, `review_approved`, and terminal reason `review approved`; events include role.completed (`evt_01M4PWJMQSYWHKPDE7GD5G72YX`) and run.completed (`evt_01M4PWJMR2JWC17K3F5PH17ZWH`). The process returned exit code 0, with no retry, timeout, or cancellation.

**R1/R8 evidence and limits:** this confirms one real local-provider graph task can return a valid structured final and reach a durable successful terminal state. It had no tools enabled, so it does not demonstrate README/file work, tool execution, process-crash recovery, or full project execution. Earlier cloud and local read-file attempts remain terminal failures (cloud 429; local read-file execution error followed by invalid structured output). The main service remained PID 6700 at `.tmp-prizm-c30ca7f.exe`, same start time; `/health` remained `ok`, `/api/v1/status` remained `running`, and both loopback ports 8321 and 8322 remained listening under PID 6700. The short-lived graph CLI exited; no graph process remained. The isolated source workspace stayed clean. A temporary process enumeration API was access denied, but direct process lookup and netstat verified the main PID and its listeners.

**Next action:** fix and persist read-file tool errors and failed-turn usage/iteration metrics, then run a bounded read-only tool acceptance test. Keep crash-recovery evidence separate; this smoke did not kill or restart any process.

### Evidence correction: read-file retry evidence belongs to separate runs (2026-10-11)

The prior local Ollama lifecycle note describes only run `run_01M4PWEE6MX1FCE76G3WYANSKF`. Its durable report still records the later strict-reviewer JSON decode failure and zero saved failed-attempt usage/iterations; its tool error detail was not durably retained. The successful read-file retry evidence came from a separate investigator rerun, `run_01M4PWTKBPE493XNW2TFWN0RQA`: turn 1 supplied invalid `start_line=0` and received `parameter "start_line" must be a positive integer`; turn 2 successfully read 1,263 bytes; final structured output then failed. This demonstrates one tool retry succeeding in that distinct run, not completion of the original run or a successful graph task. Other investigator runs either reached context deadline after repeated reads (`run_01M4PWX2PA75F882QPZQ351ZAE`) or completed without calling read_file (`run_01M4PWWN4XSFYQKDHVHYF9ZPNT`); neither is successful read-file evidence. The successful no-tool run above remains the only successful task in this smoke series.

## R1 handoff: durable retries and accepted coding task evidence (2026-10-12)

The shipped `software-delivery` template/reference defaults no longer impose implicit aggregate retry or 30-minute task-duration ceilings; positive limits explicitly authored by a workflow remain authoritative. A new immutable template version was registered for acceptance. Strict run ingress now rejects unknown task keys and blank descriptions before persistence, and terminal report projection uses the durable task description and tester validation evidence. Current default-parallel `go test ./... -count=1`, `go vet ./...`, `go build ./...`, and all seven dashboard JavaScript tests pass.

A real `glm-5.3:cloud` run (`run_ab78d1b310fc9568fefc209851`) completed planner, developer, tester, and reviewer. It applied only the approved two-row 401/403 retry classification change in the isolated worktree, passed `go test ./...` there (exit 0), and received `review_approved`. Restart with approval pending preserved the proposal identity; repeating the run-scoped grant was an idempotent no-op. The rebuilt report and single completion notification are queryable. A visual browser screenshot remains unverified in this environment, and this one success does not satisfy the roadmap's multi-task R1 gate.

**Next action:** coordinator review the full feature diff and acceptance evidence; only then authorize branch/commit/push/PR preparation. Continue remaining R1 scenarios and record browser/UI validation when a supported browser surface is available.

### R1 acceptance status correction and verification (2026-10-12)

- The accepted live task remains `run_ab78d1b310fc9568fefc209851`, with completed status, `review_approved`, the approved two authentication test rows, and a persisted successful `go test ./...` result from the owned task worktree. The run-scoped duplicate grant remains a no-op; the persisted report was reconstructed from durable task/validation evidence without changing the terminal event history. Exactly one dashboard completion event is in the outbox.
- Final current-tree checks on branch `codex/durable-task-retries`: default-parallel `go test ./... -count=1`, `go build ./...`, `go vet ./...`, and all seven dashboard JS tests passed. A credential projection test covers separate `--token` values, `--password=`, `api_key=`, and Authorization/Bearer arguments without retaining their values.
- The suite exposed an existing Windows symlink containment failure reproduced on the clean `6de4579` source snapshot. `internal/safety/path.go` now requires a resolvable root, reconstructs genuinely missing descendant components in forward order, and fails closed when an existing parent cannot be resolved (Windows returned Access is denied for the symlink). The symlink-escape test, missing-root test, nested missing-child path test, and full safety/tool package tests pass.
- Fetched `origin/staging` is `d7f76ef`; its tree hash equals the prior feature HEAD `c30ca7f`, so the new feature branch starts at staging without carrying the old 55-commit history. All feature edits remain uncommitted for coordinator review. Workspace caches, `.tmp/`, and unrelated temporary artifacts are excluded from the proposed commit.
- Headless Chrome successfully captured the served run page at `http://127.0.0.1:20822/multiagent-run.html?run=run_ab78d1b310fc9568fefc209851` into untracked `.tmp/dashboard-proof.png`. The rendered page shows the completed badge, review-approved terminal outcome, and one task-completion timeline entry; its DOM has no retry countdown text. The reference workflow graph is empty in the returned graph snapshot. The run page exposes the latest handoff inspector and the runs list exposes an Open final report link; the successful report fields were verified through the API, but the current screenshot does not show the report opened in the UI. Treat the visual report-opening step as still pending. The child IAB could not be shown from this worker session.

**Next action:** coordinator reviews the final evidence and decides whether the dashboard report-link visibility is sufficient or requires a human UI check before authorizing commit/push/PR. R1 overall and its remaining multi-task roadmap gate stay open.

### Dashboard report link verification update (2026-10-12)

The run list was rendered from `http://127.0.0.1:20822/multiagent-runs.html`. Its row for `run_ab78d1b310fc9568fefc209851` displays `Completed` and an `Open final report` link whose exact target is `/api/v1/multiagent/runs/run_ab78d1b310fc9568fefc209851/report`. The served report was also opened in headless Chrome from that target and captured at `.tmp/dashboard-report.png`; the browser-rendered JSON shows the original objective, `tests_executed: go_test_all: passed (go test ./...)`, `validation_results` status `passed` with exit 0, `test_outcome: passed`, reviewer `review_approved`, and final status `completed`. The run detail screenshot `.tmp/dashboard-proof.png` shows the Completed badge and approved terminal outcome; its DOM contains zero retry-countdown text. The runs list includes one completed row for the target run. This closes the direct browser/report-link acceptance check. Screenshots and DOM captures remain untracked temporary evidence.

**Next action:** coordinator reviews the complete packet and decides on commit/push/PR authorization. R1 overall and its remaining multi-task roadmap gate remain open.

### Commit and PR handoff (2026-10-12)

Feature commit `b798578f5b7ac175b94fed6d5f8036811625e3d8` is pushed on `codex/durable-task-retries` from `origin/staging` `d7f76efbd913b165bd695ff295a051e74cf828c2`. Pull request [#89](https://github.com/emaharmony/prizm/pull/89) targets `staging`; it is open and not a draft. At handoff, CI jobs `lint-linux` and `test-linux` were running, with `test-windows` and `test-python` queued. The tracked worktree is clean; pre-existing caches and temporary directories remain untracked and are excluded. No merge was performed.

**Next action:** CI follow-up on PR #89 resolved the deprecated `Temporary` classifier and three concrete gates; verify the newly pushed head's CI. R1 overall and its additional roadmap scenarios remain open.


### R1 terminal fan-out diagnostics handoff (2026-10-13)

PR #91 remains a draft checkpoint; the real Factory acceptance run `run_9544229c6a3b2158bf82ddf6e6` failed before proposal, apply, configured validation, or final review. Its authoritative durable DB record shows planner failure after three visits with `tool/tool_execution_error`; developer, reviewer, and tester have zero durable visits. The separate event summary contained lane failure IDs/statuses, but the DB did not classify or persist child origin. The R1 review worktree was merged with current staging `31a6ee783691c7a59005d6afc2b064ad73859258`; terminal child failures preserve trusted retry counters and allowlisted failure/schema details through durable join failure, child event, and revalidated report projection. Unknown errors stay unknown and nonretryable.

Next: preserve the immutable failed run and use the bounded reconciliation result to distinguish base-tree, expected-tree, and ambiguous outcomes before any operator-approved recovery. R1 remains incomplete until the same approved task completes configured validation, fresh review, and final report/notification checks. FW-P1 (FW-002/003/004) remains separate follow-on work.

**Current reconciliation diagnostic update (2026-10-13):** the PR #91 review worktree records a fixed reconciliation code and validated observed tree hash before pausing an ambiguous approved apply. Raw errors, paths, and contents are excluded. Focused tests, `go build ./...`, `go vet ./...`, default-parallel `go test ./...`, `staticcheck ./...`, and `git diff --check` pass on the current review worktree. The current live run remains unchanged and unresumed pending rebuilt-service reconciliation evidence.

### R1 live acceptance checkpoint (2026-10-13)

PR #91 remains a draft; R1 acceptance is still open. The isolated Git trust fix binds safe-directory handling to the verified run-owned worktree and approved base without changing global Git configuration. `go build ./...`, `go vet ./...`, full `go test ./...`, `staticcheck ./...`, the focused Git/CLI tests, and `git diff --check` passed on the reconstructed PR worktree. The reviewed source delta is seven Git/CLI source and test paths.

The previously approved run `run_eaa180f0f12345e1d3adb2ceb7` was resumed once through the existing API after trusted preflight proved the exact base and approved worktree binding. Its approved patch applied once: one apply-start event and one apply-success event share the same apply key. The resulting worktree tree matches the approved expected tree, and only `tests/test_production_e2e_fake.py` is modified there. The configured `factory_pytest_selected_v1` command ran in the run worktree and exited 1 after 3.578 seconds: 4 tests passed and 15 errored during setup with Windows access-denied errors while cleaning paths under the configured pytest basetemp. All 31 parsed denied paths were inside the shared acceptance basetemp. The basetemp was left untouched. No review ran; the run is terminal failed. Exactly one terminal dashboard notification was delivered.

**Next action:** preserve this immutable failed run. Diagnose the Windows basetemp cleanup failure, then use a fresh run-owned basetemp and a newly approved proposal/profile binding for any corrective acceptance. Do not reuse this grant, edit the failed run, or claim R1 complete. PR #91 remains draft; no merge occurred; R1 acceptance remains incomplete.
### R1 capability preflight correction and next acceptance (2026-10-13)

The failed corrective request `run_1c2b` is immutable and has one delivered terminal failure notice. Its planner failed before provider execution because the configured `planner-default` agent lacked the required `plan` capability; the safe failure code was previously lost as `unknown/unknown`. The R1-only branch now preserves the allowlisted `governance/capability` classification through the delegated outcome without exposing the private error reason or enabling retry. The proof configuration adds only the workflow-declared capabilities (`plan`, `code`, `test`, `review`) to the four corresponding agents; its recorded config hash is `C8B3C6B1B6BE9F756A6ADD70FFFD0438FCAF88AB359184D253E0EADF2180D183`. The running proof service has not loaded this configuration, and no new task has been submitted.

R1-only checks on base `7ce5fa9c936300d09383c1948f61b9b9b8ac8828` passed: build, vet, full Go test suite, staticcheck with test-inclusive package loading, focused delegated failure tests, and `git diff --check`. The six-file source delta is limited to the capability classifier/outcome propagation and regressions. PR #91 remains draft; no merge or publication occurred. R1 is incomplete: the next acceptance must use the refreshed proof config/profile binding, a fresh nonexistent served basetemp, the full owned Factory workspace, three parallel lanes, and a newly reviewed proposal/approval. The earlier apply-once run and failed validation remain preserved. FW-P1 remains a separate follow-on, and Recall is a separate repository untouched by this work.

**Next action:** prepare and verify the R1-only proof binary/config/profile and service identity, then return the exact packet for review before submitting a new linked acceptance task. Do not reuse either failed run, approval, or basetemp.

### Current R1 handoff (2026-10-14)

The R1 review worktree is `codex/r1-owned-worktree-recovery` at `7ce5fa9c936300d09383c1948f61b9b9b8ac8828`, with 14 modified tracked paths (12 Go paths and these two documentation files). The reviewed delegation fix carries the trusted original task separately from the lane task through the durable join and dispatched request; prompt construction presents both. Legacy nil fields remain omitted, mismatched parent-task data fails validation, and original task text is excluded from event projections. Source inspection confirms the pre-fix delegation path overwrote `RunView.Task` with the lane task before prompt construction. The failed live run no longer retains its completed child join descriptions, so this source finding does not prove that it caused the latest proposal failure.

Focused prompt, legacy-wire, restart/replay, forged-parent, and event-privacy tests pass. On this frozen candidate, `go build ./...`, `go vet ./...`, `go test ./... -count=1`, Staticcheck `./...`, and `git diff --check` all exited 0. Staticcheck was rerun with `GOPACKAGESDRIVER=off`, `GOFLAGS=-buildvcs=false`, and the D-owned caches; `go list -test ./...` resolved 277 package-pattern entries. A separate proof-v4 CLI build exited 0 from this source, HEAD, and 12-file Go manifest SHA-256 `4A4F32B020DA512533E4D3C34D0C922E438C917110C8DFFB6E9AC2B3A68AE891`; its binary SHA-256 is `1B7533B6BBBF858CCFE90E5A24CD86FD2D9D46C9AA3DC1C01BACF08FF178894C` at `.tmp/factory-r1-corrective-baseline/proof-v4/bin/prizm-cli.exe`. The running v3 service was not restarted.

The latest weak-proposal run `run_8319183840de58c95c36763e94` was denied through the existing approval API, applied nothing, and ended failed with exactly one delivered terminal notice. It is immutable, as are earlier failed/provider/setup runs. No successful real coding task or complete R1 acceptance is established. PR #91 remains draft and unmerged. FW-P1 remains separate; Recall is a separate untouched repository.

**Next action:** coordinator reviews the new source/binary provenance and a corrected task-06 request before a guarded service restart or submission. Preserve the current proof service and old runs; require same-branch/worktree/baseline plus per-gate PASS evidence on both test attempts. Obtain a fresh proposal and approval, then validate, obtain fresh review, and verify exactly one terminal report/notice before calling R1 complete.
### R1 served validation follow-up (2026-10-14)

The proof-v4 run `run_54b6a3649a7ab3e9cadd1301d0` passed the reviewed fan-out and applied its sole approved patch once. The configured `factory_pytest_selected_recovery_v1` command ran in the run-owned worktree and returned exit 1: 18 tests passed and the new blocked-resume test failed with `NameError` because `BLOCKED` was used without importing it from `production.evidence`. This is a test-source defect, not a basetemp setup failure. The tester recorded `tests_failed`; developer visit 2 is waiting on the canonical delivered command, with no terminal outcome or later correlated role/tool event observed as of 2026-10-14 21:06Z. The run, applied tree, and validation result remain unchanged; do not rerun pytest manually or reuse this approval. Worker accepted status is not evidence that `RunRole` began: the current worker records acceptance before runtime construction and has no persisted start/elapsed marker. R1 is incomplete; PR #91 remains draft.

**Next action:** continue observing only the current developer visit until its canonical result/deadline. Review any new proposal for the missing import and the original required assertions before another approval. Add a bounded worker-stage trace as a separately reviewed follow-up; do not infer active execution from accepted status alone.

### R1 Tester outcome and reserved-final tool recovery follow-up (2026-10-15)

The follow-up run `run_01M505NB4QXFHZFVEMJVSVGF8F` is terminal and unchanged.
Tester completed with `validation_status=passed` and `LastOutcome=tests_failed`,
so the declared `tests_failed -> developer` edge correctly scheduled Developer
visit 2. The strict Tester contract permits a failed result when another
reported check is nonpassing and has failure evidence or a reproduction;
configured profile success alone does not override the Tester result.

The reserved-final guard now reports a rejected tool request as the allowlisted
`invalid_final_schema` safe failure. The request is rejected before execution,
and recovery stays within the shared durable role limit. Empty or unclassified
final responses still fail closed. Run metadata does not identify the response
shape that caused its generic terminal failure; raw provider content remains
uninspected.

**Evidence:** focused `go test` passed for the reserved-final tool request,
empty final response, parser-classified reserved-final failures, durable
recovery scheduling, initial-plus-ten exhaustion, retry classification, and
cancellation. On the exact worktree at HEAD `4097d5a5f43b7f7086650391f41e494bd29bef05`,
`go build ./...`, `go vet ./...`, uncached `go test -count=1 ./...`,
`staticcheck ./...`, and final `git diff --check` all exited 0. These tests do
not identify the response shape in the immutable provider run.

**Next action:** coordinator reviews the minimal source/test and documentation
diff before any commit or publication. R1 served acceptance remains incomplete;
do not resume the terminal run.

### R1 strict unified-diff proposal preflight (2026-10-15)

On the source snapshot at `0232ca600ba2ab7e1675c9583061b77353a6fd33`, patch
planning, expected-tree calculation, apply/rollback, direction checks, and path
extraction now use strict Git unified-diff parsing without `--recount`.
Incorrect hunk counts fail before the approval store is reached. The existing
typed no-effects correction continues to feed bounded feedback to the model and
consume the shared role retry allowance; successful application remains bound
to its persisted patch plan.

**Evidence:** focused Git, tool, subagent, and multiagent tests passed. The
malformed-hunk regression proves no approval request is emitted, no approval is
saved, and the worktree stays clean; existing valid multi-file proposal/apply
and typed correction/retry tests pass. `go build ./...`, `go vet ./...`,
`go test ./... -count=1`, `staticcheck ./...`, and `git diff --check` passed with
D-drive caches and the elevated Windows temp setup. No served run, live
approval, or provider prompt was accessed. R1 remains partial and the live
acceptance gate is outstanding.

**Next action:** review the local commit, then use a separately authorized fresh
served run to verify malformed proposals receive correction before approval and
that the corrected proposal is approved, applied exactly once, validated, and
resumed. Do not reuse the immutable failed run or its proposal.

## Current Handoff: R1 strict patch hunk preflight (2026-10-15)

**Roadmap:** R1 remains incomplete. Starting from the published PR #91 tree,
`internal/gitx` validates each unified-diff hunk's declared old/new counts and
requires the body to consume those counts exactly. It rejects surplus or
missing lines and text left after completed hunks before Git prechecks. Shared
patch planning applies the rule to clean and trusted-tree plans, so malformed
proposals fail without persisting or emitting approval. No package boundary
changed.

**Evidence:** parser and planning coverage exercises the 19-header/21-addition
case, excess removals, incomplete counts, trailing text, context, and the
no-newline marker. A tool-boundary regression confirms malformed input creates
no approval request or stored approval and leaves the workspace unchanged.

**Next action:** complete focused and repository-wide validation on this PR
branch, then coordinator review. A fresh, separately authorized served R1
acceptance remains necessary; do not resume a terminal run.

### R1 CRLF compatibility in strict patch preflight (2026-10-15)

The strict parser removes a terminal carriage return only from its local line
view before matching hunk headers. Patch bytes passed to Git and used for the
approval-bound hash remain unchanged. Count checks and trailing-line rejection
apply equally to CRLF hunks.

**Evidence:** CRLF regressions cover valid counts, the no-newline marker,
surplus-line rejection, and a new-file planning path that retains the original
patch hash. Repository-wide validation on this branch is pending.

**Next action:** finish focused and full validation, then coordinator review.
R1 served acceptance remains incomplete and requires a separately authorized
fresh run.

## Current Handoff: R1 cancellation precedence at durable retry boundary (2026-10-15)

**Roadmap:** R1 remains incomplete. `DurableRuntime.Resume` now checks the
persisted cancellation request before recovery/drive can resume a due
`role_retry`, and `Cancel` plus the retry boundary share one terminal
checkpoint path. That path accounts accumulated retry iterations, recovery
count, token usage, and retry history before clearing waiting state. It emits
the cancellation event through the durable outbox exactly once; terminal
Resume remains idempotent. No package boundary changed.

**Evidence:** the regression persists cancellation while a run claim is held,
advances beyond retry due time, releases the claim, and resumes. It confirms no
provider retry starts, the run/report/dashboard are cancelled with the supplied
reason, retry waiting is cleared, and a repeated Resume does not duplicate the
cancellation event. Focused tests, `go build ./...`, `go vet ./...`, uncached
`go test -count=1 ./...`, `staticcheck ./...`, and `git diff --check` passed.

**Next action:** coordinator review, followed by a separately authorized fresh
served R1 acceptance. No live provider or service was used for this change.

### Cancellation safety during ambiguous execution recovery

Cancellation finalization now defers while a role execution is still
`CheckpointRoleRunning`, while the run is waiting for `execution_reconciliation`,
or while retry state is non-replayable or carries possible/unresolved/unattributed
mutation evidence. The request remains durable. Recovery preserves the
reconciliation checkpoint before cancellation can become terminal; safe retry
boundaries still cancel before invoking the provider.

**Evidence:** a regression starts a mutating tool, simulates a process crash,
persists cancellation while the run claim is held, and resumes. The run remains
paused for reconciliation with mutation evidence and the request intact; it
does not invoke the runner or emit a terminal cancellation event. Focused and
full repository validation passed.

**Next action:** coordinator review and separately authorized served R1
acceptance; no live provider behavior is claimed.

## Current Handoff: R1 served retry failure origin (2026-10-16)

**Roadmap:** R1 remains incomplete. Served run `run_8b0136a552a09b58a015757442` used the approved `ollama/glm-5.3:cloud` provider through Prizm's served API. It consumed one initial attempt and ten retries, then ended with `retry_exhausted` for `provider_transient/provider_turn_failed`. No proposal, apply, or validation occurred; the isolated clone stayed untouched. PR #91 remains draft.

The runtime now derives the retry origin through the existing failure classifier, stores only the allowlisted origin with durable retry state, and includes the safe origin (including `unknown`) in scheduled and exhausted retry events. Unknown errors remain unknown; raw error text is excluded. The regression exercises the real durable scheduling and exhaustion path for both known provider origin and unknown origin.

**Evidence:** the focused durable retry-origin regressions passed. `go build ./...`, `go vet ./...`, uncached `go test ./... -count=1` (with loopback and workspace-local temporary/cache paths), and `git diff --check` passed. The local Ollama context scout was unavailable because port 11434 access was denied; targeted source discovery followed the documented fallback. No package boundary changed.

**Risk:** this run demonstrates bounded retry exhaustion and terminal reporting, not successful code delivery. R1 acceptance remains open.

**Next action:** coordinator review of this exact candidate, then a fresh isolated served task after the provider availability issue is addressed. Require a reviewed proposal, explicit approval, exactly-once apply, configured validation, resume, and one final report before claiming R1 completion or removing draft status.

## Current Handoff: R1 safe provider retry metadata (2026-10-18)

**Roadmap:** R1 remains incomplete. The second served run `run_5196b66a70ec7f464b3f65d2cb` exhausted one initial provider attempt plus ten retries before any proposal, approval, apply, configured validation, test result, or workflow transition. Diagnosis found that Ollama's chat transport discarded HTTP status and `Retry-After`, while the subagent boundary reduced failures to a generic retryable code.

The provider boundary now returns only an allowlisted numeric HTTP status and parsed Retry-After duration from both Ollama `/api/chat` and legacy `/api/generate`. Same-target retry loops in Ollama and provider failover are removed so the durable role scheduler owns recovery. Failover still makes one ordered pass over configured targets; this fallback fanout is bounded by the configured list and belongs to the current role attempt. Retryable HTTP/network failures retain bounded status/delay through role state and scheduled, exhausted, and run.failed events; 401/403 and other provider configuration responses terminate without automatic retry. Response bodies and arbitrary provider text remain excluded. No package boundary changed.

**Risk:** in a multi-target chain, a transient earlier-target failure followed by terminal auth failure on the last target may be classified from that last error and suppress durable retry. This risk is limited to multi-target failover; the current deployment's target count has not been established. These source tests also do not prove the cloud provider will complete a task. R1 still needs a successful fresh served task through proposal, explicit approval, exactly-once apply, configured validation, review, resume, and final report. Keep PR #91 draft and R1 incomplete.

**Validation:** focused provider, subagent, and multiagent retry tests passed, followed by uncached `go test -timeout 10m -count=1 ./...`, `go build ./...`, `go vet ./...`, and `git diff --check` after the failover and legacy generate-path fixes. The build exited 0 with a benign warning that Go could not write its stat cache under the global module cache; the configured Go build/test cache and temporary paths were inside the candidate worktree.

**Next action:** independent review of this candidate, then rebuild Prizm and rerun the isolated served acceptance with `ollama/glm-5.3:cloud`; inspect the bounded HTTP status and Retry-After metadata if it fails again.

## Current Handoff: PR #91 served acceptance retry exhausted (2026-10-22)

**Roadmap:** R1 acceptance remains incomplete. On the isolated exact-head candidate service, the previously authorized `software-delivery` v1 request was submitted unchanged (SHA-256 `6BD2CA13898A5EDCA61BA80D8681B606CB85C9FCBE09304E01863FF00B0AA845`) using the configured `ollama/glm-5.2:cloud` role mapping. Run `run_dee1e84929ae92a870fb6a7b66` reached a planner `plan_ready` handoff, but the developer role did not produce a valid proposal. Its durable event trail records ten recoveries and terminal `retry_exhausted` on attempt 11 (`failure_class=schema_correction`, `failure_code=invalid_response_schema`, `failure_origin=unknown`, `max_recoveries=10`). One intermediate failure was `invalid_proposal_diff`. There were no proposal, approval, apply, configured validation, review, or final report events.

**Evidence:** terminal snapshot status `failed`; developer role failed with `retry_exhausted`; planner completed; no proposal-related events. The run's generated workspace/artifacts remained in the isolated Factory clone and no candidate proposal was applied. The exact PR remains open, draft, base `staging`, head `b2ec53de5a7a3fb6a08bb66634b8fc6ab6bdee8e`, GitHub `MERGEABLE` / `CLEAN`, with the four existing CI jobs successful. The local follow-up candidate remains uncommitted and unpushed; its repository test/build/vet/diff-check results are recorded in the preceding handoff. No PR metadata or remote branch was changed.

**Risk:** the JSON/schema and proposal-diff recovery path improved the planner's ability to finish planning, but the required provider output still failed structured-output validation through all ten configured recoveries. `failure_origin=unknown` does not establish a transport/provider cause. Green CI on the older remote head and a planner handoff do not satisfy R1 or PR readiness.

**Next action:** inspect why the GLM developer response remains schema-invalid using safe diagnostics only, preserve the configured provider and request identity, then run a fresh isolated acceptance. Keep PR #91 draft until a valid proposal is reviewed, explicitly approved, applied exactly once, validated by configured checks, reviewed, resumed, and reported. Obtain independent review and fresh CI for the candidate before any push; do not merge.

## Acceptance Record: R1 proposal pending approval (2026-10-22)

**Roadmap ID:** R1 remains incomplete. On the isolated candidate service, exact authorized request body SHA-256 `6BD2CA13898A5EDCA61BA80D8681B606CB85C9FCBE09304E01863FF00B0AA845` and `software-delivery` v1.0.1 used the unchanged configured Ollama `glm-5.2:cloud` mapping. Run `run_6226c7988a6a938aaa4b98873d` reached a developer proposal after planner/schema retries. Proposal `prop_01M5JZA1663JYB9QA2ZZ4M6C15` is pending approval `appr_01M5JZA1665SZ0Y7S9RDRGWFBP` for one `apply_patch` path, `tests/test_production_e2e_fake.py`, against base `dc8dfedabb3870e747c9bf892a5164e52444fdd4`. No approval or apply occurred; no configured validation, reviewer, or final report exists.

**Evidence:** the durable retry record confirms the `invalid_proposal_diff` correction was preserved intact at 394 bytes and contained the required `apply_patch_proposal` envelope, complete diff requirement, and trusted base SHA instruction. Later generic `invalid_response_schema` recoveries were followed by a valid proposal. The proposal diff imports `BLOCKED`, `PASS`, and `adjudicate_readiness` and adds a mixed PASS/BLOCKED test asserting the blocked criterion prevents production readiness. Focused multiagent tests passed; CLI build and `go vet ./...` passed. Repository-wide `go test ./...` printed passing results through dozens of packages but was stopped after 4m55s before completion; no failure was reported. Remote PR #91 remains untouched, open, draft, base `staging`, head `b2ec53de5a7a3fb6a08bb66634b8fc6ab6bdee8e`.

**Risk/next action:** R1 remains blocked at the explicit proposal approval gate. Review the pending diff and obtain user approval before any apply. Then require exactly-once apply, configured validation, review, resume, and final report. Keep PR #91 draft and unpushed until that acceptance completes, followed by independent review and fresh CI; do not merge.
## Current Handoff: R1/G1 hermetic worker-loss continuity (2026-11-01)

The branch `codex/r1-g1-lost-worker-continuity` is published as open PR #124
([github.com/emaharmony/prizm/pull/124](https://github.com/emaharmony/prizm/pull/124)),
based on fetched `origin/staging` at
`b53dd64debeab0db95185efd192f4439af49eb70`. Its single milestone adds the
hermetic approved-apply worker-loss recovery regression and truthful handoff
documentation; the C worktree and untracked `.tmp` evidence remain untouched.

Verification passed: the full `internal/workflow/multiagent` package suite,
`go build ./...`, `go vet ./internal/workflow/multiagent`, the focused
worker-loss test, and the adjacent real atomic approved-task test. The focused
test proves the real approved mutation is not repeated after restart and that
validation, tester, reviewer, and terminal report evidence complete once.

This is hermetic continuity evidence only. R1/G1 still lacks a provider-backed
continuous approval -> apply -> verify -> resume -> reviewer trace with an
in-flight service worker loss, so FW-G2 remains gated and no full R1 claim is
made. PR #124 is open for independent review; do not export source or widen
permissions from this test.

## Current Handoff: FW-003 scored Freewill proposals (2026-11-01)

The isolated branch `codex/fw-p1-scoring-trace` starts at the exact published PR #124 head `c5dd919b647c40c69e51c83bd2dca4aa8b183c87`. This slice addresses FW-P1/FW-003: the GLM-5.3-Flash selector previously emitted IDEA-only output and the host assigned every candidate score 0 with generic rationale. The selector now requires three bounded IDEA/SCORE/FACTORS/RATIONALE blocks; its compact prompt lists the five allowed factor labels. The model supplies score evidence while the host still binds candidate IDs, identity, scope, decision-only capability, and budget. Invalid choices fall back to the highest model score, with lexical candidate ID as a stable tie-break. Candidate JSON always emits `score`, including zero.

Focused multiagent/freewill suites passed, including the fake-provider scoring tests; the served P1 policy/history regression, CLI build, and affected-package vet also passed. No provider-backed inference, serve process, approval, or execution was performed. The last observed synthetic cloud record exposed omitted `score` fields and confirms a real FW-003 trace gap; it is not evidence that the provider scoring fix has passed live acceptance.

**Remaining gate:** provider conformance is still unverified. The local served P1 regression confirms policy-only persistence/history compatibility but uses the existing synthetic selector; any provider-backed confirmation requires a separate bounded acceptance. Until then FW-P1 remains provisional; R1/G1 and FW-G2 remain separate gates and are not part of this patch.

## Current Handoff: FW-P1/FW-003 rationale protocol normalization (2026-11-01)

The scoring branch `codex/fw-p1-scoring-trace` now accepts one to five repeated `RATIONALE:` lines as model-authored fragments and joins them before the existing length, specificity, authority, and path checks. Candidate count, numeric score range, factor allowlist, unknown-field rejection, host-bound identity/scope, and the fail-closed `ToolCalls` check are unchanged.

**Provider evidence:** the first isolated served wake used one capped GLM call and ended sleeping with zero candidates, choice, policy decision, or approval; `execution_disabled=true`, with no dispatch/tool/action events. Two exact-wire synthetic probes then used only the compact fixed instruction and `{"mode":"decision_only","max_ideas":3}`, `think=low`, `clear_thinking=true`, no tools, and 1024 output cap. Both produced three scored idea blocks but also one unsolicited tool-call object; one output repeated three labeled rationale fragments per block, while another had one rationale line per block but included factors outside the allowlist. Only sanitized lengths/counts/score metadata were retained; no prompts, raw completion, tool arguments, source, or user data were stored.

**Validation:** focused `TestFreewillFlash` tests passed, including repeated-rationale preservation, rejection of authority/unknown/over-fragmented input, and tool-call fail-closed behavior. The new `TestServedFreewillP1GLMFlashAnnotatedScoresPersistPolicyOnly` uses the exact GLM selector with a loopback fake Ollama endpoint and verifies score/factor/rationale persistence through durable reload and authenticated history, with denied policy and no approval/dispatch/tool/action/project mutation. The standalone served test, combined `TestServedFreewillP1` set, `go build ./cmd/prizm-cli`, `go vet ./cmd/prizm-cli ./internal/workflow/multiagent ./internal/freewill`, scorer-focused tests, and `git diff --check` passed.

**Risk/next action:** parser normalization for an observed `allowed_label=<integer>` token was committed as `65f09e38e11e0a33f5899f5048c9f59462c04a1a`; it validates 0–100 and unique canonical labels, then stores labels only because `CandidateIntention.ScoreFactors` has no numeric annotation field. A fresh exact-head synthetic wake made exactly one GLM request, returned no scored blocks, and committed the host's explicit sleep sentinel. It therefore adds no successful scoring evidence and does not confirm the prior parser mismatch. The isolated config also started default memory/tracker/context components and logged context compression configured for DeepSeek; the one-shot proxy saw no extra request, but this is not a clean no-auxiliary acceptance. The GLM text path serialized an empty `format` string rather than applying the JSON schema.

The normal Freewill selector currently has no mission/brief input: `FreewillSelectionInput` carries host identity, scope, resume candidates, budget, and retry feedback; the GLM request sends only `mode`, `max_ideas`, and optional correction. Scope workspace is not added to the prompt. An empty synthetic project therefore has no objective and the provider's permitted `NONE` response is a valid sleep outcome. Do not fake an objective through retry feedback or fabricate ideas in the host. A bounded host-authored synthetic brief would require an explicit product/input contract; it is not presently a config-only test fixture. Before any further provider acceptance, explicitly disable context compression and memory capture, bind workspace and local stores inside the synthetic root, route any model-capable auxiliary endpoint through the same strict proxy, and verify the proxy remains the only observed egress. The task/delegation tracker starts unconditionally with local empty stores; it is local-only and no task was created by this wake. Keep score/factor validation strict and leave R1/G1 and FW-G2 gates unchanged.

The fake-provider served regression verifies composition and persistence but does not exercise live GLM behavior. The roadmap asks for explainable scoring and a saved proposed intention; it does not require the selected candidate to be the numeric argmax. A valid model choice remains authoritative, while invalid choices use highest score then lexical candidate ID. This test deliberately selects a non-argmax candidate. Provider conformance and the bounded mission/brief input contract remain open; keep FW-P1 provisional and do not claim a successful provider-backed scored proposal.

## Current Handoff: FW-P1/FW-003 live proof environment gate (2026-11-01)

A fresh exact-head provider proof was prepared from `codex/fw-003-bounded-selection-context` at `a7a34632f493fd871b18be237df9b85b3ed5b8bb`. External provenance records the clean tracked tree, package/module paths, `go build -a -buildvcs=false`, and binary SHA-256 `B1BA03CDCFF059FB942C69B7957F634F99E87F1BD6AE540EFFC748662F3666B1`; because VCS stamping was disabled to avoid a stale embedded revision, do not claim binary embedded VCS provenance.

The isolated proof root contains the synthetic-only config and an empty project directory. No proxy, Prizm proof service, or model request was started. A local-only diagnostic server listened in one managed process on loopback, but a separate client could not connect (HTTP 000); Ollama behaved the same across processes. This is an execution-environment loopback boundary, not an application/provider result. Protected idle PID 68312 was absent, and ports 8391/8392 had no listener; no attempt was made to restart or modify it.

**Next action:** run the same one-wake synthetic acceptance only from an execution environment where a local proxy and service can communicate over loopback. Keep exact model, no-tools, output cap, synthetic-only objective, zero approval/dispatch/action requirements, and FW-P1 provisional until provider-backed scoring passes. Do not classify this preflight as a provider failure or successful acceptance.

## Current Handoff: FW-003 served outbox assertion race (2026-11-02)

PR #126 CI exposed a timing gap in the hermetic scored-Freewill serve test: it observed the durable denied lifecycle before the asynchronous policy-denied outbox event was visible. The test now polls both selection-committed and policy-denied history for up to two seconds before checking the zero-action invariants. No product behavior changed. The next action is publish this test-only stabilization on PR #125, then restack PR #126; do not merge. Provider-backed scoring, R1/G1, and FW-G2 remain open.

## Current Handoff: FW-003 Staticcheck correction for PR #126 (2026-11-02)

Exact-head PR #126 CI passed Linux tests/race, Windows tests, and Python tests; `lint-linux` failed only on two ST1005 diagnostics in the newly added objective validator. Both error strings now begin lowercase. Affected Go package tests and repository-wide `staticcheck -checks inherit ./...` pass locally. The next action is to advance the PR branch only if its remote head still matches the reviewed parent SHA; do not merge. FW-P1 provider acceptance, R1/G1, and FW-G2 remain separate open gates.

## Current Handoff: FW-G2 reference-workflow approval bridge (2026-11-05)

**Roadmap:** FW-G2 approval/apply integration remains in progress; R1/G1 remain upstream acceptance dependencies. This isolated candidate is on `codex/g2-sandbox-approval-bridge`, based on staging `c76f0ca2b6b9de6d88ce7b23e001125554cf2182`. The reference multiagent workflow can opt into the bridge with `PRIZM_MULTIAGENT_SANDBOX=oci-approval`; it remains off by default. The existing NATS subagent lane remains export-only.

The bridge exposes a pathless `sandbox_propose_artifact` tool only to the opted-in code lane. Host runtime identity, workspace, clean base SHA/tree, and artifact digest are bound into the persisted proposal. The sandbox validates a bounded generated patch and rechecks the source and run workspace base before proposal. A deterministic idempotency key reuses an immutable approval record and preserves pending or decided state. No writes occur while pending or denied; approved mutation continues through the existing approval lifecycle and verified run worktree. The model cannot choose a host artifact path or call `apply_patch_proposal` in this lane. No package was added: sandbox owns snapshot/review invariants, approval/tool own persistence and policy, workflow owns runtime scope, and CLI composition owns the opt-in.

**Evidence:** focused approval, sandbox, tool, subagent, multiagent, and CLI tests passed; targeted restart/reconciliation tests passed; targeted race tests passed in approval, sandbox, tool, and CLI. `git diff --check` passed. Native CLI build, Linux compilation, and `go vet` could not be completed locally: the global Go module cache denied a metadata write, while an isolated cache lacked transitive modules and proxy DNS was unavailable. No source compilation failure was observed in those blocked attempts. No full-suite result, service execution, Freewill approval, or Mac/OCI conformance is claimed by this bridge.

**Review follow-up (2026-11-05):** sandbox patch generation now rejects invalid UTF-8 and Unicode control characters other than tab, CR, and LF; regressions cover invalid UTF-8 without NUL and a control byte. The bridge feature flag now selects `sandbox_propose_artifact` consistently across the role prompt, allowed tool list, LoopRunner prerequisite, expected deliverable, and corrective turn. It removes `apply_patch_proposal` from that lane's tool descriptions while default workflow and NATS behavior remain unchanged. Focused sandbox, subagent, multiagent, and CLI tests passed; the ExecuteAgent/LoopRunner test persisted and resolved the pathless proposal through the proposal resolver.

**Risk/next action:** the workflow bridge is locally committed in three logical commits and remains unpublished. Independent security rereview found no actionable P1/P2 findings. Await explicit authorization before publication; then require exact-head CI and the existing real OCI conformance gate. Keep R1/G1 and served Freewill acceptance open; do not start the service or apply an approval as part of this slice.

## Current Handoff: CTX-02 host-pinned source revision refresh E66 (2026-11-15)

**Roadmap IDs:** FW-P1 / FW-003 and CTX-02. The local branch `codex/freewill-ctx02-refresh-slice` is based on PR4 integration merge `a554f08bd297a1408e929819c84ffd1b64bd491f` (tree `7e71d8a820a6441092b2b26f39f4d6d7bccfb34d`); PR4 exact-head CI run #291 passed. The existing CLI reads a host-imported project profile after its configured project-read scope is authorized; the host supplies and pins repository URL, commit SHA, and digest. No runtime GitHub fetch or new authority is proposed.

The E66 synthetic acceptance exercises revision A and B through two separate OS serve processes. Process B receives B's exact host-imported profile/action and the selected candidate cites both current source IDs. Persisted A's full manifest is compared byte-for-byte with its pre-refresh snapshot after B completes. The B manifest is checked against every non-empty line of both synthetic README bodies in raw and JSON-encoded form. Workspace snapshots and event checks show no project write or approval-decision/dispatch/tool/action effect; the expected pending-proposal event is present. The implementation remains regression coverage in the existing CLI ownership; no production runtime, package, or authority change is included.

**Evidence and next action:** After assertion strengthening, `go test -count=1 ./cmd/prizm-cli -run '^TestE56StandaloneServeBindsSourceBackedActionAcrossRestart$'` passed; earlier focused pinned-import/source-refresh tests also passed on this same integration base. The fixture is synthetic and uses a local fake provider; no private project content or live GitHub fetch is included. Independent review is the next gate. After clearance, publish only to `codex/freewill-integration` and require exact-head CI. Live GitHub Plugin refresh and real-model semantic acceptance remain open; no staging or deployment.

## Current Handoff: FW-P1 visible synthetic project evidence (2026-11-16)

**Roadmap:** FW-P1 / FW-002–004 remains a read-only, policy-only milestone; R1/G1 and FW-G2 remain open. PR #156 merged into `codex/freewill-integration` at `5dbee1522929c5abb396901aa884c9b1a680dbd5`, based on PR #155 integration `5a7e6d8d681d4590f543bf20b8f46ddd41fb5acf`. The change exposes authorized project-source provenance, host action references, scoring rationale, uncertainty, and execution-disabled state in the status API and Freewill dashboard. No package boundary changed.

**Evidence:** Synthetic run `freewill-b71289baabd79cd8028a1150383ae0b2` for `synthetic-event-board` shows one selected M1 candidate, three candidates total, `project:readme` citation, and approval pending with `execution_disabled=true`. The exact run has five persisted lifecycle events through `approval.proposed` and no decision or dispatch event. No grant, dispatch, or apply was issued. The live screenshot is [`docs/evidence/freewill/synthetic-event-board-approval-pending.png`](../evidence/freewill/synthetic-event-board-approval-pending.png), SHA-256 `37B70793267517AAF3D52143C1D1C872BAEFB7DC87D629CB17A0C99569270D11`; it shows all three candidates expanded, and excludes the Settings section. Exact-head CI run `43945568983` passed all five jobs, including Linux tests/race, Windows tests, lint, Python, and sandbox OCI. No staging or deployment occurred.

**Remaining gates / next action:** This synthetic visible proof does not establish real project grounding or provider-backed semantics. R1/G1 approval/apply/verify/resume acceptance, broad FW-G2 isolation and security coverage, and recovery/cycle acceptance remain open. The run-scoped multi-agent SSE endpoint returned HTTP 404; its five-event trace was verified in the persisted synthetic event table. Continue with bounded acceptance for these gates before any staging promotion. Do not deploy.
## Current Handoff: E71 real-Prizm selection remains unproven (2026-11-23)

**Roadmap IDs:** FW-P1 and CTX-01–05. **Base:** Freewill integration merge
`da91742acd44fd48a72e9147a7d716eec4cb6928`. Local diagnostic commits are
`c70a30db76c9d93c2d68a3d7cd529b5208d4e590` and
`50f4460c1fc14d69d4571ce839b8572b9108dedd`.

The exact public context allowlist was README plus the `FW-P1 — Read-only
Decision Loop` section in the tracked Freewill roadmap. The host builder
projected 4,091 bytes and 767 bytes respectively (4,858 bytes total); this
exceeded the earlier 2 KiB target but remained within builder caps. No private,
ignored, or untracked content was selected. The model was
`glm-5.3-flash:cloud`; the key was process-only, proposal policy required owner
approval, execution was disabled, and no tools were registered.

Three provider-backed runs produced no proposal. Run
`freewill-ce649c1c81ad09459a6fcf44df1bc7a0` validated three ideas, then the
model selected sleep; the durable trace has four events and 2,152 tokens, but
no candidate text or citation-level choice was persisted. Run
`freewill-e28fa9aa6f095b902acc487cdd399937` failed twice with
`invalid_scored_ideas_unsafe` and stopped after its bounded correction. Run
`freewill-a4d9c40f0d588a5fcfefadb065d1956c` repeated that failure with a new
content-free diagnostic: `candidate_authority_phrase` on both the first call
and its correction. The final run's durable trace has six events and remained
selecting when the isolated service was stopped. No raw model text was retained.

The exact cited FW-P1 source uses the ordinary term “tool” in its no-tool-side-
effects test, while the existing authority predicate bans the substring
`tool`. This is a plausible benign vocabulary collision, not proof that the
model used that term. No validator or authority predicate was weakened. The
new diagnostic emits only stable parser subreason enums; unsafe recovery now
asks for a read-only evidence review and excludes preamble/postscript text.

No run created an approval proposal, dispatch, apply, or tool event; execution
remained disabled. No screenshot was captured because there was no pending
proposal. Do not mark FW-P1 or real-project grounding complete. Next: independent
review of the scoped diagnostic change and its exact-head checks; keep any
further Cloud run bounded and separately authorized. No staging or deployment.

## Current Handoff: FW-P1 authority-phrase boundary follow-up (2026-11-24)

**Roadmap IDs:** FW-P1 / FW-002–004 and CTX-01–05. The isolated
`codex/freewill-authority-phrase-fix` worktree starts from exact integration
merge `8d54bdf71482c49d0650d4f085aa411e2fc3ee3e` (tree
`e08813e81aa917e4625d12029eb83ca5a30ab741`). The change replaces the bare
`tool` substring denial with bounded patterns for explicit tool-use, access,
call, dispatch, or authority phrasing. Action verbs may have up to three
intervening words before the tool term; normal sentence punctuation and em/en
dash after the term are accepted, while the benign hyphenated `tool-free`
modifier remains distinguishable. Existing unrelated authority checks and
host-owned candidate identity, scope, `decision_only` capability, and project
action binding are unchanged.

The source predicate makes “No tool side effects” a deterministic false
positive in otherwise-valid proposal text. E71 retained no raw model response;
this follow-up does not claim that the phrase caused any earlier provider
rejection or establishes real-project grounding. No package boundary changed.

**Validation:** Focused parser/selector regressions and the full
`go test ./internal/workflow/multiagent -count=1` passed. The CLI test package
compiled with `go test ./cmd/prizm-cli -run '^$' -count=1`; `gofmt` and
`git diff --check` passed. The selector regression accepts the benign phrase
through host binding and asserts the bound `decision_only` capability; explicit
“use a tool”, “request tool access”, “invoke tools”, “tool call”, and existing
shell/authorization controls remain rejected.

**Remaining gates / next action:** Independent review and a separately
coordinated bounded public-project probe remain. E71 provider output is not
persisted, and real-project proposal grounding is unproven. No Cloud call,
approval, dispatch, apply, staging, or deployment occurred in this follow-up.

## Current Handoff: E72 public-Prizm single-wake result; proposal grounding remains unproven (2026-11-24)

**Roadmap IDs:** FW-P1 and CTX-01–05. Candidate matcher commit is
`c99227c13ca8e200191a3545d49ffc5d16c1fa2b`, based on integration
`8d54bdf71482c49d0650d4f085aa411e2fc3ee3e`. A local binary from that commit
was used for one fresh isolated serve; no further provider run is part of this
acceptance slice.

The exact context allowlist projected 1,258 UTF-8 bytes: `README.md` section
`## Why Prizm Exists` (491 bytes) and
`docs/architecture/FREEWILL_IMPLEMENTATION_ROADMAP.md` section
`### FW-P1 — Read-only Decision Loop (first demonstrable Freewill)` (767
bytes). Remote context was bound to project `prizm` and that repository; no
other files, local/private context, or project actions were included. The
model was `glm-5.3-flash:cloud`; proposal policy required owner approval,
execution was disabled, and the selector had no tools.

Run `freewill-8b3c5c3da53a77161bc002588aa856bd` recorded the four events
`run.created`, `wake.claimed`, `selection.started`, `selection.committed`.
It produced three decision-only alternatives with uncertainty and source refs
limited to the allowlist, then committed `outcome=sleep`, lifecycle
`sleeping`, `attempt=1`, and `recovery_count=0`. The alternatives included
checks matching explicit FW-P1 criteria for zero tool side effects and
dedupe-keyed wake handling. Aggregate usage was 1,449 tokens. The run API had
no selected candidate ID or pending proposal; the durable event had a sleep
reason but no parser diagnostic. The persisted source manifest contains file
revisions and excerpt digests, not a repository commit field; the project HEAD
and serving build were verified locally as `c99227c...` before the wake.

No approval, dispatch, apply, tool, or policy side effect occurred. The
isolated service was stopped after the terminal event. No screenshot was
captured because no proposal was pending. Treat this as one bounded, source-
cited model no-op, not successful proposal grounding or visual acceptance.
FW-P1 remains in progress; no further Cloud call, staging, or deployment is
authorized by this result.

## Current Handoff: FW-P3/E73 accepted-child ambiguous recovery checkpoint (2026-11-24)

**Roadmap IDs:** FW-P3 and CORE-04; B1/R1-G1 remains open. At integration
baseline `0a188c33cedb33a4edde71d8c0ff0772c851106f`, the existing synthetic
CLI fixture now runs `freewillServeRuntime.recoverPending` in two distinct
test-binary processes against the same SQLite state. The first process
persists `recovery_uncertain` / `child_mutation_possible`; the second leaves
the parent revision and child revision/event count unchanged. The child stays
nonterminal with unresolved mutation evidence; exactly one uncertainty event
and zero dispatching/dispatched events are observed.

**Evidence and limits:** The full `go test ./cmd/prizm-cli -count=1` suite and
the focused process-boundary test passed. This uses a synthetic accepted parent
record, temporary SQLite/run directories, and `unavailableRoleRunner`; it is
not a standalone `prizm serve` restart, live approval, dispatched child, or
evidence that the possible external mutation did not occur. The checkpoint
proves durable quarantine and no blind replay while evidence is ambiguous.
CORE-04 remains in progress; broaden only to a distinct bounded recovery gap,
preserving host evidence requirements and real-provider gates.

## Current Handoff: FW-P1/E74 current public-Prizm provider failure (2026-11-24)

**Roadmap IDs:** FW-P1 and CORE-04; the real project-grounded proposal gate
remains open. At integration base `645e0f4bf076a0e8c5dd46ebe575e86b47b79e91`,
the bounded public-Prizm context comprised three exact tracked Markdown
sections (5,182 projected bytes) from the README, FW-P1 roadmap, and phase
inventory. A neutral objective asked for a small next step to verify an open
acceptance gap using cited evidence, with sleep allowed when unsupported. The
isolated serve used `glm-5.3-flash:cloud`, approval-required proposal policy,
execution disabled, and no registered tools.

**Observed result:** One scheduled wake created run
`freewill-2afadab8dd659e7bd441eb7b2698f6db`. The initial selection and one
same-state `RecoverPending` startup recovery call both ended in
`invalid_scored_ideas_idea_shape`; privacy-safe metadata recorded three idea
markers, zero parsed blocks, invalid JSON, and `parser_subreason=unspecified`
for each. The run remained `selecting` after attempt 2 with schema-correction
failure and no selected candidate. No candidate-level source citations or
proposal were persisted. No approval, dispatch, apply, or tool effect occurred;
no screenshot exists because there was no proposal. Both owned service
processes and listeners were stopped. No additional provider call is
authorized by this checkpoint.

The accompanying bounded diagnostic only partitions existing idea-shape
rejections into content-free enum categories; it does not change validation,
normalize provider text, or establish which specific predicate caused this
run's failures. Focused and full multiagent package tests passed, as did
`gofmt` and `git diff --check`. Keep FW-P1 in progress. Next, independently
review the diagnostic change and pursue a separately bounded acceptance only
after an evidence-based fix is established.

## Current Handoff: FW-P1/E76 bounded real-Prizm proposal pending approval (2026-11-24)

**Roadmap IDs:** FW-P1 and CTX-01–05. The acceptance branch is based directly
on integration `11511a20a887df6ef19e6d770f3fde10c461deb2`; the served binary
was built from that code and has SHA-256
`49099297D18AE5450380629518C701279BDA7786F12F20F85C7120CA266593DC`. The
project-context source snapshot remained pinned to earlier integration
`0a188c33cedb33a4edde71d8c0ff0772c851106f` because this probe intentionally
recovered the original host-bound checkout and state. Before recovery, a
copied-worktree path failed host-scope identity validation before any provider
call; the original bound path was restored using a normal detached checkout.

The single configured project scope was `prizm` with exactly three public,
tracked Markdown sections, totaling 5,182 projected bytes: README `## Why
Prizm Exists` (491 bytes; source `project:readme`; revision
`0857adef744eec149daabc141ce2cfbd65b67ee98c9e7bcd3f2e9d9855f9e44a`; digest
`8e01bec0e986ec58657474166035cf9389a90de834bbcbfc59bfd70f673db2c9`),
`### FW-P1 — Read-only Decision Loop (first demonstrable Freewill)` (767
bytes; source `project:file:docs/architecture/FREEWILL_IMPLEMENTATION_ROADMAP.md`;
revision `17a746336c0a68f3a4108a0c324ab4657784560f7a0d73a2bab8926032c7497d`;
digest `321ea4290a6008af9efa9431f2594171be2e55570b5ea38c5c631ec3bff9fe73`),
and `## Phase inventory` (3,924 bytes; source
`project:file:docs/architecture/FREEWILL_POC_FEATURE_INVENTORY.md`; revision
`27445b9f8b33cf118d8488bbd5965ab140e3bff5868ef2d478356b496c2c64f0`; digest
`3f8560c1669a13414b3d47af87a0b3770446288d3d29219278349d2f2665bc3b`). The
objective asked for a small next step to verify an open acceptance gap from
cited current evidence and allowed sleep when unsupported. The model was
`glm-5.3-flash:cloud`; proposal required approval, execution was disabled, and
the selector had no tools.

Run `freewill-2afadab8dd659e7bd441eb7b2698f6db` resumed through normal
same-state startup recovery. At attempt 3/recovery count 2, it emitted three
decision-only candidates, selected one, and created pending approval
`appr_01M8651XVF0B9XY2ZR1VN4Z0F6`. The selected proposal is a single separately
reviewed read-only acceptance on the real Prizm repository to verify that
candidate selection records a proposal rather than sleep. Its cited scope is
the documented open real-project semantic-acceptance gap; its rationale says
the check is small and directly verifies that gap, while uncertainty notes
previous sleep/safety-rejection outcomes. The persisted selection manifest
binds the three sources listed above. The trace contains `selection.committed`
and `approval.proposed`; no grant, dispatch, apply, tool event, or approval
decision occurred. Aggregate usage was 2,294 tokens. The code path performs
idea generation followed by candidate choice, but per-phase provider usage is
not persisted; the two-call count is therefore code-path inferred, not a
separately measured phase count.

The dashboard screenshot is embedded in the E76 work-log entry. The owned
service was stopped and its loopback listeners were absent afterward. This is
one pending proposal on one real project after earlier bounded failures; it
does not establish repeatability, dedupe closure, full FW-P1 acceptance, or
execution behavior. Keep FW-P1 in progress. No further Cloud call, approval,
dispatch, apply, staging, or deployment is part of this handoff.

## Current Handoff: FW-P5/TEL-13 E77 generated-reflection continuity (2026-11-24)

**Roadmap IDs:** FW-P5, TEL-13, and FW-10. At integration `be7f4679a345e72644f1790a05a11855c8533055` (the E76 documentation-only update atop code `11511a20a887df6ef19e6d770f3fde10c461deb2`), extended the existing E59 standalone `prizm serve` fixture. Process A consumed a synthetic host-reconciled failed terminal receipt and persisted one adaptive appraisal/reflection/follow-up through the loopback fake provider. After A exited, process B started with the existing E54-style scheduled wake and read the same persisted reflection. The fake selector checked the exact binding ID/revision/source, owner, project, canonical workspace, agent, task, alignment, hypothesis, and uncertainty. The durable proposal contained three candidates; the reflection-linked candidate was selected and retained the exact host binding and `decision_only` capability. A matching synthetic policy required approval; the proposal remained pending with execution disabled and no approval decision, dispatch, tool diagnostic, or action-execution event.

An earlier diagnostic run exposed a fixture expectation error, not a missing wake: run `freewill-6ecc403716cca3cd1aa5be558993f1a3` logged one wake claim, selection start, and selection commit with three candidates, then ended `denied` because this fixture had an empty policy directory. The test was waiting for an approval-pending state. Adding the narrow E54-style `intention.propose` requires-approval policy made the expected pending proposal observable; no runtime code, scope, or execution settings changed.

**Verification:** The focused standalone test passed, then the full `go test ./cmd/prizm-cli -count=1` suite passed (`ok`, 322.597s). After the final decision-only, three-candidate, and no-dispatching assertions, the focused test passed again (`ok`, 40.920s). `gofmt` and `git diff --check` passed. This is synthetic continuity evidence only: the receipt and provider are test fixtures, no OCI child was executed, no real approval or external effect occurred, and one cycle does not prove stable preference or longitudinal learning. Keep FW-P5 and TEL-13 in progress. Next: independent review of the exact local commit; retain these limits and do not make a new provider call as part of this checkpoint.

## Current Handoff: FW-P1/E78 pending-approval restart continuity (2026-11-24)

**Roadmap IDs:** FW-P1 and CTX-01–05. This is a restart-only continuity check
of E76 run `freewill-2afadab8dd659e7bd441eb7b2698f6db`, using the same owned
data and original `prizm` host binding. The startup binary was built from
code commit `11511a20a887df6ef19e6d770f3fde10c461deb2` and has SHA-256
`49099297D18AE5450380629518C701279BDA7786F12F20F85C7120CA266593DC`. The
persisted project-context manifest remains pinned to
`0a188c33cedb33a4edde71d8c0ff0772c851106f`; no project context was reacquired.
The exact allowlist and objective remain those recorded in E76.

**Observed after restart:** Loopback health and read-only run/status GETs
returned the existing single run and the same pending approval
`appr_01M8651XVF0B9XY2ZR1VN4Z0F6`. The durable run stayed at revision 9,
`approval_pending`, selection attempt 3 and recovery count 2, with execution
disabled. Its approval/request fingerprint, three candidates, five-source
manifest, and aggregate usage of 2,294 tokens remained unchanged. The event
trace stayed at nine events with no new wake, selection, proposal, approval
decision, grant, dispatch, apply, or tool event. The service was stopped
after the read-only checks and its listeners were absent afterward.

The host schedule is enabled but annual (`0 0 1 1 *`), the Freewill event-kind
list is empty, and the schedule was not due during this check. The database
had no other waking/selecting run eligible for recovery. No historical tick
was replayed: the normal scheduler callback supplies the current time, so E78
does not prove real-run dedupe. Existing same-minute dedupe behavior remains
covered by the synthetic CLI regression. E78 proves only that this one
real-project pending approval survived a same-config service restart; it does
not prove a fresh independent wake, repeatability, or full FW-P1 acceptance.
Keep FW-P1 in progress. The prior E76 dashboard image remains the visual
record of the proposal before restart; E78 relies on post-restart API and
durable-state evidence and adds no new screenshot. No new provider call,
approval, execution, staging, or deployment is part of this handoff.

## Current Handoff: OPS-04/E79 served pending-revision continuity (2026-11-24)

**Roadmap IDs:** OPS-04, P3, and P6. The reviewed E79 code tree is
`7145df74ace171ab7a49315aaabb73cc1449e1eb`, restacked on merged integration
`b0102cd30cdb71627052d1c72fb0752424ace7dc`. E79 extends the E35 standalone
serve harness with reusable test-only process start/stop helpers, preserving
its repository working directory, and adds an actual loopback HTTP
process-boundary check.

The test creates a valid synthetic approved parent and accepted child using
the existing E28 fixture setup. The child is paused at its separate pending
patch approval. The durable parent record is loaded by standalone `prizm
serve`; owner-authenticated HTTP creates a promise revision proposal, while
the effective promise remains at revision 1 and the proposal remains pending.
After stopping process A and starting process B with the same temporary state,
the API response is unchanged. Both served checkpoints verify the existing
parent approval receipt/reference/fingerprint, approved request, lifecycle,
accepted child ID/status binding, paused child, pending patch approval, and
unchanged source fixture. No approval decision, dispatch, tool diagnostic, or
action execution event is emitted by the served scenario.

This is synthetic evidence. The prior grant and child dispatch are created
only in the E28 fixture; the served scenario does not grant the promise
proposal or child patch approval. The child runtime remains in the test
process, so E79 does not prove child-runtime restart or post-restart resume.
No patch is applied, no OCI or external provider is used, and no real project
or external service is changed. OPS-04 remains partial; P3/P6, B1, and broader
R1/G1 acceptance remain open. Do not infer safe continuation for other
workflows from this one fixture.

**Verification:** After the final helper correction, the E79 focused test
passed (8.90s). The affected E35 served API test passed (7.17s), and the E28
same-process governed-child continuation passed (19.00s). `gofmt` and
`git diff --check` passed. Next:
independent review of the exact restacked E79 code and documentation. No
publish, approval, deployment, or provider call is part of this handoff.

## Current Handoff: FW-P1 / DIA-01-02 synthetic notebook append (2026-12-03)

**Roadmap IDs:** FW-P1, FW-P2, FW-G2, DIA-01, and DIA-02. On isolated branch `codex/freewill-notebook-write`, based on integration `03ecb2cc7842f1ab7ca936210ca6a093c3146e9a`, adapted the existing governed acceptance fixture `TestFreewillOneCycleRequiresTwoApprovalsAndProjectsDurableReport` to append one fixed synthetic line to a pre-populated `NOTEBOOK.md` in a temporary Git worktree. The existing two separate gates remain: an owner intention approval before dispatch, then a separate patch approval before the approved patch is applied. Assertions verify the file is unchanged before approval, has exactly the original content plus one line after patch approval and `Resume`, and the source fixture remains unchanged.

**Verification:** `go test ./cmd/prizm-cli -run '^TestFreewillOneCycleRequiresTwoApprovalsAndProjectsDurableReport$' -count=1` passed (`ok`, 15.105s). This is a synthetic local patch-flow proof, not a new notebook API or production/runtime enablement. The fixture uses static/fake providers and an approval-backed patch proposal; it executes zero sandbox commands, does not run OCI. The fixture also resumes the already-completed child and checks its run revision and proposal count, but it does not re-read notebook content after replay or prove that replay cannot append a duplicate note. Process-restart recovery and restart dedupe remain unverified. FW-P1, FW-P2, FW-G2, and diary requirements remain in progress; B1/R1-G1 and B2/E80 acceptance remain open. Next: review this narrow local change; any real served Freewill notebook action still needs the documented release gates and an actual isolated runner.

## Current Handoff: FW-P1/DIA actual synthetic notebook run-through (2026-12-04)

**Roadmap IDs:** FW-P1, FW-P2, FW-G2, DIA-01, and DIA-02. On isolated branch `codex/freewill-notebook-write` (based on integration `03ecb2cc7842f1ab7ca936210ca6a093c3146e9a`), instrumented `TestFreewillOneCycleRequiresTwoApprovalsAndProjectsDurableReport` with runtime-derived verbose checkpoints. The successful run was `go test ./cmd/prizm-cli -run '^TestFreewillOneCycleRequiresTwoApprovalsAndProjectsDurableReport$' -count=1 -v` (`PASS`, test 16.83s, package 17.101s). Transcript: `docs/evidence/freewill/notebook-run-through-2026-12-04.txt`; the first run's replay-read failure is preserved separately in `docs/evidence/freewill/notebook-run-through-initial-replay-read-failure-2026-12-04.txt`. Both are actual captured Go output with only the local profile path prefix replaced by `%USERPROFILE%`.

The synthetic test recorded the source and child file paths, original content `Notebook starts here.`, intention approval pending with zero dispatches, that fixture decision approved, separate patch approval pending then approved, and the exact unified diff adding `Synthetic Freewill note: completed the bounded task.`. After the first approved `Resume`, it read the child file and observed exactly the original line plus the synthetic line; the source file remained unchanged. These test-supplied approval decisions were not live owner approvals.

**Persistence limit:** `finalizeTerminalReferenceRun` persists a run report and calls `cleanupTerminalReferenceWorkspace` in `cmd/prizm-cli/cmd_workflow_multiagent.go`; that function removes the registered child worktree via `gitx.RemoveWorktreeChecked` and marks the manifest `WorkspaceCleaned`. The verbose run observed the child `NOTEBOOK.md` absent after finalization. The later same-process child `Resume` replay ran after cleanup; the test confirms the worktree remains absent, so it cannot inspect the note again or count duplicate note content. The initial run captured that file-not-found observation and is retained as the diagnostic artifact. The append lived only in the disposable child worktree; it was not committed or copied into durable notebook storage. This is a real synthetic file-write run-through, not a durable notebook capability.

**Limits and next step:** No standalone `prizm serve` apply/restart run was available on this Windows host, and this test runs no OCI/sandbox commands or external provider. Restart behavior, durable notebook persistence, and duplicate-append prevention remain unverified. Runtime/test dependencies are Go module dependencies and local Git; no extra build or test dependency was introduced. Implement the next slice only after identifying a host-owned durable notebook store and exact authorized action path; preserve the separate intention and patch approvals, then test persistence and replay against disposable data. Keep Freewill default-off and do not treat this run as FW-P1/P2/G2 or R1/G1 acceptance. No live write, config change, deploy, or remote publish occurred.
