package kuttilib

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/kuttiproject/workspace"
)

const configFileName = "kuttilib-clusters.json"

var (
	// config is the in-memory copy of the cluster state.
	config *clusterConfigData

	// configerr is the error, if any, from the most recent attempt to
	// load the cluster state file at workspace initialization.
	configerr error

	// statemu serializes operations that change cluster state within this
	// process. Operations in different processes are serialized by a lock
	// file. See beginmutation.
	statemu sync.Mutex
)

type clusterConfigData struct {
	Clusters map[string]*Cluster
}

// ConfigError returns the error, if any, encountered while loading the
// cluster state file when the workspace was initialized. If it is not nil,
// the state shown by this package is empty, and any operation that changes
// state will fail until the file is fixed or removed. The file is never
// overwritten automatically.
func ConfigError() error {
	return configerr
}

func configfilepath() (string, error) {
	configdir, err := workspace.ConfigDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(configdir, configFileName), nil
}

// readconfig reads the state file. A missing file is an empty state.
// A file that cannot be parsed is an error. Nothing is ever written.
func readconfig() (*clusterConfigData, error) {
	path, err := configfilepath()
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return newconfigdata(), nil
	}
	if err != nil {
		return nil, err
	}

	loaded := newconfigdata()
	err = json.Unmarshal(data, loaded)
	if err != nil {
		return nil, fmt.Errorf("cluster state file '%s' could not be read: %w", path, err)
	}

	normalizeconfig(loaded)
	return loaded, nil
}

func newconfigdata() *clusterConfigData {
	return &clusterConfigData{Clusters: map[string]*Cluster{}}
}

// normalizeconfig makes sure that no nil maps are left behind by a
// state file that omits or nulls them.
func normalizeconfig(cc *clusterConfigData) {
	if cc.Clusters == nil {
		cc.Clusters = map[string]*Cluster{}
	}

	for name, cluster := range cc.Clusters {
		if cluster == nil {
			delete(cc.Clusters, name)
			continue
		}

		if cluster.nodes == nil {
			cluster.nodes = map[string]*Node{}
		}

		for nodename, node := range cluster.nodes {
			if node == nil {
				delete(cluster.nodes, nodename)
				continue
			}

			if node.ports == nil {
				node.ports = map[int]int{}
			}
		}
	}
}

// saveconfig writes the in-memory state to the state file. The write is
// atomic: the data goes to a temporary file in the same directory, which
// then replaces the state file. Readers see either the old or the new
// content, never a partial file. The format is unchanged.
//
// Callers that change state must hold the lock taken by beginmutation.
func saveconfig() error {
	path, err := configfilepath()
	if err != nil {
		return err
	}

	data, err := json.Marshal(config)
	if err != nil {
		return err
	}

	return atomicwritefile(path, data)
}

func atomicwritefile(path string, data []byte) error {
	tmppath := fmt.Sprintf("%s.tmp-%d-%d", path, os.Getpid(), time.Now().UnixNano())

	file, err := os.OpenFile(tmppath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		return err
	}

	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	if closeerr := file.Close(); err == nil {
		err = closeerr
	}
	if err != nil {
		os.Remove(tmppath)
		return err
	}

	err = renamereplace(tmppath, path)
	if err != nil {
		os.Remove(tmppath)
		return err
	}

	return nil
}

// loadconfig replaces the in-memory state with the contents of the state
// file. It is used when the workspace is initialized. If the file cannot
// be read, the in-memory state is empty and the error is recorded
// (see ConfigError) and returned.
func loadconfig() error {
	loaded, err := readconfig()
	if err != nil {
		config = newconfigdata()
		configerr = err
		return err
	}

	config = loaded
	configerr = nil
	return nil
}

// refreshconfig re-reads the state file and brings the in-memory state
// in line with it. Existing Cluster and Node objects are updated in place,
// so that pointers held by callers stay valid. Objects that no longer
// exist in the file are removed from the in-memory state; pointers to them
// become detached (see Cluster.attached and Node.attached).
//
// If the file cannot be read, nothing changes and the error is returned.
func refreshconfig() error {
	fresh, err := readconfig()
	if err != nil {
		return err
	}

	configerr = nil

	for name := range config.Clusters {
		if _, ok := fresh.Clusters[name]; !ok {
			delete(config.Clusters, name)
		}
	}

	for name, freshcluster := range fresh.Clusters {
		existing, ok := config.Clusters[name]
		if !ok {
			config.Clusters[name] = freshcluster
			continue
		}

		if existing.driverName != freshcluster.driverName {
			existing.driver = nil
		}
		existing.driverName = freshcluster.driverName
		existing.k8sVersion = freshcluster.k8sVersion
		existing.createdAt = freshcluster.createdAt
		existing.clustertype = freshcluster.clustertype

		for nodename := range existing.nodes {
			if _, ok := freshcluster.nodes[nodename]; !ok {
				delete(existing.nodes, nodename)
			}
		}

		for nodename, freshnode := range freshcluster.nodes {
			existingnode, ok := existing.nodes[nodename]
			if !ok {
				existing.nodes[nodename] = freshnode
				continue
			}

			existingnode.clusterName = freshnode.clusterName
			existingnode.createdAt = freshnode.createdAt
			existingnode.nodetype = freshnode.nodetype
			existingnode.ports = freshnode.ports
		}
	}

	return nil
}

// beginmutation must be called before any operation that changes cluster
// state, and the function it returns must be called when the operation
// ends. It
//   - serializes the operation with all other operations that change
//     state, both in this process and in other processes that use the
//     same workspace, and
//   - brings the in-memory state up to date with the state file, so that
//     changes made by other processes in the meantime are not lost.
//
// The lock is held for the whole operation, including calls to drivers,
// so that two operations cannot both decide, for example, that a node name
// is free, and then both create it. Operations that only read state do not
// take the lock.
func beginmutation() (func(), error) {
	statemu.Lock()

	unlockfile, err := acquirestatelock()
	if err != nil {
		statemu.Unlock()
		return nil, err
	}

	err = refreshconfig()
	if err != nil {
		unlockfile()
		statemu.Unlock()
		return nil, err
	}

	return func() {
		unlockfile()
		statemu.Unlock()
	}, nil
}

func init() {
	// A failure is recorded, not fatal. See ConfigError.
	_ = loadconfig()
}
