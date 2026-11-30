package budgetsup

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Session is a Supervisor bound to a durable JSON ledger file. Every mutating
// operation atomically rewrites the file (write temp + rename) so a restarted
// process resumes the same tranche accounting instead of silently resetting
// it. The file also persists the stop reason for post-run disclosure.
type Session struct {
	sup         *Supervisor
	path        string
	lockF       *os.File
	limits      Limits // the authorization this Session was opened with
	fingerprint string // canonical fingerprint bound into the ledger (may be "")
}

// LimitsFingerprint is a canonical digest of the authorization ceilings plus
// the raw limits file bytes (when opened through the eval gate). It bindings
// a ledger to ONE specific authorization (Batch 12 §3): reopening with any
// different ceilings or file fails closed instead of silently re-arming.
func LimitsFingerprint(limits Limits, rawLimitsFile []byte) string {
	h := sha256.New()
	fmt.Fprintf(h, "attempts=%d|in=%d|out=%d|wall=%s|headroom=%d|",
		limits.MaxAttempts, limits.MaxInputTokens, limits.MaxOutputTokens,
		limits.WallClock, limits.HeadroomInputPct)
	if len(rawLimitsFile) > 0 {
		fmt.Fprintf(h, "file=%s", rawLimitsFile)
	}
	return fmt.Sprintf("v1_%x", h.Sum(nil)[:16])
}

// SessionLimits is the on-disk envelope: the authorization (ceilings +
// fingerprint), the ledger state, and the stop reason. Limits are written on
// first creation and preserved verbatim afterwards — a ledger records the
// authorization it was opened with (D2 fix: the previous envelope never
// persisted limits, so every ledger recorded zero ceilings).
type SessionLimits struct {
	Limits            Limits `json:"limits"`
	State             State  `json:"state"`
	LimitsFingerprint string `json:"limits_fingerprint,omitempty"`
}

// OpenSession loads (or initializes) a session ledger at path. An existing
// file's totals are restored into the supervisor, so resume/restart cannot
// reset the tranche ledger. The wall clock merges with the recorded start.
func OpenSession(path string, limits Limits) (*Session, error) {
	return openSessionFingerprint(path, limits, nil)
}

// OpenSessionWithFingerprint opens (or resumes) a ledger bound to a
// canonical fingerprint of its authorization. A restart with DIFFERENT
// ceilings or a different limits file is refused before any invocation.
// Fingerprint is optional (nil = legacy callers, fingerprint not required).
func OpenSessionWithFingerprint(path string, limits Limits, fingerprint string) (*Session, error) {
	if fingerprint == "" {
		return nil, errors.New("budgetsup: empty limits fingerprint")
	}
	return openSessionFingerprint(path, limits, &fingerprint)
}

func openSessionFingerprint(path string, limits Limits, fingerprint *string) (*Session, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	lockF, err := acquireLedgerLock(path)
	if err != nil {
		return nil, err
	}
	sup := New(limits)
	s := &Session{sup: sup, path: path, lockF: lockF, limits: limits}
	raw, err := os.ReadFile(path)
	if errorsIsNotExist(err) {
		if fingerprint != nil {
			s.fingerprint = *fingerprint
		}
		if werr := s.saveLocked(); werr != nil {
			return nil, werr
		}
		return s, nil
	}
	if err != nil {
		releaseLedgerLock(lockF)
		return nil, err
	}
	var env SessionLimits
	if uerr := json.Unmarshal(raw, &env); uerr != nil {
		// A corrupt ledger must stop admission, not silently re-open budget.
		sup.Stop("ledger_corrupt")
		if werr := s.saveLocked(); werr != nil {
			return nil, werr
		}
		return s, nil
	}
	// Authorization integrity: an existing ledger carries its original
	// ceilings. Reopening with different ones must fail closed (the state
	// totals still restore for reporting, but admission stays stopped).
	limitsChanged := env.Limits != (Limits{}) && env.Limits != limits
	if limitsChanged {
		prevWhy := env.State.StopReason
		sup.Restore(env.State)
		combined := "limits_mismatch"
		if prevWhy != "" {
			combined = combined + "; original_stop=" + prevWhy
		}
		sup.Stop(combined)
		if fingerprint != nil && (env.LimitsFingerprint != "" && env.LimitsFingerprint != *fingerprint) {
			sup.Stop("fingerprint_mismatch")
		}
		if werr := s.saveLocked(); werr != nil {
			return nil, werr
		}
		return s, nil
	}
	if fingerprint != nil && env.LimitsFingerprint != "" && env.LimitsFingerprint != *fingerprint {
		sup.Restore(env.State)
		sup.Stop("fingerprint_mismatch")
		if werr := s.saveLocked(); werr != nil {
			return nil, werr
		}
		return s, nil
	}
	if fingerprint != nil {
		s.fingerprint = env.LimitsFingerprint
		if s.fingerprint == "" {
			s.fingerprint = *fingerprint
		}
	}
	sup.Restore(env.State)
	if werr := s.saveLocked(); werr != nil {
		return nil, werr
	}
	return s, nil
}

// Reserve admits one attempt and persists the ledger. If the ledger cannot
// be persisted, the reservation is cancelled and admission is stopped: an
// unrecordable reservation must not spend budget.
func (s *Session) Reserve() error {
	err := s.sup.Reserve()
	if cerr := s.saveLocked(); cerr != nil && err == nil {
		s.sup.Stop("ledger_persist_failed")
		return ErrBudgetExhausted
	}
	if err != nil {
		return err
	}
	if serr := s.saveLocked(); serr != nil {
		s.sup.Stop("ledger_persist_failed")
		return ErrBudgetExhausted
	}
	return nil
}

// ReserveWithID admits one attempt and persists the ledger, with the same
// persist-failure safety as Reserve.
func (s *Session) ReserveWithID() (int, error) {
	id, err := s.sup.ReserveWithID()
	if serr := s.saveLocked(); serr != nil {
		if id != 0 {
			s.sup.Cancel(id)
		}
		s.sup.Stop("ledger_persist_failed")
		return 0, ErrBudgetExhausted
	}
	if err != nil {
		return 0, err
	}
	return id, nil
}

// Complete records usage exactly once and persists the ledger.
func (s *Session) Complete(id int, u Usage) {
	s.sup.Complete(id, u)
	s.saveLockedAsync()
}

// Cancel releases a reservation and persists the ledger.
func (s *Session) Cancel(id int) {
	s.sup.Cancel(id)
	s.saveLockedAsync()
}

// Stop refuses all future admissions and persists the ledger.
func (s *Session) Stop(reason string) {
	s.sup.Stop(reason)
	s.saveLockedAsync()
}

// Close releases the ledger file lock. The Session must not be used after
// Close; a subsequent OpenSession (same or other process) then owns it.
func (s *Session) Close() error {
	if s.lockF == nil {
		return nil
	}
	err := releaseLedgerLock(s.lockF)
	s.lockF = nil
	return err
}

// Supervisor exposes the underlying supervisor for snapshots/tests.
func (s *Session) Supervisor() *Supervisor { return s.sup }

// State returns the current durable state.
func (s *Session) State() State { return s.sup.SnapshotState() }

// saveLockedAsync serializes the ledger; errors are sticky-stopped so a
// persist failure cannot turn into free budget.
func (s *Session) saveLockedAsync() {
	if err := s.saveLocked(); err != nil {
		s.sup.Stop("ledger_persist_failed")
	}
}

func (s *Session) saveLocked() error {
	env := SessionLimits{State: s.sup.SnapshotState()}
	// Authorization immutability: the FIRST save persists the opening
	// ceilings + fingerprint; every later save preserves them verbatim
	// (a mismatching open may never overwrite the ledger's authorization).
	if raw, err := os.ReadFile(s.path); err == nil && len(raw) > 0 {
		var prev SessionLimits
		if jerr := json.Unmarshal(raw, &prev); jerr == nil {
			env.Limits = prev.Limits
			env.LimitsFingerprint = prev.LimitsFingerprint
			if env.Limits == (Limits{}) && s.limits != (Limits{}) {
				env.Limits = s.limits
			}
		}
	} else {
		env.Limits = s.limits
		env.LimitsFingerprint = s.fingerprint
	}
	data, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func errorsIsNotExist(err error) bool {
	return err != nil && os.IsNotExist(err)
}
