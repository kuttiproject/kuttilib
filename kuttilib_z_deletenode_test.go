// The tests in this file cover DeleteNode, and DeleteCluster, when the
// driver cannot delete a machine, or when the machine cannot be reached.
// They set their own workspaces, so they do not depend on the order of the
// other test files.

package kuttilib_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/kuttiproject/drivercore"
	"github.com/kuttiproject/drivercore/drivercoretest/drivermock"
	"github.com/kuttiproject/kuttilib"
	"github.com/kuttiproject/kuttilog"
)

const flakyDriverName = "flaky1"

var errRefused = errors.New("deletion refused by the test")

// flakydriver is a mock driver whose machines can be hidden from
// GetMachine, so that nodes have status Error although their machines
// exist, or can report status Unknown, and whose DeleteMachine can be made
// to fail.
type flakydriver struct {
	*drivermock.Driver

	hidden      bool
	unknown     bool
	deletefails bool
	deletecalls []string
}

// unknownmachine reports status Unknown.
type unknownmachine struct {
	drivercore.Machine
}

func (unknownmachine) Status() drivercore.MachineStatus {
	return drivercore.MachineStatusUnknown
}

var flaky = &flakydriver{
	Driver: drivermock.New(flakyDriverName, "Mock driver with failures", true, true),
}

func init() {
	drivercore.RegisterDriver(flakyDriverName, flaky)
}

func (f *flakydriver) GetMachine(machinename string, clustername string) (drivercore.Machine, error) {
	if f.hidden {
		return nil, errors.New("machine hidden by the test")
	}

	machine, err := f.Driver.GetMachine(machinename, clustername)
	if err == nil && f.unknown {
		return unknownmachine{machine}, nil
	}

	return machine, err
}

func (f *flakydriver) DeleteMachine(machinename string, clustername string) error {
	f.deletecalls = append(f.deletecalls, clustername+"/"+machinename)
	if f.deletefails {
		return errRefused
	}

	return f.Driver.DeleteMachine(machinename, clustername)
}

// machineexists asks the underlying mock, bypassing the test switches.
func (f *flakydriver) machineexists(machinename string, clustername string) bool {
	_, err := f.Driver.GetMachine(machinename, clustername)
	return err == nil
}

// logcapture collects what is logged, at any level.
type logcapture struct {
	mu    sync.Mutex
	lines []string
}

func (l *logcapture) MaxLevel() int                { return kuttilog.Debug }
func (l *logcapture) LevelPrefix(level int) string { return "" }
func (l *logcapture) Print(v ...interface{})       { l.add(fmt.Sprint(v...)) }
func (l *logcapture) Println(v ...interface{})     { l.add(fmt.Sprintln(v...)) }
func (l *logcapture) Printf(format string, v ...interface{}) {
	l.add(fmt.Sprintf(format, v...))
}

func (l *logcapture) add(line string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, line)
}

func (l *logcapture) text() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.lines, "\n")
}

func capturelog(t *testing.T) *logcapture {
	t.Helper()

	capture := &logcapture{}
	kuttilog.SetLogger(capture)
	t.Cleanup(kuttilog.ResetLogger)
	return capture
}

// flakystate makes a workspace in a new temporary directory, whose state
// has one cluster, called clustername, on the flaky driver, and one node
// called nodename. The node's machine exists in the mock, and is stopped.
// The switches of the driver are reset.
func flakystate(t *testing.T, clustername string, nodename string) (*kuttilib.Cluster, *kuttilib.Node) {
	t.Helper()

	flaky.hidden = false
	flaky.unknown = false
	flaky.deletefails = false
	flaky.deletecalls = nil

	dir := t.TempDir()
	if err := kuttilib.SetWorkspace(dir); err != nil {
		t.Fatalf("workspace setting failed with: %v", err)
	}

	if _, err := flaky.NewMachine(nodename, clustername, "1.23"); err != nil {
		t.Fatalf("creating the machine failed with: %v", err)
	}
	t.Cleanup(func() { _ = flaky.Driver.DeleteMachine(nodename, clustername) })

	state := map[string]any{"Clusters": map[string]any{
		clustername: map[string]any{
			"Name":       clustername,
			"DriverName": flakyDriverName,
			"K8sVersion": "1.23",
			"CreatedAt":  "2026-01-02T03:04:05Z",
			"Type":       "Unmanaged",
			"Nodes": map[string]any{
				nodename: map[string]any{
					"ClusterName": clustername,
					"Name":        nodename,
					"CreatedAt":   "2026-01-02T03:04:05Z",
					"Type":        "Unmanaged",
					"Ports":       map[string]int{},
				},
			},
		},
	}}
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statefile(t), data, 0o644); err != nil {
		t.Fatal(err)
	}

	if err := kuttilib.SetWorkspace(dir); err != nil {
		t.Fatalf("loading the state failed with: %v", err)
	}

	cluster, ok := kuttilib.GetCluster(clustername)
	if !ok {
		t.Fatal("cluster not loaded")
	}
	node, ok := cluster.GetNode(nodename)
	if !ok {
		t.Fatal("node not loaded")
	}

	return cluster, node
}

// recordkept reports whether the node record is in the in-memory state and
// in the state file.
func recordkept(t *testing.T, clustername string, nodename string) (inmemory bool, infile bool) {
	t.Helper()

	cluster, ok := kuttilib.GetCluster(clustername)
	if ok {
		_, inmemory = cluster.GetNode(nodename)
	}

	data, err := os.ReadFile(statefile(t))
	if err != nil {
		t.Fatal(err)
	}
	var state struct {
		Clusters map[string]struct {
			Nodes map[string]json.RawMessage
		}
	}
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	_, infile = state.Clusters[clustername].Nodes[nodename]

	return inmemory, infile
}

func wantkept(t *testing.T, clustername string, nodename string, want bool) {
	t.Helper()

	inmemory, infile := recordkept(t, clustername, nodename)
	if inmemory != want || infile != want {
		t.Errorf("record of node %s kept: in memory %v, in file %v. Want both %v", nodename, inmemory, infile, want)
	}
}

// A node whose machine cannot be reached is not removed without asking the
// driver. If the driver deletes the machine, the record goes.
func TestDeleteNodeUnreachableMachineIsDeletedByDriver(t *testing.T) {
	_, node := flakystate(t, "delcl1", "ghost")
	cluster := node.Cluster()

	flaky.hidden = true
	if got := node.Status(); got != kuttilib.NodeStatusError {
		t.Fatalf("Status is %q, want %q", got, kuttilib.NodeStatusError)
	}

	if err := cluster.DeleteNode("ghost", false); err != nil {
		t.Fatalf("DeleteNode failed with: %v", err)
	}

	if len(flaky.deletecalls) != 1 {
		t.Errorf("the driver was asked to delete %d machines (%v), want 1", len(flaky.deletecalls), flaky.deletecalls)
	}
	if flaky.machineexists("ghost", "delcl1") {
		t.Error("the machine still exists. The driver was not asked to delete it")
	}
	wantkept(t, "delcl1", "ghost", false)
}

// If the driver cannot delete the machine, the record stays, and the error
// says how to remove it. The machine may have vanished, so with force, the
// record goes, with a warning.
func TestDeleteNodeUnreachableMachineDriverFails(t *testing.T) {
	cluster, node := flakystate(t, "delcl2", "vanished")

	// The machine does not exist any more.
	if err := flaky.Driver.DeleteMachine("vanished", "delcl2"); err != nil {
		t.Fatal(err)
	}
	if got := node.Status(); got != kuttilib.NodeStatusError {
		t.Fatalf("Status is %q, want %q", got, kuttilib.NodeStatusError)
	}

	err := cluster.DeleteNode("vanished", false)
	if err == nil {
		t.Fatal("DeleteNode without force should have failed")
	}
	for _, want := range []string{"could not be deleted", "force", "machine not found"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error does not mention %q: %v", want, err)
		}
	}
	wantkept(t, "delcl2", "vanished", true)

	log := capturelog(t)
	if err := cluster.DeleteNode("vanished", true); err != nil {
		t.Fatalf("DeleteNode with force failed with: %v", err)
	}
	wantkept(t, "delcl2", "vanished", false)

	if !strings.Contains(log.text(), "Warning") || !strings.Contains(log.text(), "machine not found") {
		t.Errorf("DeleteNode with force did not warn about the machine. Log:\n%s", log.text())
	}
}

// The same rule holds for a node that is not in an error state: a refusal
// by the driver keeps the record, and force removes it with a warning.
func TestDeleteNodeForceWarnsWhenDriverFails(t *testing.T) {
	cluster, _ := flakystate(t, "delcl3", "stubborn")

	flaky.deletefails = true

	err := cluster.DeleteNode("stubborn", false)
	if err == nil {
		t.Fatal("DeleteNode without force should have failed")
	}
	if !errors.Is(err, errRefused) {
		t.Errorf("error does not wrap the driver's error: %v", err)
	}
	if !strings.Contains(err.Error(), "force") {
		t.Errorf("error does not carry the hint: %v", err)
	}
	wantkept(t, "delcl3", "stubborn", true)

	log := capturelog(t)
	if err := cluster.DeleteNode("stubborn", true); err != nil {
		t.Fatalf("DeleteNode with force failed with: %v", err)
	}
	wantkept(t, "delcl3", "stubborn", false)
	if !flaky.machineexists("stubborn", "delcl3") {
		t.Error("the mock machine was deleted, though the driver refused")
	}

	if !strings.Contains(log.text(), "Warning") || !strings.Contains(log.text(), "deletion refused by the test") {
		t.Errorf("DeleteNode with force did not warn about the driver's error. Log:\n%s", log.text())
	}
}

// A node whose status is Unknown is treated like one with status Error:
// the driver deletes the machine, and there are no ports to unmap.
func TestDeleteNodeUnknownStatus(t *testing.T) {
	cluster, node := flakystate(t, "delcl5", "murky")

	flaky.unknown = true
	if got := node.Status(); got != kuttilib.NodeStatusUnknown {
		t.Fatalf("Status is %q, want %q", got, kuttilib.NodeStatusUnknown)
	}

	flaky.deletefails = true
	if err := cluster.DeleteNode("murky", false); !errors.Is(err, errRefused) {
		t.Errorf("DeleteNode without force returned %v, want the driver's error", err)
	}
	wantkept(t, "delcl5", "murky", true)

	flaky.deletefails = false
	log := capturelog(t)
	if err := cluster.DeleteNode("murky", false); err != nil {
		t.Fatalf("DeleteNode failed with: %v", err)
	}
	wantkept(t, "delcl5", "murky", false)
	if flaky.machineexists("murky", "delcl5") {
		t.Error("the machine still exists")
	}
	if strings.Contains(log.text(), "Unmapping ports") {
		t.Errorf("ports were unmapped for a node whose status is unknown. Log:\n%s", log.text())
	}
}

// A normal delete still works, and does not warn.
func TestDeleteNodeStoppedNode(t *testing.T) {
	cluster, _ := flakystate(t, "delcl4", "plain")

	log := capturelog(t)
	if err := cluster.DeleteNode("plain", false); err != nil {
		t.Fatalf("DeleteNode failed with: %v", err)
	}
	wantkept(t, "delcl4", "plain", false)
	if flaky.machineexists("plain", "delcl4") {
		t.Error("the machine still exists")
	}
	if strings.Contains(log.text(), "Warning") {
		t.Errorf("DeleteNode warned though nothing failed. Log:\n%s", log.text())
	}
}

// A node of a cluster whose driver is not available cannot be deleted
// without force, as nobody can ask the driver. Force removes the record.
func TestDeleteNodeUnavailableDriver(t *testing.T) {
	writemissingdriverstate(t)
	cluster, _ := kuttilib.GetCluster(missingCluster)

	nopanic(t, "DeleteNode", func() {
		err := cluster.DeleteNode(missingNode, false)
		wantdrivererror(t, "DeleteNode", err)
		if err != nil && !strings.Contains(err.Error(), "force") {
			t.Errorf("error does not mention force: %v", err)
		}
	})
	wantkept(t, missingCluster, missingNode, true)

	log := capturelog(t)
	nopanic(t, "DeleteNode with force", func() {
		if err := cluster.DeleteNode(missingNode, true); err != nil {
			t.Errorf("DeleteNode with force failed with: %v", err)
		}
	})
	wantkept(t, missingCluster, missingNode, false)

	if !strings.Contains(log.text(), "Warning") || !strings.Contains(log.text(), missingDriver) {
		t.Errorf("DeleteNode with force did not warn about the driver. Log:\n%s", log.text())
	}
}

// DeleteCluster on an empty cluster with a missing driver warns when it is
// forced.
func TestDeleteClusterUnavailableDriverWarns(t *testing.T) {
	writemissingdriverstate(t)

	log := capturelog(t)
	if err := kuttilib.DeleteCluster(emptyCluster, true); err != nil {
		t.Fatalf("DeleteCluster with force failed with: %v", err)
	}

	if !strings.Contains(log.text(), "Warning") || !strings.Contains(log.text(), missingDriver) {
		t.Errorf("DeleteCluster with force did not warn about the driver. Log:\n%s", log.text())
	}
}
