//go:build !windows && !linux && !darwin && !freebsd && !netbsd && !openbsd && !dragonfly

package kuttilib

import "os"

// On platforms that kutti does not support, the lock is a no-op. Operations
// in one process are still serialized.
func trylockfile(_ *os.File) (bool, error) {
	return true, nil
}

func unlockfile(file *os.File) {}

func renamereplace(from string, to string) error {
	return os.Rename(from, to)
}
