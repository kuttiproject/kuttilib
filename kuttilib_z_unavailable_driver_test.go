// The tests in this file use a state file that names a driver that is not
// registered, as happens when state created on another platform, or with
// another build of kutti, is read. They set their own workspaces, so they
// do not depend on the order of the other test files.

package kuttilib_test

import (
	"os"
	"strings"
	"testing"

	"github.com/kuttiproject/kuttilib"
)

const (
	missingDriver  = "nosuchdriver"
	missingCluster = "orphancl"
	missingNode    = "orphannode"
	emptyCluster   = "emptycl"
)

// writemissingdriverstate makes a workspace in a new temporary directory,
// whose state file has a cluster with one node, and an empty cluster, both
// of which use a driver that is not registered. It loads that state.
func writemissingdriverstate(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	if err := kuttilib.SetWorkspace(dir); err != nil {
		t.Fatalf("workspace setting failed with: %v", err)
	}

	state := `{"Clusters": {
	"` + missingCluster + `": {
		"Name": "` + missingCluster + `",
		"DriverName": "` + missingDriver + `",
		"K8sVersion": "1.23",
		"CreatedAt": "2026-01-02T03:04:05Z",
		"Type": "Unmanaged",
		"Nodes": {
			"` + missingNode + `": {
				"ClusterName": "` + missingCluster + `",
				"Name": "` + missingNode + `",
				"CreatedAt": "2026-01-02T03:04:05Z",
				"Type": "Unmanaged",
				"Ports": {"22": 10022}
			}
		}
	},
	"` + emptyCluster + `": {
		"Name": "` + emptyCluster + `",
		"DriverName": "` + missingDriver + `",
		"K8sVersion": "1.23",
		"CreatedAt": "2026-01-02T03:04:05Z",
		"Type": "Unmanaged",
		"Nodes": {}
	}
}}`
	if err := os.WriteFile(statefile(t), []byte(state), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := kuttilib.SetWorkspace(dir); err != nil {
		t.Fatalf("loading the state failed with: %v", err)
	}

	return dir
}

// nopanic runs f, and fails the test, instead of crashing it, if f panics.
func nopanic(t *testing.T, what string, f func()) {
	t.Helper()

	defer func() {
		if r := recover(); r != nil {
			t.Errorf("%s panicked: %v", what, r)
		}
	}()

	f()
}

func wantdrivererror(t *testing.T, what string, err error) {
	t.Helper()

	if err == nil {
		t.Errorf("%s should have returned an error", what)
		return
	}

	if !strings.Contains(err.Error(), missingDriver) {
		t.Errorf("%s returned an error that does not name the driver: %v", what, err)
	}
}

func TestUnavailableDriverNodeOperations(t *testing.T) {
	writemissingdriverstate(t)

	cluster, ok := kuttilib.GetCluster(missingCluster)
	if !ok {
		t.Fatal("cluster not loaded")
	}

	if cluster.DriverName() != missingDriver {
		t.Errorf("DriverName is %q, want %q", cluster.DriverName(), missingDriver)
	}
	if cluster.Driver() != nil {
		t.Error("Driver should be nil for a driver that is not registered")
	}

	node, ok := cluster.GetNode(missingNode)
	if !ok {
		t.Fatal("node not loaded")
	}

	nopanic(t, "Node.Status", func() {
		if got := node.Status(); got != kuttilib.NodeStatusError {
			t.Errorf("Status is %q, want %q", got, kuttilib.NodeStatusError)
		}
	})

	nopanic(t, "Node.IPAddress", func() {
		if got := node.IPAddress(); got != "" {
			t.Errorf("IPAddress is %q, want empty", got)
		}
	})

	nopanic(t, "Node.SSHAddress", func() {
		if got := node.SSHAddress(); got != "" {
			t.Errorf("SSHAddress is %q, want empty", got)
		}
	})

	operations := map[string]func() error{
		"Start":      node.Start,
		"ForceStart": node.ForceStart,
		"Stop":       node.Stop,
		"ForceStop":  node.ForceStop,
		"ForwardPort": func() error {
			return node.ForwardPort(10023, 80)
		},
		"UnforwardPort": func() error {
			return node.UnforwardPort(80)
		},
	}
	for name, operation := range operations {
		operation := operation
		nopanic(t, "Node."+name, func() {
			wantdrivererror(t, "Node."+name, operation())
		})
	}

	nopanic(t, "Node.Cluster", func() {
		if node.Cluster() != cluster {
			t.Error("Cluster returned a different cluster")
		}
	})
}

func TestUnavailableDriverClusterOperations(t *testing.T) {
	writemissingdriverstate(t)

	cluster, _ := kuttilib.GetCluster(missingCluster)

	nopanic(t, "Cluster.NewUninitializedNode", func() {
		_, err := cluster.NewUninitializedNode("newnode")
		wantdrivererror(t, "NewUninitializedNode", err)
	})

	nopanic(t, "Cluster.ValidateNodeName", func() {
		wantdrivererror(t, "ValidateNodeName", cluster.ValidateNodeName("newnode"))
	})

	// DeleteNode and DeleteNode with force are covered by the tests of
	// DeleteNode on nodes whose machine cannot be reached.

	// The empty cluster cannot be deleted without force, as without the
	// driver it is not known whether a network has to be deleted.
	nopanic(t, "DeleteCluster", func() {
		wantdrivererror(t, "DeleteCluster", kuttilib.DeleteCluster(emptyCluster, false))
	})
	if _, ok := kuttilib.GetCluster(emptyCluster); !ok {
		t.Fatal("cluster was deleted without force, though its driver is missing")
	}

	// Force removes the record.
	nopanic(t, "DeleteCluster with force", func() {
		if err := kuttilib.DeleteCluster(emptyCluster, true); err != nil {
			t.Errorf("DeleteCluster with force failed with: %v", err)
		}
	})
	if _, ok := kuttilib.GetCluster(emptyCluster); ok {
		t.Error("cluster was not deleted by DeleteCluster with force")
	}
}

// A Node obtained before another process deleted its cluster must be
// refused, not crash.
func TestDetachedNodeOperations(t *testing.T) {
	dir := writemissingdriverstate(t)

	cluster, _ := kuttilib.GetCluster(missingCluster)
	node, ok := cluster.GetNode(missingNode)
	if !ok {
		t.Fatal("node not loaded")
	}

	// Act as another process: delete the cluster from the state file. The
	// next operation that changes state brings this process in line.
	state := `{"Clusters": {}}`
	if err := os.WriteFile(statefile(t), []byte(state), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := kuttilib.DeleteCluster("nosuchcluster", false); err == nil {
		t.Fatal("deleting a cluster that does not exist should have failed")
	}
	if _, ok := kuttilib.GetCluster(missingCluster); ok {
		t.Fatalf("cluster is still present after another process deleted it (workspace %s)", dir)
	}

	nopanic(t, "detached Node.Status", func() {
		if got := node.Status(); got != kuttilib.NodeStatusError {
			t.Errorf("Status is %q, want %q", got, kuttilib.NodeStatusError)
		}
	})

	nopanic(t, "detached Node.SSHAddress", func() {
		if got := node.SSHAddress(); got != "" {
			t.Errorf("SSHAddress is %q, want empty", got)
		}
	})

	nopanic(t, "detached Node.CheckHostPort", func() {
		if err := node.CheckHostPort(10022); err == nil {
			t.Error("CheckHostPort on a detached node should have returned an error")
		}
	})

	nopanic(t, "detached Node.Start", func() {
		if err := node.Start(); err == nil {
			t.Error("Start on a detached node should have returned an error")
		}
	})
}
