// Package kuttilib provides an API to manage small, non-production
// Kubernetes clusters.
//
// This is an abstract API, expected to work on top of multiple
// platforms such as local hypervisors or cloud providers. The
// abstraction is maintained through "drivers", which implement the
// actual functionality of setting up networks and hosts on which
// to run Kubernetes.
//
// A kutti client can be created by referencing this package together
// with one or more drivers.
//
// Workspaces
//
// The kuttilib package stores cluster and node configuration in
// configuration files contained in specific directories within a
// workspace. Drivers may also use directories within a workspace
// to store images which provide a template to create nodes running
// a specific Kubernetes version. So, it is important to select the
// correct workspace before using the API in any way.
//
// The default workspace is assumed to be the home directory of the
// operating system user who invokes the API. This can be changed
// using the SetWorkspace method. See that method, and the package
// github.com/kuttiproject/workspace for details.
//
// Names
//
// Cluster and node names are DNS labels of 2 to 24 characters: lowercase
// letters, digits and hyphens, starting with a letter and not ending with
// a hyphen. See ValidName. A node name becomes the host name of the guest.
// Drivers build machine names from the cluster and node names, so
// Cluster.ValidateNodeName also refuses a node whose machine name would
// clash with a node in another cluster that uses the same driver.
//
// Concurrency
//
// Several processes may use the same workspace at the same time. Any
// operation that changes cluster state (creating or deleting a cluster or
// node, forwarding or unforwarding a port) takes an exclusive lock on a
// lock file in the workspace's config directory for its whole duration,
// including calls to drivers, and re-reads the state file under the lock.
// Concurrent changes therefore run one after another, and none is lost.
// Operations that only read state do not wait for the lock. The state file
// is replaced atomically, so readers never see a partial file. If the state
// file cannot be read, no state is shown, changes are refused, and the file
// is left untouched. See ConfigError.
//
// The lock is advisory. Processes that use an older version of this
// package do not honour it.
//
// Drivers
//
// The kuttilib package itself does not include any drivers. When
// a kutti client package references any driver packages, these
// drivers will automatically become available to the kuttilib API.
// See the Driver* family of functions and the Driver type for
// details.
//
// Versions
//
// Each driver is responsible for providing template images for one
// or more Kubernetes versions. A driver's UpdateVersionList method
// may be called to get the latest list from a driver-provided
// repository. The Fetch and FromFile methods provide ways to
// import these images into a workspace, so that clusters can be
// created. See the Driver type for details.
//
// Clusters
//
// One or more clusters can be created and maintained in a workspace
// once the appropriate version templates have been downloaded. See
// the Cluster family of functions and the Cluster type for details.
//
// Nodes
//
// Nodes may be created and managed for each cluster. See the Cluster
// and Node types for details.
package kuttilib
