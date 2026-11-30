package budgetsup

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Session is a Supervisor bound to a durable JSON ledger file. Every mutating
// operation atomically rewrites the file (write temp + rename) so a restarted
// process resumes the same tranche accounting instead of silently resetting
// it. The file also persists the stop reason for post-run disclosure.
type Session struct {
	sup   *Supervisor
	path  string
	lockF *os.File
}

// SessionLimits is the on-disk envelope: limits plus the ledger state.
type SessionLimits struct {
	Limits Limits `json:"limits"`
	State  State  `json:"state"`
}

// OpenSession loads (or initializes) a session ledger at path. An existing
// file's totals are restored into the supervisor, so resume/restart cannot
// reset the tranche ledger. The wall clock merges with the recorded start.
func OpenSession(path string, limits Limits) (*Session, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	lockF, err := acquireLedgerLock(path)
	if err != nil {
		return nil, err
	}
	sup := New(limits)
	s := &Session{sup: sup, path: path, lockF: lockF}
	raw, err := os.ReadFile(path)
	if errorsIsNotExist(err) {
		if werr := s.saveLocked(); werr != nil {
			return nil, werr
		}
		return s, nil
	}
	if err != nil {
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
	// Limits written only on first creation to keep the file authoritative.
	if raw, err := os.ReadFile(s.path); err == nil && len(raw) > 0 {
		var prev SessionLimits
		if jerr := json.Unmarshal(raw, &prev); jerr == nil {
			env.Limits = prev.Limits
		}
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
