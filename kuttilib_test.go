package kuttilib_test

import (
	"strings"
	"testing"

	"github.com/kuttiproject/drivercore"
	"github.com/kuttiproject/drivercore/drivercoretest/drivermock"
	"github.com/kuttiproject/kuttilib"
	"github.com/kuttiproject/workspace"
)

const (
	NEWCLUSTER1NAME = "zintakova"
	K8SVERSION1     = "1.23"
	DRIVER1         = "mock1"
	NEWNODE1NAME    = "node1"
	NEWNODE2NAME    = "node2"
	HOSTPORT1       = 10022
	HOSTPORT2       = 20022
)

func init() {
	mock1 := drivermock.New("mock1", "Mock Driver with NAT", true, true)
	if mock1 != nil {
		drivercore.RegisterDriver("mock1", mock1)
		mock1.UpdateRemoteImage(K8SVERSION1, false)
	}
}

func testworkspace(t *testing.T) {
	confdir, err := workspace.ConfigDir()
	if err != nil {
		t.Errorf("getting config dir failed with:%v", err)
	}
	t.Logf("Config dir is :%v", confdir)

	cachedir, err := workspace.CacheDir()
	if err != nil {
		t.Errorf("getting cache dir failed with:%v", err)
	}
	t.Logf("Cache dir is :%v", cachedir)
}

func TestSetWorkspace(t *testing.T) {
	err := kuttilib.SetWorkspace("./out")
	if err != nil {
		t.Fatalf("workspace setting failed with error:%v", err)
	}

	testworkspace(t)
}

func TestValidations(t *testing.T) {
	namevalid := kuttilib.ValidName("validname1")
	if !namevalid {
		t.Error("a valid name was returned as invalid")
	}

	namevalid = kuttilib.ValidName("invalid_name")
	if namevalid {
		t.Error("an invalid name was returned as valid")
	}

	portvalid := kuttilib.ValidPort(100)
	if !portvalid {
		t.Error("a valid port was returned as invalid")
	}

	portvalid = kuttilib.ValidPort(65535)
	if !portvalid {
		t.Error("an invalid port was returned as valid")
	}

	clustervalid := kuttilib.ValidateClusterName("newclust1")
	if clustervalid != nil {
		t.Error("a valid cluster name was returned as invalid")
	}

	clustervalid = kuttilib.ValidateClusterName("invalid_newclust1")
	if clustervalid == nil {
		t.Error("an invalid cluster name was returned as valid")
	}

}

func TestNameRules(t *testing.T) {
	valid := []string{
		"ab",
		"a1",
		"node1",
		"node-1",
		"k8s-worker-01",
		"validname1",
		"invalidname", // Longer than the old 10 character limit.
		strings.Repeat("a", kuttilib.MaxNameLength),
		"a" + strings.Repeat("-", kuttilib.MaxNameLength-2) + "z",
	}
	for _, name := range valid {
		if !kuttilib.ValidName(name) {
			t.Errorf("name %q should be valid, but was rejected", name)
		}
	}

	invalid := []string{
		"",
		"a", // Too short. Also looks like a Windows drive letter.
		"1abc",
		"-abc",
		"abc-",
		"Abc",
		"ab_cd",
		"ab cd",
		"ab.cd",
		"ab:cd",
		"ab\n",
		strings.Repeat("a", kuttilib.MaxNameLength+1),
	}
	for _, name := range invalid {
		if kuttilib.ValidName(name) {
			t.Errorf("name %q should be invalid, but was accepted", name)
		}
	}
}

// NamePattern and the length constants are separate declarations. They
// must agree.
func TestNameLimitsMatchPattern(t *testing.T) {
	if kuttilib.ValidName(strings.Repeat("a", kuttilib.MinNameLength-1)) {
		t.Errorf("a name of %d characters should be too short", kuttilib.MinNameLength-1)
	}
	if !kuttilib.ValidName(strings.Repeat("a", kuttilib.MinNameLength)) {
		t.Errorf("a name of %d characters should be valid", kuttilib.MinNameLength)
	}
	if !kuttilib.ValidName(strings.Repeat("a", kuttilib.MaxNameLength)) {
		t.Errorf("a name of %d characters should be valid", kuttilib.MaxNameLength)
	}
	if kuttilib.ValidName(strings.Repeat("a", kuttilib.MaxNameLength+1)) {
		t.Errorf("a name of %d characters should be too long", kuttilib.MaxNameLength+1)
	}
}

func TestDrivers(t *testing.T) {
	drivercount := len(kuttilib.DriverNames())
	if drivercount < 1 {
		t.Fatalf("no drivers found. Expected one")
	}

	mockdriver, ok := kuttilib.GetDriver(DRIVER1)
	if !ok {
		t.Fatalf("expected driver not found")
	}

	versioncount := len(mockdriver.VersionNames())
	if versioncount > 0 {
		t.Fatal("at least one k8s versions found. Expected none")
	}

	err := mockdriver.UpdateVersionList()
	if err != nil {
		t.Fatalf("UpdateVersionList failed with: %v", err)
	}

	versioncount = len(mockdriver.VersionNames())
	if versioncount < 1 {
		t.Fatal("no k8s versions found. Expected one")
	}

	k8sversion, err := mockdriver.GetVersion(K8SVERSION1)
	if err != nil {
		t.Fatalf("getting k8s version %v failed with: %v", K8SVERSION1, err)
	}

	if k8sversion.Status() != kuttilib.VersionStatusNotDownloaded {
		t.Fatalf("k8s version %v should have status NotDownloaded", K8SVERSION1)
	}
}

func TestClusters(t *testing.T) {
	testworkspace(t)

	clustercount := len(kuttilib.ClusterNames())
	if clustercount > 0 {
		t.Errorf("there should not be any clusters at this point, but found %v", clustercount)
	}

	err := kuttilib.NewEmptyCluster(NEWCLUSTER1NAME, K8SVERSION1, DRIVER1)
	if err == nil {
		t.Fatal("expected error in cluster creation. Did not happen")
	}

	mock1, _ := kuttilib.GetDriver(DRIVER1)
	desiredversion, _ := mock1.GetVersion(K8SVERSION1)

	err = desiredversion.Fetch()
	if err != nil {
		t.Fatalf("desired version fetch failed with: %v", err)
	}

	err = kuttilib.NewEmptyCluster(NEWCLUSTER1NAME, K8SVERSION1, DRIVER1)
	if err != nil {
		t.Fatalf("cluster creation failed with error: %v", err)
	}

	_, ok := kuttilib.GetCluster(NEWCLUSTER1NAME)
	if !ok {
		t.Fatalf("new cluster could not be retrieved")
	}

	err = kuttilib.NewEmptyCluster(NEWCLUSTER1NAME, K8SVERSION1, DRIVER1)
	if err == nil {
		t.Fatal("creation of second cluster with same name should have failed. Didn't")
	}

	if len(kuttilib.Clusters()) != 1 {
		t.Fatalf("new cluster cannot be seen in Clusters collection")
	}

	t.Run("TestNodes", testNodes)

	err = kuttilib.DeleteCluster(NEWCLUSTER1NAME, false)
	if err != nil {
		t.Fatalf("cluster delete failed with: %v", err)
	}
}

func testNodes(t *testing.T) {
	cluster, ok := kuttilib.GetCluster(NEWCLUSTER1NAME)
	if !ok {
		t.Fatalf("could not get new cluster")
	}

	node, err := cluster.NewUninitializedNode(NEWNODE1NAME)
	if err != nil {
		t.Fatalf("new node creation failed with: %v", err)
	}

	if node.Status() != kuttilib.NodeStatusStopped {
		t.Fatal("a new node should be in stopped state")
	}

	_, err = cluster.NewUninitializedNode(NEWNODE1NAME)
	if err == nil {
		t.Fatal("second node creation with same name should have failed. Didn't")
	}

	node2, err := cluster.NewUninitializedNode(NEWNODE2NAME)
	if err != nil {
		t.Fatalf("second new node creation failed with: %v", err)
	}

	err = node.ForwardSSHPort(HOSTPORT1)
	if err != nil {
		t.Fatalf("forwarding SSH port failed with: %v", err)
	}

	err = node.CheckHostPort(HOSTPORT2)
	if err != nil {
		t.Fatal("host port should have been occupied. Wasn't")
	}

	err = node.ForwardPort(HOSTPORT1, 22)
	if err == nil {
		t.Fatal("forwardport should have failed because host port occupied. Didn't")
	}

	err = node.ForwardPort(HOSTPORT2, 22)
	if err == nil {
		t.Fatal("forwardport should have failed because node port occupied. Didn't")
	}

	err = node.ForwardPort(HOSTPORT2, 80)
	if err != nil {
		t.Fatalf("Forwardport failed witj: %v", err)
	}

	if portcount := len(node.Ports()); portcount != 2 {
		t.Fatalf("forwarded ports show as %v instead of 2", portcount)
	}

	err = kuttilib.DeleteCluster(NEWCLUSTER1NAME, true)
	if err == nil {
		t.Fatal("cluster delete should have failed with node present. Didn't")
	}

	// Node start etc here
	err = node.Start()
	if err != nil {
		t.Fatalf("node start failed with: %v", err)
	}

	if nodestatus := node.Status(); nodestatus != kuttilib.NodeStatusRunning {
		t.Fatalf("node status is %v instead of running", nodestatus)
	}

	err = cluster.DeleteNode(NEWNODE1NAME, false)
	if err == nil {
		t.Fatal("node delete should have failed. Didn't")
	}

	err = node.Stop()
	if err != nil {
		t.Fatalf("node stop failed with: %v", err)
	}

	err = cluster.DeleteNode(NEWNODE1NAME, false)
	if err != nil {
		t.Fatalf("node delete failed with: %v", err)
	}

	err = node2.ForceStart()
	if err != nil {
		t.Fatalf("node force start failed with: %v", err)
	}

	err = cluster.DeleteNode(NEWNODE2NAME, true)
	if err != nil {
		t.Fatalf("node force delete failed with: %v", err)
	}
}

// Cluster 'a-b' with node 'c', and cluster 'a' with node 'b-c', would
// both map to the machine name 'a-b-c'.
func TestNodeMachineNameConflict(t *testing.T) {
	// The mock image was fetched by TestClusters, which runs earlier.
	if err := kuttilib.NewEmptyCluster("conf-a", K8SVERSION1, DRIVER1); err != nil {
		t.Fatalf("creating first cluster failed with: %v", err)
	}
	defer kuttilib.DeleteCluster("conf-a", true)

	if err := kuttilib.NewEmptyCluster("conf", K8SVERSION1, DRIVER1); err != nil {
		t.Fatalf("creating second cluster failed with: %v", err)
	}
	defer kuttilib.DeleteCluster("conf", true)

	clustera, _ := kuttilib.GetCluster("conf-a")
	clusterb, _ := kuttilib.GetCluster("conf")

	// Both nodes would be called conf-a-n1.
	if _, err := clustera.NewUninitializedNode("n1"); err != nil {
		t.Fatalf("creating first node failed with: %v", err)
	}
	defer clustera.DeleteNode("n1", true)

	if err := clusterb.ValidateNodeName("a-n1"); err == nil {
		t.Error("node 'a-n1' in cluster 'conf' should conflict with node 'n1' in cluster 'conf-a'")
	} else if !strings.Contains(err.Error(), "conflicts") || !strings.Contains(err.Error(), "conf-a-n1") {
		t.Errorf("conflict error should name the machine. Got: %v", err)
	}

	if _, err := clusterb.NewUninitializedNode("a-n1"); err == nil {
		t.Error("creating conflicting node should have failed. Didn't")
	}

	if len(clusterb.NodeNames()) != 0 {
		t.Errorf("a rejected node was recorded in the cluster: %v", clusterb.NodeNames())
	}

	// A non-conflicting name in the same cluster works.
	if err := clusterb.ValidateNodeName("a-n2"); err != nil {
		t.Errorf("non-conflicting name was rejected: %v", err)
	}

	// Once the first node is gone, the name is available.
	if err := clustera.DeleteNode("n1", true); err != nil {
		t.Fatalf("deleting first node failed with: %v", err)
	}
	if err := clusterb.ValidateNodeName("a-n1"); err != nil {
		t.Errorf("name should be available after the other node was deleted: %v", err)
	}
}
