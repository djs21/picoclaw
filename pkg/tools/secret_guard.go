package tools

import (
	toolshared "github.com/sipeed/picoclaw/pkg/tools/shared"
)

// IsSecretPath reports whether candidate points to a known host credential file
// or directory that tools must never read directly regardless of allow_read_paths.
func IsSecretPath(candidate string) bool {
	return toolshared.IsSecretPath(candidate)
}
