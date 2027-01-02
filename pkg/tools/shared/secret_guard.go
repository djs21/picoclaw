package toolshared

import (
	"path/filepath"
	"strings"
)

var secretDirMarkers = []string{
	"/.ssh",
	"/.gnupg",
	"/.aws",
}

// IsSecretPath reports whether candidate points to a known host credential file
// or directory that tools must never read directly regardless of allow_read_paths.
func IsSecretPath(candidate string) bool {
	if strings.TrimSpace(candidate) == "" {
		return false
	}
	clean := filepath.ToSlash(filepath.Clean(candidate))
	base := filepath.Base(clean)

	// PicoClaw runtime config and security YAML (including .bak* backups).
	if strings.Contains(clean, "/.picoclaw/") {
		parent := filepath.Base(filepath.Dir(clean))
		if parent == ".picoclaw" {
			if base == ".security.yml" || base == "config.json" || strings.HasPrefix(base, "config.json.bak") {
				return true
			}
		}
	}

	for _, marker := range secretDirMarkers {
		if strings.HasSuffix(clean, marker) || strings.Contains(clean, marker+"/") {
			return true
		}
	}
	return false
}
