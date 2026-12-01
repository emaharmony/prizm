//go:build !windows

package budgetsup

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

// ErrLedgerLocked reports a single-writer violation: another live process
// already owns the tranche ledger. Admission must not silently open a second
// independent accounting stream over the same file.
var ErrLedgerLocked = errors.New("budgetsup: ledger already owned by another process")

// acquireLedgerLock takes an exclusive non-blocking advisory flock on
// <path>.lock. The lock is held for the life of the Session and released by
// releaseLedgerLock (or process exit, which the kernel cleans up). One owner
// per ledger unless cross-process locking is properly tested — this IS that
// implementation and it is tested.
func acquireLedgerLock(path string) (*os.File, error) {
	lockPath := path + ".lock"
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("budgetsup: open lock file: %w", err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrLedgerLocked
		}
		return nil, fmt.Errorf("budgetsup: lock %s: %w", lockPath, err)
	}
	return f, nil
}

func releaseLedgerLock(f *os.File) error {
	if f == nil {
		return nil
	}
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return f.Close()
}
