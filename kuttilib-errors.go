package kuttilib

import (
	"errors"
	"fmt"
)

var (
	errInvalidName             = fmt.Errorf("invalid name. Valid names are %d to %d characters long, must start with a lowercase letter, end with a lowercase letter or digit, and may contain lowercase letters, digits and hyphens only", MinNameLength, MaxNameLength)
	errClusterExists           = errors.New("cluster already exists")
	errClusterDoesNotExist     = errors.New("cluster does not exist")
	errClusterNotEmpty         = errors.New("cluster is not empty")
	errDriverDoesNotExist      = errors.New("driver does not exist")
	errVersionDeprecated       = errors.New("version is deprecated")
	errImageNotAvailable       = errors.New("image not available")
	errNodeExists              = errors.New("node already exists")
	errNodeNameConflict        = errors.New("node name conflicts with an existing node")
	errNodeNotFound            = errors.New("node not found")
	errNodeIsRunning           = errors.New("node is running")
	errNodeCannotStart         = errors.New("cannot start node")
	errNodeCannotStop          = errors.New("node not started. Cannot stop node")
	errPortForwardNotSupported = errors.New("port forwarding not supported")
	errPortNotForwarded        = errors.New("port not forwarded")
	errPortCannotUnmap         = errors.New("the SSH port cannot be unmapped")
	errPortNodePortInvalid     = errors.New("node port is invalid")
	errPortNodePortInUse       = errors.New("node port has already been forwarded")
	errPortHostPortInvalid     = errors.New("host port is invalid")
	errPortHostPortAlreadyUsed = errors.New("port already used")
)
