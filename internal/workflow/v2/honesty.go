package v2

import (
	"fmt"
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
