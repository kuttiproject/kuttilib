package kuttilib

import (
	"regexp"
)

const (
	// MinNameLength is the minimum length of a cluster or node name.
	MinNameLength = 2

	// MaxNameLength is the maximum length of a cluster or node name.
	//
	// Machine names are built as <cluster>-<node>, with a few characters of
	// driver-specific decoration. The limit keeps the result within the
	// 63-character limit of a DNS label (dnsmasq, used by libvirt, ignores
	// longer host names) and within Windows path length limits.
	MaxNameLength = 24

	// NamePattern is a regular expression fragment, without anchors or
	// capturing groups, that matches a valid cluster or node name.
	// Names are DNS labels: they start with a lowercase letter, end with a
	// lowercase letter or digit, and contain lowercase letters, digits
	// and hyphens only. This is because a node name becomes the host
	// name of the guest, and a Kubernetes node name.
	// The repetition count must equal MaxNameLength-2.
	NamePattern = `[a-z][a-z0-9-]{0,22}[a-z0-9]`
)

var validNameRegexp = regexp.MustCompile("^" + NamePattern + "$")

// ValidName checks for the validity of a name.
// Valid names of kutti objects are between 2 and 24 characters long,
// must start with a lowercase letter, must end with a lowercase letter
// or digit, and may contain lowercase letters, digits and hyphens only.
func ValidName(name string) bool {
	return validNameRegexp.MatchString(name)
}

// ValidPort checks for the validity of a port number.
func ValidPort(portnumber int) bool {
	return portnumber > 0 && portnumber < 65536
}

// ValidateClusterName checks for the validity of a cluster name.
// It uses ValidName to check name validity, and also checks if
// a cluster with that name already exists.
func ValidateClusterName(name string) error {
	if !ValidName(name) {
		return errInvalidName
	}

	// Check if name exists
	_, ok := config.Clusters[name]
	if ok {
		return errClusterExists
	}

	return nil
}
