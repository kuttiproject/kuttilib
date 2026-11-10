package kuttilib

import "github.com/kuttiproject/workspace"

// SetWorkspace sets the kutti workspace to the path specified.
// Config and Cache directories are set as subdirectories under the specified path,
// called kutti-config and kutti-cache respectively.
//
// If the workspace is set, but its cluster state file cannot be read, the
// error is returned, and also available through ConfigError.
func SetWorkspace(workspacepath string) error {
	err := workspace.Set(workspacepath)
	if err != nil {
		return err
	}

	return loadconfig()
}

// ResetWorkspace resets the kutti workspace to the default location.
// Config and Cache directories are set as subdirectories called kutti
// under the current user's config and cache locations respectively.
func ResetWorkspace() {
	workspace.Reset()
	_ = loadconfig() // A failure is recorded. See ConfigError.
}
