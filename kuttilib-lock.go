package kuttilib

import (
	"path/filepath"
	"time"

	"github.com/kuttiproject/kuttilog"
	"github.com/kuttiproject/workspace"
)

const lockFileName = "kuttilib-clusters.lock"

var (
	// lockWaitTimeout is how long an operation waits for another
	// operation, in this or another process, to release the state lock.
	lockWaitTimeout = 30 * time.Minute
)

// acquirestatelock takes an exclusive lock on the lock file in the config
// directory, waiting for it if necessary. The lock is released by the
// returned function, or by the operating system if the process ends.
//
// The lock is advisory, and only protects against processes that use this
// package version or later.
func acquirestatelock() (func(), error) {
	configdir, err := workspace.ConfigDir()
	if err != nil {
		return nil, err
	}

	path := filepath.Join(configdir, lockFileName)
	return workspace.LockFile(path, lockWaitTimeout, func() {
		kuttilog.Println(kuttilog.Info, "Waiting for another kutti operation to finish...")
	})
}
