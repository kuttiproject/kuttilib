//go:build windows

package kuttilib

import (
	"errors"
	"os"
	"syscall"
	"time"
	"unsafe"
)

const (
	lockfileFailImmediately = 0x1
	lockfileExclusiveLock   = 0x2
	errorLockViolation      = syscall.Errno(33)
)

var (
	kernel32       = syscall.NewLazyDLL("kernel32.dll")
	procLockFileEx = kernel32.NewProc("LockFileEx")
	procUnlockFile = kernel32.NewProc("UnlockFileEx")
)

// trylockfile tries to take an exclusive lock without waiting.
// It returns false, with no error, if another holder has it.
func trylockfile(file *os.File) (bool, error) {
	var overlapped syscall.Overlapped
	r1, _, err := procLockFileEx.Call(
		file.Fd(),
		uintptr(lockfileExclusiveLock|lockfileFailImmediately),
		0,
		1,
		0,
		uintptr(unsafe.Pointer(&overlapped)),
	)
	if r1 != 0 {
		return true, nil
	}

	if errors.Is(err, errorLockViolation) {
		return false, nil
	}

	return false, err
}

func unlockfile(file *os.File) {
	var overlapped syscall.Overlapped
	procUnlockFile.Call(
		file.Fd(),
		0,
		1,
		0,
		uintptr(unsafe.Pointer(&overlapped)),
	)
}

// renamereplace replaces the destination with the source. On Windows,
// the replacement can fail briefly if another process has the destination
// open, so it is retried.
func renamereplace(from string, to string) error {
	var err error
	for attempt := 0; attempt < 50; attempt++ {
		err = os.Rename(from, to)
		if err == nil {
			return nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	return err
}
