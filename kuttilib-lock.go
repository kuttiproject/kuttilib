package kuttilib

import (
	"fmt"
	"os"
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

	// lockPollInterval is how often a waiting operation retries.
	lockPollInterval = 100 * time.Millisecond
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
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o666)
	if err != nil {
		return nil, fmt.Errorf("could not open lock file '%s': %w", path, err)
	}

	start := time.Now()
	announced := false
	for {
		locked, err := trylockfile(file)
		if err != nil {
			file.Close()
			return nil, fmt.Errorf("could not lock '%s': %w", path, err)
		}

		if locked {
			break
		}

		if time.Since(start) > lockWaitTimeout {
			file.Close()
			return nil, fmt.Errorf(
				"timed out waiting for another kutti operation to finish (lock file '%s')",
				path,
			)
		}

		if !announced {
			announced = true
			kuttilog.Println(kuttilog.Info, "Waiting for another kutti operation to finish...")
		}

		time.Sleep(lockPollInterval)
	}

	return func() {
		unlockfile(file)
		file.Close()
	}, nil
}
