package tools

import (
	"regexp"
	"testing"
)

func TestExecTool_MatchesCustomAllow_WrappedCommands(t *testing.T) {
	tool := &ExecTool{
		customAllowPatterns: []*regexp.Regexp{
			regexp.MustCompile(`^timeout\s+`),
			regexp.MustCompile(`^herdr\s+`),
		},
	}

	tests := []struct {
		name    string
		command string
		want    bool
	}{
		{
			name:    "direct herdr command",
			command: "herdr --session default agent list",
			want:    true,
		},
		{
			name:    "cd wrapper before herdr",
			command: "cd ~/.picoclaw/workspace && herdr --session default agent list",
			want:    true,
		},
		{
			name:    "timeout wrapper before herdr",
			command: "timeout 30 herdr --session default agent list",
			want:    true,
		},
		{
			name:    "cd and timeout wrapper before herdr",
			command: "cd ~/.picoclaw/workspace && timeout 30 herdr --session default agent list",
			want:    true,
		},
		{
			name:    "safe command chained with herdr",
			command: "cd ~/.picoclaw/workspace && pwd && herdr --session default agent list",
			want:    true,
		},
		{
			name:    "herdr chained with unclassified command MUST NOT bypass",
			command: "cd ~/.picoclaw/workspace && herdr agent list && some-untrusted-bin --flag",
			want:    false,
		},
		{
			name:    "herdr chained with high-risk command MUST NOT bypass",
			command: "herdr agent list && sudo whoami",
			want:    false,
		},
		{
			name:    "unrelated command does not match",
			command: "cd ~/.picoclaw/workspace && some-untrusted-bin --flag",
			want:    false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tool.matchesCustomAllow(tc.command); got != tc.want {
				t.Fatalf("matchesCustomAllow(%q) = %v, want %v", tc.command, got, tc.want)
			}
		})
	}
}
