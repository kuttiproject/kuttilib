// This file is named so that its tests run after those in kuttilib_test.go,
// which assume that the mock driver has not been used yet. Go runs tests
// in file name order.

package kuttilib_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kuttiproject/kuttilib"
	"github.com/kuttiproject/workspace"
)

const (
	helperEnvIndex = "KUTTILIB_TEST_HELPER_INDEX"
	helperEnvDir   = "KUTTILIB_TEST_HELPER_DIR"
	helperEnvMode  = "KUTTILIB_TEST_HELPER_MODE"

	helperProcesses = 4
	helperNodes     = 5
	sharedCluster   = "shared"
)

// preparemock makes the mock driver's image available in this process.
func preparemock(t testing.TB) {
	t.Helper()

	mockdriver, ok := kuttilib.GetDriver(DRIVER1)
	if !ok {
		t.Fatal("mock driver not found")
	}

	if err := mockdriver.UpdateVersionList(); err != nil {
		t.Fatalf("UpdateVersionList failed with: %v", err)
	}

	version, err := mockdriver.GetVersion(K8SVERSION1)
	if err != nil {
		t.Fatalf("GetVersion failed with: %v", err)
	}

	if err := version.Fetch(); err != nil {
		t.Fatalf("version fetch failed with: %v", err)
	}
}

func statefile(t testing.TB) string {
	t.Helper()

	confdir, err := workspace.ConfigDir()
	if err != nil {
		t.Fatalf("getting config dir failed with: %v", err)
	}

	return filepath.Join(confdir, "kuttilib-clusters.json")
}

// TestStateHelperProcess is not a test. It is the body of the processes
// that TestConcurrentProcesses starts. Without the environment variables,
// it does nothing.
func TestStateHelperProcess(t *testing.T) {
	indexstr := os.Getenv(helperEnvIndex)
	if indexstr == "" {
		t.Skip("helper process body. Not a test")
	}
	index, _ := strconv.Atoi(indexstr)

	if err := kuttilib.SetWorkspace(os.Getenv(helperEnvDir)); err != nil {
		t.Fatalf("helper %d: workspace setting failed with: %v", index, err)
	}
	preparemock(t)

	// Each process makes its own cluster...
	ownname := fmt.Sprintf("own%d", index)
	if err := kuttilib.NewEmptyCluster(ownname, K8SVERSION1, DRIVER1); err != nil {
		t.Fatalf("helper %d: creating cluster failed with: %v", index, err)
	}

	// ...and adds nodes, with forwarded ports, to a shared one.
	shared, ok := kuttilib.GetCluster(sharedCluster)
	if !ok {
		t.Fatalf("helper %d: shared cluster not found", index)
	}

	for j := 0; j < helperNodes; j++ {
		name := fmt.Sprintf("p%d-n%d", index, j)
		node, err := shared.NewUninitializedNode(name)
		if err != nil {
			t.Fatalf("helper %d: creating node %s failed with: %v", index, name, err)
		}

		if err := node.ForwardPort(30000+index*100+j, 22); err != nil {
			t.Fatalf("helper %d: forwarding port for %s failed with: %v", index, name, err)
		}
	}
}

func TestConcurrentProcesses(t *testing.T) {
	dir := t.TempDir()
	if err := kuttilib.SetWorkspace(dir); err != nil {
		t.Fatalf("workspace setting failed with: %v", err)
	}
	preparemock(t)

	if err := kuttilib.NewEmptyCluster(sharedCluster, K8SVERSION1, DRIVER1); err != nil {
		t.Fatalf("creating shared cluster failed with: %v", err)
	}

	path := statefile(t)

	// While the helpers run, read the state file continuously. Every
	// read must be a complete, valid document.
	stopreading := make(chan struct{})
	var readers sync.WaitGroup
	var readerr error
	var reads int
	readers.Add(1)
	go func() {
		defer readers.Done()
		for {
			select {
			case <-stopreading:
				return
			default:
			}

			data, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			reads++
			var parsed map[string]any
			if err := json.Unmarshal(data, &parsed); err != nil {
				readerr = fmt.Errorf("read a partial or invalid state file (%d bytes): %w", len(data), err)
				return
			}
		}
	}()

	type result struct {
		index  int
		output []byte
		err    error
	}
	results := make(chan result, helperProcesses)
	for i := 0; i < helperProcesses; i++ {
		go func(i int) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestStateHelperProcess$", "-test.v")
			cmd.Env = append(os.Environ(),
				helperEnvIndex+"="+strconv.Itoa(i),
				helperEnvDir+"="+dir,
			)
			out, err := cmd.CombinedOutput()
			results <- result{i, out, err}
		}(i)
	}

	for i := 0; i < helperProcesses; i++ {
		r := <-results
		if r.err != nil {
			t.Errorf("helper %d failed: %v\n%s", r.index, r.err, r.output)
		}
	}

	close(stopreading)
	readers.Wait()
	if readerr != nil {
		t.Error(readerr)
	}
	t.Logf("state file was read %d times while helpers ran", reads)

	// Reload from disk, as a new process would.
	if err := kuttilib.SetWorkspace(dir); err != nil {
		t.Fatalf("reloading workspace failed with: %v", err)
	}

	if got, want := len(kuttilib.ClusterNames()), helperProcesses+1; got != want {
		t.Errorf("found %d clusters, want %d: %v", got, want, kuttilib.ClusterNames())
	}

	shared, ok := kuttilib.GetCluster(sharedCluster)
	if !ok {
		t.Fatal("shared cluster is missing")
	}

	if got, want := len(shared.NodeNames()), helperProcesses*helperNodes; got != want {
		t.Errorf("shared cluster has %d nodes, want %d. Updates were lost", got, want)
	}

	for i := 0; i < helperProcesses; i++ {
		for j := 0; j < helperNodes; j++ {
			name := fmt.Sprintf("p%d-n%d", i, j)
			node, ok := shared.GetNode(name)
			if !ok {
				t.Errorf("node %s is missing", name)
				continue
			}

			if port := node.Ports()[22]; port != 30000+i*100+j {
				t.Errorf("node %s has port %d forwarded, want %d", name, port, 30000+i*100+j)
			}
		}
	}

	// No temporary files may be left behind.
	entries, _ := os.ReadDir(filepath.Dir(path))
	for _, entry := range entries {
		if strings.Contains(entry.Name(), ".tmp-") {
			t.Errorf("temporary file left behind: %s", entry.Name())
		}
	}
}

func TestCorruptStateFileIsNotOverwritten(t *testing.T) {
	dir := t.TempDir()
	if err := kuttilib.SetWorkspace(dir); err != nil {
		t.Fatalf("workspace setting failed with: %v", err)
	}
	preparemock(t)

	path := statefile(t)
	corrupt := []byte(`{"Clusters": {"precious": {"Name": "precious", `)
	if err := os.WriteFile(path, corrupt, 0o644); err != nil {
		t.Fatal(err)
	}

	if err := kuttilib.SetWorkspace(dir); err == nil {
		t.Error("loading a corrupt state file should have returned an error")
	}
	if kuttilib.ConfigError() == nil {
		t.Error("ConfigError should report the corrupt state file")
	}

	if err := kuttilib.NewEmptyCluster("newone", K8SVERSION1, DRIVER1); err == nil {
		t.Error("changing state with a corrupt state file should have failed")
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(corrupt) {
		t.Errorf("corrupt state file was modified. Now: %s", after)
	}

	// Once the file is fixed, the next operation recovers without a restart.
	if err := os.WriteFile(path, []byte(`{"Clusters":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := kuttilib.NewEmptyCluster("newone", K8SVERSION1, DRIVER1); err != nil {
		t.Fatalf("operation after fixing the file failed with: %v", err)
	}
	if kuttilib.ConfigError() != nil {
		t.Errorf("ConfigError should be clear after recovery. Got: %v", kuttilib.ConfigError())
	}
}

// Objects obtained before another process changes state must stay usable,
// and must see that change. Objects that the other process deleted must be
// refused.
func TestStateRefreshKeepsPointers(t *testing.T) {
	dir := t.TempDir()
	if err := kuttilib.SetWorkspace(dir); err != nil {
		t.Fatalf("workspace setting failed with: %v", err)
	}
	preparemock(t)

	for _, name := range []string{"keep", "gone"} {
		if err := kuttilib.NewEmptyCluster(name, K8SVERSION1, DRIVER1); err != nil {
			t.Fatalf("creating cluster %s failed with: %v", name, err)
		}
	}

	keep, _ := kuttilib.GetCluster("keep")
	gone, _ := kuttilib.GetCluster("gone")
	first, err := keep.NewUninitializedNode("first")
	if err != nil {
		t.Fatalf("creating node failed with: %v", err)
	}

	// Act as another process: rewrite the state file with a new node in
	// 'keep', and without cluster 'gone'.
	path := statefile(t)
	data, _ := os.ReadFile(path)
	var state map[string]map[string]map[string]any
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	delete(state["Clusters"], "gone")
	nodes := state["Clusters"]["keep"]["Nodes"].(map[string]any)
	nodes["external"] = map[string]any{
		"ClusterName": "keep",
		"Name":        "external",
		"CreatedAt":   time.Now().UTC().Format(time.RFC3339),
		"Type":        "Unmanaged",
		"Ports":       map[string]int{},
	}
	data, _ = json.Marshal(state)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}

	// A change through the old pointer refreshes state first.
	if _, err := keep.NewUninitializedNode("second"); err != nil {
		t.Fatalf("creating node through an existing cluster pointer failed with: %v", err)
	}

	if again, _ := kuttilib.GetCluster("keep"); again != keep {
		t.Error("the Cluster object was replaced instead of updated in place")
	}
	if got, _ := keep.GetNode("first"); got != first {
		t.Error("the Node object was replaced instead of updated in place")
	}
	if _, ok := keep.GetNode("external"); !ok {
		t.Error("a node added by another process was not picked up")
	}

	// The other process's change must have been kept in the file.
	if err := kuttilib.SetWorkspace(dir); err != nil {
		t.Fatal(err)
	}
	reloaded, _ := kuttilib.GetCluster("keep")
	if got := len(reloaded.NodeNames()); got != 3 {
		t.Errorf("reloaded cluster has %d nodes, want 3: %v", got, reloaded.NodeNames())
	}

	// Operations through an object that was deleted elsewhere fail.
	if _, err := gone.NewUninitializedNode("late"); err == nil {
		t.Error("creating a node in a cluster deleted by another process should have failed")
	}
	if _, ok := kuttilib.GetCluster("gone"); ok {
		t.Error("cluster deleted by another process is still present")
	}
}
