package kuttilib

import (
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/kuttiproject/kuttilog"

	"github.com/kuttiproject/drivercore"
)

// clusterdata is a data-only representation of the Cluster type,
// used for serialization and output.
type clusterdata struct {
	Name       string
	DriverName string
	K8sVersion string
	CreatedAt  time.Time
	Type       string
	Nodes      map[string]*Node
}

// Cluster represents a Kubernetes cluster, consisting of Nodes.
//
// Each Cluster is associated with a Driver, which will handle
// the actual creation of networks and hosts on the underlying
// platform.
//
// Each cluster is also associated with a Version, which
// represents the version of Kubernetes this cluster will run.
// A Driver will use the Version to identify an Image, from
// which the Nodes in the cluster will be created.
//
// The Driver and Version are selected while creating the
//
//	cluster, and cannot be changed later.
type Cluster struct {
	name        string
	driverName  string
	driver      drivercore.Driver
	k8sVersion  string
	createdAt   time.Time
	network     drivercore.Network
	nodes       map[string]*Node
	clustertype string
	status      string
}

// Name returns the name of the cluster.
func (c *Cluster) Name() string {
	return c.name
}

// DriverName returns the name of the Driver
// associated with this cluster.
func (c *Cluster) DriverName() string {
	return c.driverName
}

// Driver returns the Driver associated with
// this cluster, or nil if the driver is not available. This
// happens, for example, if the cluster was created on another
// platform, or with another build of kutti. DriverName still
// reports the name of the missing driver.
func (c *Cluster) Driver() *Driver {
	result, _ := GetDriver(c.driverName)
	return result
}

// K8sVersion returns the Kubernetes version
// associated with this cluster.
func (c *Cluster) K8sVersion() string {
	return c.k8sVersion
}

// CreatedAt returns the time this cluster was created.
func (c *Cluster) CreatedAt() time.Time {
	return c.createdAt
}

// Type returns the type of this cluster.
func (c *Cluster) Type() string {
	return c.clustertype
}

// ValidateNodeName checks for the validity of a node name.
// It uses ValidName to check name validity, and also checks if a node name
// already exists in the cluster. Finally, it checks that the machine name
// the driver would derive for the node does not clash with that of a node
// in any other cluster using the same driver.
func (c *Cluster) ValidateNodeName(name string) error {
	if !ValidName(name) {
		return errInvalidName
	}

	// Check if name exists
	_, ok := c.nodes[name]
	if ok {
		return errNodeExists
	}

	return c.checkMachineNameConflict(name)
}

// checkMachineNameConflict returns an error if the driver-qualified machine
// name for a new node called nodename in this cluster would be the same as
// that of an existing node in any cluster that uses the same driver.
//
// Drivers derive machine names from the cluster and node names with a
// separator that is also valid inside names, so, for example, node 'c' in
// cluster 'a-b' and node 'b-c' in cluster 'a' would both be called 'a-b-c'.
func (c *Cluster) checkMachineNameConflict(nodename string) error {
	err := c.ensuredriver()
	if err != nil {
		return err
	}

	qualifiedname := c.driver.QualifiedMachineName(nodename, c.name)

	for _, other := range config.Clusters {
		if other.driverName != c.driverName {
			continue
		}

		for othernodename := range other.nodes {
			if c.driver.QualifiedMachineName(othernodename, other.name) != qualifiedname {
				continue
			}

			return fmt.Errorf(
				"%w: machine name '%s' is already used by node '%s' in cluster '%s'",
				errNodeNameConflict,
				qualifiedname,
				othernodename,
				other.name,
			)
		}
	}

	return nil
}

// NodeNames returns the names of all nodes
// in the cluster. The order is not predictable.
func (c *Cluster) NodeNames() []string {
	result := make([]string, len(c.nodes))
	i := 0
	for nodename := range c.nodes {
		result[i] = nodename
		i++
	}
	return result
}

// Nodes returns all the Nodes in the cluster, in reverse
// order of creation time.
func (c *Cluster) Nodes() []*Node {
	result := make([]*Node, len(c.nodes))
	i := 0
	for _, node := range c.nodes {
		result[i] = node
		i++
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].createdAt.After(result[j].createdAt)
	})
	return result
}

// ForEachNode iterates over Nodes in the cluster.
//
// On each iteration, the callback function f is
// invoked with the Node as a parameter. If the
// function returns true, iteration stops. The order
// of iteration is not specified.
func (c *Cluster) ForEachNode(f func(*Node) bool) {
	for _, node := range c.nodes {
		if cancel := f(node); cancel {
			break
		}
	}
}

// GetNode returns the node with the specified name, or nil.
func (c *Cluster) GetNode(nodename string) (*Node, bool) {
	result, ok := c.nodes[nodename]
	return result, ok
}

// DeleteNode deletes a node completely. By default, a node is not deleted
// if it is running. The force parameter causes the node to be stopped and
// deleted. In some rare cases for some drivers, manual cleanup may be
// needed after a forced delete.
//
// The node's machine is always deleted through the driver first, also if
// the status of the node is Unknown or Error. If the driver cannot delete
// the machine, for example because the machine does not exist any more, or
// because the driver is not available, the node record is kept and an
// error is returned. The force parameter removes the record anyway, and
// logs a warning that the machine may need manual cleanup.
func (c *Cluster) DeleteNode(nodename string, force bool) error {
	release, err := beginmutation()
	if err != nil {
		return err
	}
	defer release()

	if !c.attached() {
		return errClusterDoesNotExist
	}

	n, ok := c.nodes[nodename]
	if !ok {
		return errNodeNotFound
	}

	nodestatus := n.Status()

	if nodestatus == NodeStatusUnknown ||
		nodestatus == NodeStatusError {

		// The machine cannot be reached, or its state is not known. It may
		// still exist, so the driver is asked to delete it. There is
		// nothing to stop or unmap.
		kuttilog.Printf(kuttilog.Info, "Node %s has status %s. Asking the driver to delete its machine...", nodename, nodestatus)
		return c.deletenode(nodename, force)
	}

	if nodestatus == NodeStatusRunning {
		if !force {
			return errNodeIsRunning
		}

		kuttilog.Printf(kuttilog.Info, "Stopping node %s...", nodename)
		err := n.ForceStop()
		if err != nil {
			kuttilog.Printf(kuttilog.Quiet, "Error stopping node: %v. Some artifacts may be left behind.", err)
		} else {
			kuttilog.Printf(kuttilog.Info, "Node %s stopped.", nodename)
		}
	}

	err = c.ensuredriver()
	if err != nil {
		return err
	}

	if c.driver.UsesNATNetworking() {
		// Unmap ports
		kuttilog.Println(kuttilog.Info, "Unmapping ports...")
		for key := range n.ports {
			err := n.host.UnforwardPort(key)
			if err != nil {
				kuttilog.Printf(kuttilog.Quiet, "Error while unmapping ports for node '%s': %v.", nodename, err)
			}
		}
		kuttilog.Println(kuttilog.Info, "Ports unmapped.")
	}

	return c.deletenode(nodename, force)
}

// NewUninitializedNode adds a node, but does not join it to a kubernetes cluster.
// It uses ValidName to check name validity, and also checks if a node with the
// name already exists.
func (c *Cluster) NewUninitializedNode(nodename string) (*Node, error) {
	release, err := beginmutation()
	if err != nil {
		return nil, err
	}
	defer release()

	if !c.attached() {
		return nil, errClusterDoesNotExist
	}

	err = c.ValidateNodeName(nodename)
	if err != nil {
		return nil, err
	}

	return c.addnode(nodename, "Unmanaged")
}

// CheckHostPort returns an error if a host port is occupied in the current cluster.
func (c *Cluster) CheckHostPort(hostport int) error {
	for _, nodevalue := range c.nodes {
		for _, hostportvalue := range nodevalue.ports {
			if hostportvalue == hostport {
				return errPortHostPortAlreadyUsed
			}
		}
	}
	return nil
}

// MarshalJSON returns the JSON encoding of the cluster.
func (c *Cluster) MarshalJSON() ([]byte, error) {
	utcloc, _ := time.LoadLocation("UTC")
	savedata := clusterdata{
		Name:       c.name,
		DriverName: c.driverName,
		K8sVersion: c.k8sVersion,
		CreatedAt:  c.createdAt.In(utcloc),
		Nodes:      c.nodes,
		Type:       c.clustertype,
	}

	return json.Marshal(savedata)
}

// UnmarshalJSON  parses and restores a JSON-encoded
// cluster.
func (c *Cluster) UnmarshalJSON(b []byte) error {
	var loaddata clusterdata

	err := json.Unmarshal(b, &loaddata)
	if err != nil {
		return err
	}

	localloc, _ := time.LoadLocation("Local")

	c.name = loaddata.Name
	c.driverName = loaddata.DriverName
	c.k8sVersion = loaddata.K8sVersion
	c.createdAt = loaddata.CreatedAt.In(localloc)
	c.nodes = loaddata.Nodes
	c.clustertype = loaddata.Type

	return nil
}

func (c *Cluster) ensuredriver() error {
	if c.driver == nil {
		driver, ok := drivercore.GetDriver(c.driverName)
		if !ok {
			c.status = "DriverNotPresent"
			return fmt.Errorf("%w: '%s'", errDriverDoesNotExist, c.driverName)
		}

		c.driver = driver
		c.status = "Driver" + c.driver.Status()
	}

	return nil
}

func (c *Cluster) createnetwork() error {
	nw, err := c.driver.NewNetwork(c.name)
	if err != nil {
		c.status = "NetworkError"
		return err
	}
	c.network = nw
	c.status = "NetworkReady"
	return nil
}

func (c *Cluster) deletenetwork() error {
	err := c.ensuredriver()
	if err != nil {
		return err
	}

	err = c.driver.DeleteNetwork(c.name)
	if err != nil {
		c.status = "NetworkDeleteError"
		return err
	}
	c.network = nil
	c.status = "NetworkDeleted"
	return nil
}

func (c *Cluster) addnode(nodename string, nodetype string) (*Node, error) {
	err := c.ensuredriver()
	if err != nil {
		return nil, err
	}

	newnode := &Node{
		cluster:     c,
		clusterName: c.name,
		name:        nodename,
		createdAt:   time.Now(),
		nodetype:    nodetype,
		ports:       map[int]int{},
	}

	err = newnode.createhost()
	if err == nil {
		c.nodes[nodename] = newnode
		err = saveconfig()
	}

	return newnode, err
}

func (c *Cluster) deletenodeentry(nodename string) error {
	delete(c.nodes, nodename)
	return saveconfig()
}

// deletenode asks the driver to delete the machine of a node, and then
// removes the node record. If the driver cannot delete the machine, the
// record is kept and the error is returned. If force is true, the record
// is removed anyway, and the failure is logged as a warning.
func (c *Cluster) deletenode(nodename string, force bool) error {
	err := c.ensuredriver()
	if err == nil {
		err = c.driver.DeleteMachine(nodename, c.name)
	}

	if err != nil {
		if !force {
			return fmt.Errorf(
				"the machine could not be deleted: %w. The node record was kept. Delete with force to remove the record anyway",
				err,
			)
		}

		kuttilog.Printf(
			kuttilog.Quiet,
			"Warning: The machine of node '%s' could not be deleted: %v. The node record was removed anyway. The machine may need manual cleanup.",
			nodename,
			err,
		)
	}

	return c.deletenodeentry(nodename)
}

// attached reports whether this Cluster is still the one recorded in the
// cluster state. It is false if the cluster was deleted, for example by
// another process, after this object was obtained.
// The caller must hold the lock taken by beginmutation.
func (c *Cluster) attached() bool {
	return config.Clusters[c.name] == c
}
