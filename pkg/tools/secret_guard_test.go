package tools

import (
	"testing"
)

func TestIsSecretPath(t *testing.T) {
	tests := []struct {
		path string
		want bool
	}{
		{"/home/kominfo/.picoclaw/config.json", true},
		{"/home/kominfo/.picoclaw/config.json.bak-v080", true},
		{"/home/kominfo/.picoclaw/.security.yml", true},
		{"/home/kominfo/.ssh", true},
		{"/home/kominfo/.ssh/id_ed25519", true},
		{"/home/kominfo/.gnupg/secring.gpg", true},
		{"/home/kominfo/.aws/credentials", true},
		{"/home/kominfo/.picoclaw/workspace/projects/app/main.go", false},
		{"/home/kominfo/project/picoclaw/config/config.example.json", false},
		{"/home/kominfo/.picoclaw/workspace/docs/config.json", false},
	}

	for _, tc := range tests {
		if got := IsSecretPath(tc.path); got != tc.want {
			t.Fatalf("IsSecretPath(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}
