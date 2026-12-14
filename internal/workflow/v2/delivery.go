package v2

import (
	"context"
	"fmt"
	"log"
	"os/exec"
	"strings"
	"time"
)

// delivery.go — governed delivery M3 (docs/design/GOVERNED_DELIVERY_MILESTONES.md).
// Doctrine: delivery promises (push/branch/PR) are reconciled against the
// WORLD, not the model's word. Pure git plumbing; no model judgment.

// gitxRunImpl is the production implementation of gitxRun (direct exec).
// Tests override gitxRunImpl to script remote responses.
var gitxRunImpl = func(ctx context.Context, dir string, args ...string) (string, error) {
	full := append([]string{"-C", dir}, args...)
	cmd := exec.CommandContext(ctx, "git", full...)
	out, err := cmd.Output()
	return string(out), err
}

// ReconcileDelivery queries the remote for the run branch and records the
// mechanical truth on state. repoPath=="" or a missing remote yields
// Queried=false with a note — honest absence, not fake success.
func (s *WorkflowState) ReconcileDelivery(ctx context.Context, repoPath, branch string, requirePush bool) *RemoteState {
	rs := RemoteState{RepoPath: repoPath, Branch: branch, CheckedAt: time.Now().UTC().Format(time.RFC3339)}
	if repoPath == "" {
		rs.CheckFailed = "no repo path recorded for this run"
		s.mu.Lock()
		s.Delivery = &rs
		s.mu.Unlock()
		return &rs
	}
	// Local head first (always mechanically available).
	lh, err := localHeadSHA(ctx, repoPath)
	if err != nil {
		rs.CheckFailed = "local HEAD unresolvable: " + err.Error()
	} else {
		rs.LocalHead = lh
	}
	if requirePush {
		sha, found, qerr := remoteHeadSHA(ctx, repoPath, branch)
		switch {
		case qerr != nil:
			rs.CheckFailed = "remote query failed: " + strings.TrimSpace(qerr.Error())
		case !found:
			rs.CheckFailed = "branch absent from remote origin (promised push not delivered)"
		default:
			rs.RemoteHead = sha
			rs.InSync = sha != "" && sha == rs.LocalHead
			if !rs.InSync {
				rs.CheckFailed = fmt.Sprintf("remote head %s differs from local HEAD %s (push stale)", shortSHA(sha), shortSHA(rs.LocalHead))
			}
		}
	}
	rs.Queried = rs.CheckFailed == "" || strings.Contains(rs.CheckFailed, "differs") || strings.Contains(rs.CheckFailed, "absent")
	s.mu.Lock()
	s.Delivery = &rs
	s.mu.Unlock()
	if rs.CheckFailed != "" && requirePush {
		log.Printf("[M3] run %s delivery: %s", s.RunID, rs.CheckFailed)
	}
	return &rs
}

// DeliveryGaps mechanically lists unmet delivery expectations for cards/reports.
func (s *WorkflowState) DeliveryGaps(requirePush bool) []string {
	s.mu.RLock()
	rs := s.Delivery
	s.mu.RUnlock()
	if rs == nil || !requirePush {
		return nil
	}
	if rs.CheckFailed != "" {
		return []string{"delivery reconciliation: " + rs.CheckFailed}
	}
	return nil
}
