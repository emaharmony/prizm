package v2

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// baseline.go — governed delivery M4 (docs/design/GOVERNED_DELIVERY_MILESTONES.md).
// Doctrine: a run's claim of "up to date with main" is reconciled against the
// remote at run start. Stale baselines surface BEFORE approval, not in review.

// BaselineCheck is the engine's mechanical freshness fact about the run base.
type BaselineCheck struct {
	RepoPath     string `json:"repo_path"`
	Directive    string `json:"directive,omitempty"`   // directive-declared pin (SHA or branch name)
	PinnedSHA    string `json:"pinned_sha,omitempty"`  // resolved SHA of the pin ("" = none declared)
	OriginHead   string `json:"origin_head,omitempty"` // origin/<main-branch> head at check time
	MergeBase    string `json:"merge_base,omitempty"`  // merge-base(origin head, local HEAD)
	Fresh        bool   `json:"fresh"`                 // merge-base == origin head (nothing new upstream)
	StaleCommits int    `json:"stale_commits"`         // origin head ahead of merge-base commits
	Checked      bool   `json:"checked"`
	CheckFailed  string `json:"check_failed,omitempty"`
	CheckedAt    string `json:"checked_at"`
}

// baselineRunner is the mechanical seam for git operations; tests override.
var baselineRun = func(ctx context.Context, dir string, args ...string) (string, error) {
	return gitxRunImpl(ctx, dir, args...)
}

// ReconcileBaseline runs at RUN START: resolve the directive pin (SHA directly,
// or a ref like origin/main), fetch, then compare origin head against local.
// Missing remote/fetch failure is honestly recorded — never faked fresh.
func (s *WorkflowState) ReconcileBaseline(ctx context.Context, repoPath, pin string) *BaselineCheck {
	bc := BaselineCheck{RepoPath: repoPath, Directive: pin, CheckedAt: time.Now().UTC().Format(time.RFC3339)}
	defer func() {
		s.mu.Lock()
		s.Baseline = &bc
		s.mu.Unlock()
	}()
	if repoPath == "" {
		bc.CheckFailed = "no repo path recorded for this run"
		return &bc
	}
	if pin != "" && !strings.Contains(pin, "/") { // bare SHA pin
		if out, err := baselineRun(ctx, repoPath, "cat-file", "-t", strings.TrimSpace(pin)); err == nil {
			bc.PinnedSHA = strings.TrimSpace(pin)
			_ = out
		} else {
			bc.CheckFailed = fmt.Sprintf("directive baseline pin %s does not resolve to an object", pin)
			return &bc
		}
	}
	// Fetch the remote head of the pin's branch (default origin/main, or pin ref).
	ref := pin
	if ref == "" {
		ref = "origin/main"
	} else if bc.PinnedSHA != "" {
		// SHA pins still need a branch to compare against for staleness.
		ref = "origin/main"
	}
	if out, err := baselineRun(ctx, repoPath, "rev-parse", "--verify", "--quiet", ref); err == nil {
		bc.OriginHead = strings.TrimSpace(out)
	} else {
		// Try a fetch first, then re-resolve (mechanical; network failure is honest).
		if ferr := runFetch(ctx, repoPath); ferr != nil {
			bc.CheckFailed = "remote fetch failed: " + ferr.Error()
			return &bc
		}
		out, err := baselineRun(ctx, repoPath, "rev-parse", "--verify", "--quiet", ref)
		if err != nil {
			bc.CheckFailed = fmt.Sprintf("baseline ref %s does not resolve (no remote main?)", ref)
			return &bc
		}
		bc.OriginHead = strings.TrimSpace(out)
	}
	lh, err := baselineRun(ctx, repoPath, "rev-parse", "HEAD")
	if err != nil {
		bc.CheckFailed = "local HEAD unresolvable: " + err.Error()
		return &bc
	}
	mb, err := baselineRun(ctx, repoPath, "merge-base", bc.OriginHead, strings.TrimSpace(lh))
	if err != nil {
		bc.CheckFailed = "merge-base failed: " + err.Error()
		return &bc
	}
	bc.MergeBase = strings.TrimSpace(mb)
	bc.Fresh = bc.MergeBase == bc.OriginHead
	if !bc.Fresh {
		if out, cerr := baselineRun(ctx, repoPath, "rev-list", "--count", bc.MergeBase+".."+bc.OriginHead); cerr == nil {
			fmt.Sscanf(strings.TrimSpace(out), "%d", &bc.StaleCommits)
		}
	}
	bc.Checked = true
	return &bc
}

func runFetch(ctx context.Context, repoPath string) error {
	_, err := baselineRun(ctx, repoPath, "fetch", "--quiet", "origin")
	return err
}

// BaselineWarnings renders the staleness fact for approval cards (⚠ block).
func (s *WorkflowState) BaselineWarnings() []string {
	s.mu.RLock()
	bc := s.Baseline
	s.mu.RUnlock()
	if bc == nil || bc.Checked && bc.Fresh && bc.CheckFailed == "" {
		return nil
	}
	var out []string
	switch {
	case bc.CheckFailed != "":
		out = append(out, "baseline check failed: "+bc.CheckFailed)
	case !bc.Fresh:
		out = append(out, fmt.Sprintf("baseline stale: origin %s has %d commit(s) not in this run's base (merge-base %s)", shortSHA(bc.OriginHead), bc.StaleCommits, shortSHA(bc.MergeBase)))
	}
	return out
}

// ---- M5.1: work-type-weighted cards ----

// codeOnlyDomains are confidence domains that measure code work; a docs-only
// run scores 0% on them through no fault of the work. Weighted evaluation and
// card rendering exclude them when the directive declares a non-code type.
var codeOnlyDomains = map[string]bool{
	"test_coverage": true, "tool_capability": true, "edge_case_awareness": true,
}

// ApplicableConfidenceDomains returns the domains relevant to the run's work
// type (mechanical filter from the declared WorkType; unknown/empty → all).
func (s *WorkflowState) ApplicableConfidenceDomains(all []string) []string {
	s.mu.RLock()
	wt := s.WorkType
	s.mu.RUnlock()
	switch wt {
	case "docs", "planning":
		out := make([]string, 0, len(all))
		for _, d := range all {
			if !codeOnlyDomains[d] {
				out = append(out, d)
			}
		}
		return out
	default:
		return all
	}
}

// WorkTypeLabel renders the declared type for cards ("" → code default).
func (s *WorkflowState) WorkTypeLabel() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.WorkType == "" {
		return "code"
	}
	return s.WorkType
}

// defaultConfidenceDomains is the engine's standing confidence domain list
// (mirrors config.go defaults) for cards without a configured gate list.
func defaultConfidenceDomains() []string {
	return []string{
		"codebase_understanding", "requirements_clarity", "approach_viability",
		"tool_capability", "dependency_health", "test_coverage", "edge_case_awareness",
	}
}

// domainConfidenceExclusion marks code-only domains as excluded when the run's
// work type makes them inapplicable (card legibility for docs/planning).
func domainConfidenceExclusion(s *WorkflowState, domain string) string {
	if s.WorkTypeLabel() == "code" {
		return ""
	}
	for _, d := range s.ApplicableConfidenceDomains(defaultConfidenceDomains()) {
		if d == domain {
			return ""
		}
	}
	return " (excluded: not applicable to " + s.WorkTypeLabel() + " work)"
}
