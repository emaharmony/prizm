package workstart

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// P-9 (Ema-reported 2026-12-10): "if I accept 2 requests it'll put down 2
// identical tasks." Work-start used to mint a fresh gl-<unix> run per accepted
// submission with no dedupe: no request id on the wire, no ledger, no
// active-run content guard. AcceptanceLedger closes that gap mechanically:
//
//   request_id  -> first accept claims it and records the created run ID;
//                  repeat accepts return the EXISTING run (idempotent replay).
//   (project,prompt) fingerprint -> if an ACTIVE run carries the same
//                  fingerprint, a new run is refused unless Force is set.
//
// The ledger is a small JSON file guarded by a mutex — the same durability
// tier as the gated-loop workflow state files (crash-safe enough: a torn write
// costs the dedupe record, never workflow state). Storage is best-effort: if
// the ledger cannot be read or written the caller FAILS CLOSED (refuse to
// start) because an unrecorded accept is exactly the duplicate-run hazard.

// PromptFingerprint returns the sha256 of the normalized prompt, used for
// content-level duplicate detection across separately-issued requests.
func PromptFingerprint(prompt string) string {
	normalized := strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(prompt))), " ")
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])[:32]
}

// LedgerEntry records one accepted work-start request.
type LedgerEntry struct {
	RequestID   string    `json:"request_id"`
	RunID       string    `json:"run_id"`
	ProjectID   string    `json:"project_id"`
	Fingerprint string    `json:"fingerprint"`
	AcceptedAt  time.Time `json:"accepted_at"`
	RequestedBy string    `json:"requested_by,omitempty"`
}

// ActiveRun is the minimal view of a live gated-loop run needed for the
// content guard; produced by LoadActiveRuns.
type ActiveRun struct {
	RunID      string `json:"run_id"`
	Status     string `json:"status"`
	ProjectID  string `json:"project_id"`
	Fingerprint string `json:"fingerprint,omitempty"`
}

// DuplicateDecision is the outcome of an idempotency check.
type DuplicateDecision struct {
	Duplicate      bool
	ExistingRunID  string // non-empty when Duplicate (replayed request or active content match)
	Reason         string
}

// AcceptanceLedger is a mutex-guarded JSON-file ledger of accepted requests.
type AcceptanceLedger struct {
	mu      sync.Mutex
	path    string
	entries map[string]LedgerEntry
}

// LedgerFilename returns the canonical name for the ledger in stateDir.
var ledgerName = "work-start-ledger.json"

// NewAcceptanceLedger opens (or initializes) the ledger at stateDir.
func NewAcceptanceLedger(stateDir string) (*AcceptanceLedger, error) {
	if strings.TrimSpace(stateDir) == "" {
		return nil, fmt.Errorf("workstart: acceptance ledger requires a state dir")
	}
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return nil, fmt.Errorf("workstart: create ledger dir: %w", err)
	}
	l := &AcceptanceLedger{path: filepath.Join(stateDir, ledgerName), entries: map[string]LedgerEntry{}}
	raw, err := os.ReadFile(l.path)
	switch {
	case err == nil:
		if uerr := json.Unmarshal(raw, &l.entries); uerr != nil {
			// A corrupt ledger must not silently allow duplicate starts.
			return nil, fmt.Errorf("workstart: ledger %s corrupt: %w", l.path, uerr)
		}
	case os.IsNotExist(err):
		// first use
	default:
		return nil, fmt.Errorf("workstart: read ledger: %w", err)
	}
	return l, nil
}

// CheckAndRecord atomically decides whether reqID is a replay of an already
// accepted request. On first sight it records the entry and returns
// (created=true, ""); on replay it returns (false, existingRunID).
func (l *AcceptanceLedger) CheckAndRecord(reqID, projectID, fingerprint, requestedBy, runID string) (bool, string, error) {
	reqID = strings.TrimSpace(reqID)
	if reqID == "" {
		return false, "", fmt.Errorf("workstart: request_id is required (fail-closed)")
	}
	if strings.TrimSpace(runID) == "" {
		return false, "", fmt.Errorf("workstart: run_id is required")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if prior, ok := l.entries[reqID]; ok {
		// Same request replayed: idempotent success bound to the original run.
		// A differing run ID for the same request ID is a caller bug — refuse.
		if prior.RunID != runID {
			return false, prior.RunID, fmt.Errorf("workstart: request %s already accepted as %s", reqID, prior.RunID)
		}
		return false, prior.RunID, nil
	}
	l.entries[reqID] = LedgerEntry{
		RequestID: reqID, RunID: runID, ProjectID: projectID,
		Fingerprint: fingerprint, AcceptedAt: time.Now().UTC(), RequestedBy: requestedBy,
	}
	if err := l.persistLocked(); err != nil {
		// Roll back the in-memory add so a failed persist can't diverge.
		delete(l.entries, reqID)
		return false, "", err
	}
	return true, "", nil
}

// PriorRun returns the run ID a request was accepted as, without mutating.
func (l *AcceptanceLedger) PriorRun(reqID string) (string, bool) {
	reqID = strings.TrimSpace(reqID)
	if reqID == "" {
		return "", false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	e, ok := l.entries[reqID]
	return e.RunID, ok
}

// ClaimRunID mints the caller-supplied candidate run ID uniquely: if it is
// already present (clock-second collision), a suffix is appended until free.
func (l *AcceptanceLedger) ClaimRunID(candidate string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	used := map[string]bool{}
	for _, e := range l.entries {
		used[e.RunID] = true
	}
	base := candidate
	for i := 1; ; i++ {
		if !used[candidate] {
			return candidate
		}
		candidate = fmt.Sprintf("%s-%d", base, i)
	}
}

// ActiveFingerprintMatch scans the known ACTIVE runs for the same content
// fingerprint. Caller supplies the active-run snapshot (see LoadActiveRuns);
// the ledger only owns entries it recorded.
func (l *AcceptanceLedger) ActiveFingerprintMatch(projectID, fingerprint string, active []ActiveRun) (DuplicateDecision, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, r := range active {
		if r.ProjectID != projectID {
			continue
		}
		if r.Fingerprint == "" || r.Fingerprint != fingerprint {
			continue
		}
		switch strings.ToLower(r.Status) {
		case "paused", "in_progress", "running":
			return DuplicateDecision{Duplicate: true, ExistingRunID: r.RunID,
				Reason: fmt.Sprintf("identical work is already active for project %s (run %s, status %s); pass force=true to run anyway", projectID, r.RunID, r.Status)}, nil
		}
	}
	return DuplicateDecision{}, nil
}

// CheckActiveFingerprint is the standalone content-guard check (no ledger
// state needed): matches any active run with the same (project, fingerprint).
func CheckActiveFingerprint(projectID, fingerprint string, active []ActiveRun) (DuplicateDecision, error) {
	for _, r := range active {
		if r.ProjectID != projectID || r.Fingerprint == "" || r.Fingerprint != fingerprint {
			continue
		}
		switch strings.ToLower(r.Status) {
		case "paused", "in_progress", "running":
			return DuplicateDecision{Duplicate: true, ExistingRunID: r.RunID,
				Reason: fmt.Sprintf("identical work is already active for project %s (run %s, status %s); pass force=true to run anyway", projectID, r.RunID, r.Status)}, nil
		}
	}
	return DuplicateDecision{}, nil
}

// persistLocked writes the ledger file atomically (tmp + rename).
func (l *AcceptanceLedger) persistLocked() error {
	raw, err := json.MarshalIndent(l.entries, "", "  ")
	if err != nil {
		return fmt.Errorf("workstart: encode ledger: %w", err)
	}
	tmp := l.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return fmt.Errorf("workstart: write ledger: %w", err)
	}
	if err := os.Rename(tmp, l.path); err != nil {
		return fmt.Errorf("workstart: commit ledger: %w", err)
	}
	return nil
}

// LoadActiveRuns reads stateDir's workflow-gl-*.json state files and returns
// runs that are still paused/in_progress, with their prompt fingerprints.
// Fingerprint is derived from the stored run's task prompt when available;
// runs predating P-9 have no recorded fingerprint and are skipped by the
// content guard (they were never dedupable anyway).
func LoadActiveRuns(stateDir string, fingerprintOf func(runID string) (string, bool)) []ActiveRun {
	matches, _ := filepath.Glob(filepath.Join(stateDir, "workflow-gl-*.json"))
	active := make([]ActiveRun, 0, len(matches))
	for _, m := range matches {
		raw, err := os.ReadFile(m)
		if err != nil {
			continue
		}
		var probe struct {
			RunID     string `json:"run_id"`
			Status    string `json:"status"`
			ProjectID string `json:"project_id"`
		}
		if json.Unmarshal(raw, &probe) != nil || probe.RunID == "" {
			continue
		}
		switch strings.ToLower(probe.Status) {
		case "paused", "in_progress", "running":
		default:
			continue
		}
		fp := ""
		if fingerprintOf != nil {
			fp, _ = fingerprintOf(probe.RunID)
		}
		active = append(active, ActiveRun{RunID: probe.RunID, Status: probe.Status, ProjectID: probe.ProjectID, Fingerprint: fp})
	}
	return active
}
