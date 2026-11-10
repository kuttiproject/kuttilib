package kuttilib

import (
	"strings"
	"testing"
	"time"

	"github.com/kuttiproject/workspace"
)

func shortlockwaits(t *testing.T, timeout time.Duration) {
	t.Helper()

	if err := SetWorkspace(t.TempDir()); err != nil {
		t.Fatalf("workspace setting failed with: %v", err)
	}

	oldtimeout, oldpoll := lockWaitTimeout, lockPollInterval
	lockWaitTimeout, lockPollInterval = timeout, 10*time.Millisecond
	t.Cleanup(func() {
		lockWaitTimeout, lockPollInterval = oldtimeout, oldpoll
		workspace.Reset()
	})
}

func TestStateLockTimesOut(t *testing.T) {
	shortlockwaits(t, 200*time.Millisecond)

	// Another holder, as another process would be.
	release, err := acquirestatelock()
	if err != nil {
		t.Fatalf("taking the lock failed with: %v", err)
	}

	start := time.Now()
	_, err = beginmutation()
	if err == nil {
		t.Fatal("beginmutation should have timed out while the lock was held")
	}
	if !strings.Contains(err.Error(), "timed out") {
		t.Errorf("timeout error should say so. Got: %v", err)
	}
	if elapsed := time.Since(start); elapsed < 150*time.Millisecond {
		t.Errorf("gave up after %v, before the timeout", elapsed)
	}

	// A failed attempt must not leave the in-process mutex locked.
	release()
	done, err := beginmutation()
	if err != nil {
		t.Fatalf("beginmutation failed after the lock was released: %v", err)
	}
	done()
}

func TestStateLockWaitsForRelease(t *testing.T) {
	shortlockwaits(t, 10*time.Second)

	release, err := acquirestatelock()
	if err != nil {
		t.Fatalf("taking the lock failed with: %v", err)
	}

	go func() {
		time.Sleep(300 * time.Millisecond)
		release()
	}()

	start := time.Now()
	done, err := beginmutation()
	if err != nil {
		t.Fatalf("beginmutation failed with: %v", err)
	}
	defer done()

	if elapsed := time.Since(start); elapsed < 250*time.Millisecond {
		t.Errorf("did not wait for the other holder. Waited only %v", elapsed)
	}
}
