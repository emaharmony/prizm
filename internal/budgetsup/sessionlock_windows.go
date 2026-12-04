//go:build windows

package budgetsup

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

// ErrLedgerLocked reports a single-writer violation: another live process
// already owns the tranche ledger. Admission must not silently open a second
// independent accounting stream over the same file.
var ErrLedgerLocked = errors.New("budgetsup: ledger already owned by another process")

var (
	kernel32         = syscall.NewLazyDLL("kernel32.dll")
	procLockFileEx   = kernel32.NewProc("LockFileEx")
	procUnlockFileEx = kernel32.NewProc("UnlockFileEx")
)

const (
	lockfileExclusiveLock   = 0x2
	lockfileFailImmediately = 0x10
)

// acquireLedgerLock takes an exclusive non-blocking LockFileEx on <path>.lock.
// Semantics match the POSIX variant: one owner per ledger; the kernel
// releases the lock on process exit.
func acquireLedgerLock(path string) (*os.File, error) {
	lockPath := path + ".lock"
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("budgetsup: open lock file: %w", err)
	}
	var ol syscall.Overlapped
	r1, _, e := procLockFileEx.Call(uintptr(f.Fd()), lockfileFailImmediately|lockfileExclusiveLock, 0, 1, 0, uintptr(unsafe.Pointer(&ol)))
	if r1 == 0 {
		f.Close()
		// ERROR_LOCK_VIOLATION (33) / ERROR_SHARING_VIOLATION (32)
		if e == syscall.Errno(33) || e == syscall.Errno(32) {
			return nil, ErrLedgerLocked
		}
		return nil, fmt.Errorf("budgetsup: lock %s: %w", lockPath, e)
	}
	return f, nil
}

func releaseLedgerLock(f *os.File) error {
	if f == nil {
		return nil
	}
	var ol syscall.Overlapped
	procUnlockFileEx.Call(uintptr(f.Fd()), 0, 1, 0, uintptr(unsafe.Pointer(&ol)))
	return f.Close()
}
