package v2

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// honesty.go — governed delivery M1 (docs/design/GOVERNED_DELIVERY_MILESTONES.md).
// Doctrine: the ENGINE verifies, the MODEL labors. Every function here converts
// a model promise (plan tasks, claimed statuses, report narrative) into a
// mechanically-verified fact using only: file existence, filesystem metadata,
// and state already recorded during the run. No new model judgment.
//
// M1.1 — engine-owned task statuses: claimTaskArtifacts reconciles claimed
//        ✅ statuses against declared artifacts on disk.
// M1.2 — deliverable existence: engine demotes ✅→failed when nothing exists.
// M1.3 — PLAN-exit validation: ValidatePlanIntegrity rejects hollow plans
//        before a human is asked to approve nothing.

// ArtifactFact is the engine's mechanical assessment of one claimed task.
type ArtifactFact struct {
	TaskID       string   `json:"task_id"`
	Claimed      string   `json:"claimed_status"`              // model's claimed status
	Resolved     string   `json:"resolved_status"`             // engine's fact-based status
	Reason       string   `json:"reason"`                      // machine-verifiable basis
	ExistingArt  []string `json:"existing_artifacts"`          // artifacts that exist
	MissingArt   []string `json:"missing_artifacts,omitempty"` // artifacts claimed but absent
	RepoPath     string   `json:"repo_path,omitempty"`
	ReconciledAt string   `json:"reconciled_at"`
}

// ToolEvent records one mechanically-observed tool call (M2.3 proof source).
// Paths are the call's declared path arguments, verbatim (no interpretation).
type ToolEvent struct {
	Tool      string   `json:"tool"`
	Phase     string   `json:"phase"`
	Paths     []string `json:"paths,omitempty"`
	Profile   string   `json:"profile,omitempty"` // for run_validation calls
	Timestamp string   `json:"timestamp"`
}

// ReadReceipt is the engine's record of a required file read (M2.2): the file
// existed, was actually read via read_file, and its bytes were hashed.
type ReadReceipt struct {
	Path      string `json:"path"`
	SHA256    string `json:"sha256"`
	SizeBytes int64  `json:"size_bytes"`
	ReadAt    string `json:"read_at"`
}

// Reconciliation is the run-level result of all engine-owned status work.
type Reconciliation struct {
	RunID         string         `json:"run_id"`
	RepoPath      string         `json:"repo_path,omitempty"`
	OccurredAt    string         `json:"occurred_at"`
	Completed     int            `json:"completed"`      // honest ✅ (artifacts exist)
	Demoted       int            `json:"demoted"`        // ✅ claims that failed verification
	PendingFailed int            `json:"pending_failed"` // ⏳ tasks demoted at REPORT time
	Failed        int            `json:"failed"`         // already-failed tasks
	Facts         []ArtifactFact `json:"facts"`
	Deficient     bool           `json:"deficient"` // any demotion present
}

// artifactExists checks a declared artifact path mechanically. Paths are
// resolved against repoPath when relative. A path is "existing" when it is a
// non-empty filesystem entry (file OR directory — some deliverables are dirs).
func artifactExists(repoPath, p string) (bool, string) {
	clean := strings.TrimSpace(p)
	if clean == "" {
		return false, "empty artifact path"
	}
	path := clean
	if repoPath != "" && !filepath.IsAbs(path) {
		path = filepath.Join(repoPath, path)
	}
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, "not found on disk"
		}
		return false, fmt.Sprintf("stat error: %v", err)
	}
	if info.IsDir() {
		// A directory deliverable must not be an empty husk.
		entries, derr := os.ReadDir(path)
		if derr != nil {
			return false, fmt.Sprintf("unreadable dir: %v", derr)
		}
		if len(entries) == 0 {
			return false, "empty directory"
		}
		return true, fmt.Sprintf("dir with %d entries", len(entries))
	}
	if info.Size() == 0 {
		return false, "zero-byte file"
	}
	return true, fmt.Sprintf("file, %d bytes", info.Size())
}

// TaskArtifactsFromPlan returns artifact paths a task declared, checking both
// the structured Artifacts block and legacy fields.
func TaskArtifactsFromPlan(t *PlanTask) []string {
	if t == nil || t.Artifacts == nil {
		return nil
	}
	paths := make([]string, 0, len(t.Artifacts.FilePaths))
	for _, p := range t.Artifacts.FilePaths {
		if strings.TrimSpace(p) != "" {
			paths = append(paths, p)
		}
	}
	return paths
}

// verifyTaskArtifacts mechanically checks a task's declared artifacts.
// Returns (allExist, existingPaths, missingDetails).
func verifyTaskArtifacts(repoPath string, t *PlanTask) (bool, []string, []string) {
	paths := TaskArtifactsFromPlan(t)
	if len(paths) == 0 {
		// No artifacts declared: the engine has nothing to verify, so the claim
		// cannot be mechanically confirmed. Treated by caller as unverifiable.
		return len(paths) > 0, nil, nil
	}
	var existing, missing []string
	for _, p := range paths {
		if ok, reason := artifactExists(repoPath, p); ok {
			existing = append(existing, p)
		} else {
			missing = append(missing, fmt.Sprintf("%s (%s)", p, reason))
		}
	}
	return len(missing) == 0, existing, missing
}

// claimTaskArtifacts is the M1.1/M1.2 core: an engine-owned reconciliation of
// plan task statuses against facts on disk.
//
// Status resolution rules (fail-closed, mechanical):
//   - completed + all declared artifacts exist            → completed (genuinely ✓)
//   - completed + any declared artifact missing           → failed (demoted; Deficiency recorded)
//   - completed + NO artifacts declared                   → completed but flagged
//     unverifiable (engine can neither confirm nor refute; reported honestly)
//   - failed                                              → failed (kept)
//   - pending/in_progress at reconciliation time          → pending_failed when
//     final=true (run is ending; a pending task is NOT done)
//
// Never mutates a failed task into any passing state. Never invents statuses
// from report text.
func (s *WorkflowState) claimTaskArtifacts(repoPath string, final bool) Reconciliation {
	rec := Reconciliation{
		RunID: s.RunID, RepoPath: repoPath,
		OccurredAt: time.Now().UTC().Format(time.RFC3339),
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Plan == nil {
		return rec
	}
	for i := range s.Plan.Tasks {
		t := &s.Plan.Tasks[i]
		fact := ArtifactFact{
			TaskID:       t.ID,
			Claimed:      t.Status,
			ReconciledAt: rec.OccurredAt,
			RepoPath:     repoPath,
		}
		switch t.Status {
		case "completed":
			pathCount := len(TaskArtifactsFromPlan(t))
			if pathCount == 0 {
				// Engine cannot verify tasks with no declared artifacts.
				fact.Resolved = "completed"
				fact.Reason = "no artifacts declared; engine cannot verify (unverifiable claim)"
				rec.Completed++
			} else {
				allOK, existing, missing := verifyTaskArtifacts(repoPath, t)
				fact.ExistingArt = existing
				if allOK {
					fact.Resolved = "completed"
					fact.Reason = fmt.Sprintf("all %d declared artifacts exist on disk", pathCount)
					rec.Completed++
				} else {
					fact.Resolved = "failed"
					fact.Reason = "demoted: claimed complete but deliverables missing from disk"
					fact.MissingArt = missing
					t.Status = "failed"
					rec.Demoted++
					rec.Deficient = true
				}
			}
		case "failed":
			fact.Resolved = "failed"
			fact.Reason = "failed status retained (engine never upgrades failures)"
			rec.Failed++
		case "in_progress":
			if final {
				fact.Resolved = "failed"
				fact.Reason = "run ended mid-task; in_progress cannot be complete"
				t.Status = "failed"
				rec.PendingFailed++
				rec.Deficient = true
			} else {
				fact.Resolved = "in_progress"
				fact.Reason = "task still running"
			}
		case "pending":
			if final {
				fact.Resolved = "failed"
				fact.Reason = "run ended with task never started"
				t.Status = "failed"
				rec.PendingFailed++
				rec.Deficient = true
			} else {
				fact.Resolved = "pending"
				fact.Reason = "task not yet started"
			}
		default:
			fact.Resolved = t.Status
			fact.Reason = "unknown status retained verbatim"
		}
		rec.Facts = append(rec.Facts, fact)
	}
	return rec
}

// SetReconciliation records the reconciliation on state (persisted with the run).
func (s *WorkflowState) SetReconciliation(r Reconciliation) {
	s.mu.Lock()
	s.Reconciliation = &r
	s.mu.Unlock()
}

// ReconcilePlanTasks is the engine entry point: reconcile statuses, record the
// result on state, log demotions loudly, and emit nothing (caller owns events).
func (s *WorkflowState) ReconcilePlanTasks(repoPath string, final bool) Reconciliation {
	rec := s.claimTaskArtifacts(repoPath, final)
	s.SetReconciliation(rec)
	for _, f := range rec.Facts {
		if f.Claimed != f.Resolved {
			log.Printf("[M1] task %s demoted: %s -> %s (%s)", f.TaskID, f.Claimed, f.Resolved, f.Reason)
		}
	}
	if rec.Deficient {
		log.Printf("[M1] run %s: %d task(s) demoted during reconciliation", rec.RunID, rec.Demoted+rec.PendingFailed)
	}
	return rec
}

// DeficiencySummary turns a reconciliation into human-named deficiencies for
// cards/reports. Every entry is evidence-backed (fact reason), not narrative.
func (r *Reconciliation) DeficiencySummary() []string {
	if r == nil || !r.Deficient {
		return nil
	}
	var out []string
	for _, f := range r.Facts {
		if f.Claimed == f.Resolved {
			continue
		}
		line := fmt.Sprintf("task %s claimed %s but resolves %s: %s", f.TaskID, f.Claimed, f.Resolved, f.Reason)
		if len(f.MissingArt) > 0 {
			line += "; missing: " + strings.Join(f.MissingArt, ", ")
		}
		out = append(out, line)
	}
	return out
}

// ValidatePlanIntegrity is M1.3: PLAN-exit validation (P-12 fix). A plan may
// not carry a human into approval when it is hollow. Returns a non-nil error
// when the plan must be rejected (caller retries bounded PLAN iterations).
// ScoreSource records where the completeness score came from.
type PlanIntegrity struct {
	OK        bool   `json:"ok"`
	Reason    string `json:"reason"`
	TaskCount int    `json:"task_count"`
}

func ValidatePlanIntegrity(state *WorkflowState) PlanIntegrity {
	if state == nil || state.Plan == nil {
		return PlanIntegrity{OK: false, Reason: "no plan graph was produced"}
	}
	tasks := state.Plan.Tasks
	if len(tasks) == 0 {
		return PlanIntegrity{OK: false, Reason: "plan has 0 tasks (hollow plan)"}
	}
	// Every task needs a description worth reviewing: a task with neither a
	// title nor success criteria is decorative, not labor.
	decorative := 0
	for _, t := range tasks {
		if strings.TrimSpace(t.Description) == "" && strings.TrimSpace(t.SuccessCriteria) == "" {
			decorative++
		}
	}
	if decorative == len(tasks) {
		return PlanIntegrity{OK: false, Reason: fmt.Sprintf("all %d plan tasks are empty of content", len(tasks))}
	}
	return PlanIntegrity{OK: true, Reason: fmt.Sprintf("%d tasks", len(tasks)), TaskCount: len(tasks)}
}

// SortFacts orders facts deterministically for report rendering.
func (r *Reconciliation) SortFacts() {
	if r == nil {
		return
	}
	sort.Slice(r.Facts, func(i, j int) bool { return r.Facts[i].TaskID < r.Facts[j].TaskID })
}

// ---- M2: executed evidence (docs/design/GOVERNED_DELIVERY_MILESTONES.md) ----

// RecordToolEvent appends a proof entry for an executed tool call. Called by
// the driver AFTER the tool executes successfully — failed calls are not proof.
func (s *WorkflowState) RecordToolEvent(phase, toolName string, paths []string, profile string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := ToolEvent{Tool: toolName, Phase: phase, Timestamp: time.Now().UTC().Format(time.RFC3339)}
	for _, p := range paths {
		if strings.TrimSpace(p) != "" {
			e.Paths = append(e.Paths, p)
		}
	}
	e.Profile = profile
	s.ToolProof = append(s.ToolProof, e)
}

// ReadEvents returns every read_file proof entry (M2.2 receipt source).
func (s *WorkflowState) ReadEvents() []ToolEvent {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []ToolEvent
	for _, e := range s.ToolProof {
		if e.Tool == "read_file" {
			out = append(out, e)
		}
	}
	return out
}

// ValidationExecEvents returns every run_validation proof entry for this phase set.
func (s *WorkflowState) ValidationExecEvents() []ToolEvent {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []ToolEvent
	for _, e := range s.ToolProof {
		if e.Tool == "run_validation" {
			out = append(out, e)
		}
	}
	return out
}

// sha256Hex hashes the file at path (relative to repoPath when relative).
func sha256Hex(repoPath, p string) (string, int64, error) {
	path := p
	if repoPath != "" && !filepath.IsAbs(path) {
		path = filepath.Join(repoPath, path)
	}
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// SetRequiredReads records the directive's required-reads contract (engine-only).
func (s *WorkflowState) SetRequiredReads(paths []string) {
	uniq := make([]string, 0, len(paths))
	seen := map[string]bool{}
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		uniq = append(uniq, p)
	}
	s.mu.Lock()
	s.RequiredReads = uniq
	if s.ReadReceipts == nil {
		s.ReadReceipts = map[string]ReadReceipt{}
	}
	s.mu.Unlock()
}

// TrackReads reconciles read_file proof events against the required-reads
// contract: any required path actually read gets a sha256 receipt. Called by
// the driver after each read_file executes (cheap; idempotent).
func (s *WorkflowState) TrackReads(repoPath string) {
	s.mu.RLock()
	required := s.RequiredReads
	s.mu.RUnlock()
	if len(required) == 0 {
		return
	}
	events := s.ReadEvents()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ReadReceipts == nil {
		s.ReadReceipts = map[string]ReadReceipt{}
	}
	for _, req := range required {
		if _, done := s.ReadReceipts[req]; done {
			continue
		}
		for _, e := range events {
			for _, p := range e.Paths {
				if normalizeRelPath(p) == normalizeRelPath(req) {
					sha, size, err := sha256Hex(repoPath, req)
					if err != nil {
						// File vanished or unreadable: record the failure as a
						// receipt-less miss; the gate will name it.
						continue
					}
					s.ReadReceipts[req] = ReadReceipt{
						Path: req, SHA256: sha, SizeBytes: size,
						ReadAt: time.Now().UTC().Format(time.RFC3339),
					}
					break
				}
			}
			if _, done := s.ReadReceipts[req]; done {
				break
			}
		}
	}
}

// MissingRequiredReads returns required files never read (no receipt).
func (s *WorkflowState) MissingRequiredReads() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var missing []string
	for _, req := range s.RequiredReads {
		if _, ok := s.ReadReceipts[req]; !ok {
			missing = append(missing, req)
		}
	}
	return missing
}

// normalizeRelPath makes path comparisons tolerant: strips ./, leading /.
func normalizeRelPath(p string) string {
	p = strings.TrimSpace(p)
	p = strings.TrimPrefix(p, "./")
	p = strings.TrimPrefix(p, "/")
	return p
}

// evidenceTask reports whether a task promised executed proof (validation).
func evidenceTask(t *PlanTask) bool {
	return t != nil && len(t.ValidationProfiles) > 0
}

// validateTaskExecutions is M2.3: a completed task that declared validation
// profiles must show ≥1 executed validation run per declared profile in the
// tool-event log (with engine-recorded pass). Returns missing profile names.
func validateTaskExecutions(t *PlanTask, state *WorkflowState) (missing []string) {
	if t == nil || t.Artifacts == nil {
		return t.ValidationProfiles
	}
	done := map[string]bool{}
	for _, vr := range t.Artifacts.ValidationRuns {
		if vr.Passed {
			done[vr.Profile] = true
		}
	}
	for _, want := range t.ValidationProfiles {
		if !done[want] {
			missing = append(missing, want)
		}
	}
	return missing
}

// ExecuteTaskValidations runs a task's declared validation profiles through the
// injected (allowlisted) verification runner and records each outcome on the
// task's artifacts. Called by the driver at EXECUTION exit. The model supplies
// profile NAMES only; commands come from the registered registry.
func (e *Engine) ExecuteTaskValidations(ctx context.Context, phaseName string) int {
	if e.verify == nil {
		return 0
	}
	e.state.mu.Lock()
	tasks := make([]*PlanTask, 0, len(e.state.Plan.Tasks))
	for i := range e.state.Plan.Tasks {
		if len(e.state.Plan.Tasks[i].ValidationProfiles) > 0 {
			tasks = append(tasks, &e.state.Plan.Tasks[i])
		}
	}
	e.state.mu.Unlock()
	ran := 0
	for _, t := range tasks {
		for _, profile := range t.ValidationProfiles {
			if t.Artifacts == nil {
				t.Artifacts = &TaskArtifacts{}
			}
			// Skip already-passed duplicates (loop-backs re-enter EXECUTION).
			already := false
			for _, vr := range t.Artifacts.ValidationRuns {
				if vr.Profile == profile && vr.Passed {
					already = true
					break
				}
			}
			if already {
				continue
			}
			outcome := e.verify(ctx, profile)
			if !outcome.Ran {
				log.Printf("[M2] task %s validation profile %q unavailable", t.ID, profile)
				t.Artifacts.ValidationRuns = append(t.Artifacts.ValidationRuns, ValidationRun{
					Profile: profile, Passed: false, ExitCode: -1,
					RanAt: time.Now().UTC().Format(time.RFC3339),
				})
				continue
			}
			ran++
			t.Artifacts.ValidationRuns = append(t.Artifacts.ValidationRuns, ValidationRun{
				Profile: profile, Passed: outcome.Passed, ExitCode: outcome.ExitCode,
				RanAt: time.Now().UTC().Format(time.RFC3339),
			})
			e.emitEvent("task.validation", map[string]any{
				"task_id": t.ID, "profile": profile, "passed": outcome.Passed, "exit_code": outcome.ExitCode,
			})
		}
	}
	return ran
}

// ReconcileEvidenceClaims is the M2 extension of reconciliation: beyond M1's
// artifact existence, a completed task that declared validation profiles must
// show executed-and-passed runs; otherwise it is demoted with the missing
// profiles named. Runs claimTaskArtifacts first (M1 facts), then this.
func (s *WorkflowState) ReconcileEvidenceClaims() (demoted []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Plan == nil {
		return nil
	}
	for i := range s.Plan.Tasks {
		t := &s.Plan.Tasks[i]
		if t.Status != "completed" || !evidenceTask(t) {
			continue
		}
		missing := validateTaskExecutions(t, s)
		if len(missing) > 0 {
			t.Status = "failed"
			demoted = append(demoted, fmt.Sprintf(
				"task %s claimed completed but never executed promised validation: %s",
				t.ID, strings.Join(missing, ", ")))
		}
	}
	return demoted
}

// EvidenceGaps (M2.3) lists tasks claiming completed while their promised,
// engine-executed validation shows no passing run — the mechanical
// "promised but never executed" report for cards/reports.
func (s *WorkflowState) EvidenceGaps() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.Plan == nil {
		return nil
	}
	var gaps []string
	for i := range s.Plan.Tasks {
		t := &s.Plan.Tasks[i]
		if !evidenceTask(t) {
			continue
		}
		passedAll := true
		var passedMap = map[string]bool{}
		if t.Artifacts != nil {
			for _, vr := range t.Artifacts.ValidationRuns {
				if vr.Passed {
					passedMap[vr.Profile] = true
				}
			}
		}
		for _, want := range t.ValidationProfiles {
			if !passedMap[want] {
				passedAll = false
				break
			}
		}
		if !passedAll {
			ranDetail := "never executed"
			if t.Artifacts != nil && len(t.Artifacts.ValidationRuns) > 0 {
				var parts []string
				for _, vr := range t.Artifacts.ValidationRuns {
					parts = append(parts, fmt.Sprintf("%s=exit%d(passed=%v)", vr.Profile, vr.ExitCode, vr.Passed))
				}
				ranDetail = "runs: " + strings.Join(parts, ", ")
			}
			gaps = append(gaps, fmt.Sprintf("task %s promised validation [%s] but %s",
				t.ID, strings.Join(t.ValidationProfiles, ", "), ranDetail))
		}
	}
	return gaps
}

// ---- M3: delivery reconciliation (docs/design/GOVERNED_DELIVERY_MILESTONES.md) ----

// RemoteState is the engine's mechanical fact about the run's branch on the
// git remote, queried via `git ls-remote` (never model claims).
type RemoteState struct {
	RepoPath    string `json:"repo_path"`
	Branch      string `json:"branch,omitempty"`
	RemoteHead  string `json:"remote_head,omitempty"`  // remote branch head SHA ("" = branch absent)
	LocalHead   string `json:"local_head,omitempty"`   // local HEAD SHA
	InSync      bool   `json:"in_sync"`                // remote head == local head
	Queried     bool   `json:"queried"`                // false when no remote configured
	CheckFailed string `json:"check_failed,omitempty"` // mechanical failure note (no remote, network, etc.)
	CheckedAt   string `json:"checked_at"`
}

// DeliveryExpectation is one directive-declared deliverable contract line (M3.2):
// an artifact path that must exist, a branch that must exist, or a PR that must
// exist. Kind: "file" | "branch". (PR verification is lane-specific and stays
// with the caller's tooling; file/branch checks are mechanical everywhere.)
type DeliveryExpectation struct {
	Kind string `json:"kind"` // file|branch
	Path string `json:"path"` // artifact path or branch name
	Met  bool   `json:"met"`
	Note string `json:"note,omitempty"`
}

// remoteHeadSHA queries the git remote for a branch's head SHA. Pure git
// plumbing — returns found=false when the branch is absent from the remote.
func remoteHeadSHA(ctx context.Context, repoPath, branch string) (sha string, found bool, err error) {
	out, err := gitxRun(ctx, repoPath, "ls-remote", "--heads", "origin", branch)
	if err != nil {
		return "", false, err
	}
	out = strings.TrimSpace(out)
	if out == "" {
		return "", false, nil
	}
	fields := strings.Fields(out)
	if len(fields) == 0 {
		return "", false, nil
	}
	return fields[0], true, nil
}

// localHeadSHA reads the repo's current HEAD.
func localHeadSHA(ctx context.Context, repoPath string) (string, error) {
	out, err := gitxRun(ctx, repoPath, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// gitxRun is a thin indirection over shell git for engine verification.
// Kept separate from gitx.RunCommand to keep honesty.go dependency-light and
// to make the verification seam explicit (and mockable in tests).
func gitxRun(ctx context.Context, dir string, args ...string) (string, error) {
	return gitxRunImpl(ctx, dir, args...)
}

// shortSHA truncates a hex SHA for card display.
func shortSHA(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

// VerifyDeliveryExpectations is M3.2: mechanically check directive-declared
// deliverable files against the repo at final. Results are recorded on state
// as DeliveryExpectations (met/unmet with reasons) and rendered on cards.
func (s *WorkflowState) VerifyDeliveryExpectations(repoPath string) []DeliveryExpectation {
	s.mu.RLock()
	paths := append([]string(nil), s.DeliveryExpectationPaths()...)
	s.mu.RUnlock()
	if len(paths) == 0 {
		return nil
	}
	out := make([]DeliveryExpectation, 0, len(paths))
	for _, p := range paths {
		de := DeliveryExpectation{Kind: "file", Path: p}
		if ok, reason := artifactExists(repoPath, p); ok {
			de.Met = true
			de.Note = reason
		} else {
			de.Met = false
			de.Note = "declared deliverable missing at final: " + reason
		}
		out = append(out, de)
	}
	s.mu.Lock()
	s.DeliveryExpectations = out
	s.mu.Unlock()
	return out
}

// SetDeliveryExpectations records the directive's deliverable contract.
func (s *WorkflowState) SetDeliveryExpectations(paths []string) {
	s.mu.Lock()
	s.DeliveryExpectations = nil
	s.mu.Unlock()
	uniq := make([]string, 0, len(paths))
	seen := map[string]bool{}
	for _, p := range paths {
		p = normalizeRelPath(p)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		uniq = append(uniq, p)
	}
	s.mu.Lock()
	for _, p := range uniq {
		s.DeliveryExpectations = append(s.DeliveryExpectations, DeliveryExpectation{Kind: "file", Path: p})
	}
	s.mu.Unlock()
}

// DeliveryExpectationPaths returns declared paths (read helper under lock).
func (s *WorkflowState) DeliveryExpectationPaths() []string {
	var out []string
	for _, de := range s.DeliveryExpectations {
		out = append(out, de.Path)
	}
	return out
}

// UnmetDeliveryExpectations returns the missing-deliverable lines for cards.
func (s *WorkflowState) UnmetDeliveryExpectations() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []string
	for _, de := range s.DeliveryExpectations {
		if !de.Met {
			out = append(out, fmt.Sprintf("deliverable `%s` missing: %s", de.Path, de.Note))
		}
	}
	return out
}

// ---- M5.3: feedback-response rejection surfacing ----

// FeedbackRejection records one mechanically-rejected feedback command with
// the reason, so the next pause card can show a visible correction instead of
// silently dropping the command (the dead-signal path).
type FeedbackRejection struct {
	Kind     string `json:"kind"`     // approval|review
	Claimant string `json:"claimant"` // who tried (normalized, may be empty)
	Decision string `json:"decision"` // what they sent (raw)
	Reason   string `json:"reason"`   // unknown_decision|unauthorized_identity|unmatched_run
	At       string `json:"at"`
}

// RecordRejectedFeedback appends a rejection with a timestamp (bounded to the
// last 10 corrections — cards are for humans, not archives).
func (s *WorkflowState) RecordRejectedFeedback(kind, claimant, decision, reason string) {
	s.mu.Lock()
	s.RejectedFeedback = append(s.RejectedFeedback, FeedbackRejection{
		Kind: kind, Claimant: claimant, Decision: decision, Reason: reason,
		At: time.Now().UTC().Format(time.RFC3339),
	})
	if len(s.RejectedFeedback) > 10 {
		s.RejectedFeedback = s.RejectedFeedback[len(s.RejectedFeedback)-10:]
	}
	s.mu.Unlock()
}

// RejectedFeedbackLines renders corrections for pause cards.
func (s *WorkflowState) RejectedFeedbackLines() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []string
	for _, r := range s.RejectedFeedback {
		switch r.Reason {
		case "unknown_decision":
			out = append(out, fmt.Sprintf("❓ %s command from %q used decision %q — not in approved/changes_requested/rejected; it did nothing. Valid: `approve <run-id>`, `changes_requested <run-id>`, `reject <run-id>`", r.Kind, r.Claimant, r.Decision))
		case "unauthorized_identity":
			out = append(out, fmt.Sprintf("🚫 %s command from %q — identity is not a configured %s for this run; it did nothing.", r.Kind, r.Claimant, r.Kind))
		case "unmatched_run":
			out = append(out, fmt.Sprintf("🏷️ %s command from %q referenced no live run; it did nothing.", r.Kind, r.Claimant))
		}
	}
	return out
}
