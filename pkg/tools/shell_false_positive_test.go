package tools

import (
	"strings"
	"testing"
)

func TestGuardCommand_SkipsNonLocalFalsePositives(t *testing.T) {
	ws := t.TempDir()
	tool, err := NewExecTool(ws, true)
	if err != nil {
		t.Fatalf("NewExecTool error: %v", err)
	}

	allowed := []struct {
		name string
		cmd  string
	}{
		{
			name: "printf URL template path",
			cmd:  `python3 -c 'print("/tabs/%s/evaluate" % "abc")'`,
		},
		{
			name: "single segment API endpoint literal",
			cmd:  `python3 -c 'endpoint = "/evaluate"; print(endpoint)'`,
		},
		{
			name: "sed regex bracket pattern",
			cmd:  `sed 's/[0-9]*/NUM/' notes.txt`,
		},
	}
	for _, tc := range allowed {
		t.Run(tc.name, func(t *testing.T) {
			if msg := tool.guardCommand(tc.cmd, ws); msg != "" {
				t.Fatalf("guardCommand(%q) unexpectedly blocked: %s", tc.cmd, msg)
			}
		})
	}

	blocked := []struct {
		name    string
		cmd     string
		wantSub string
	}{
		{
			name:    "existing host file /etc/passwd",
			cmd:     `cat /etc/passwd`,
			wantSub: "outside working dir",
		},
		{
			name:    "nonexistent file under existing dir /etc",
			cmd:     `cat /etc/definitely_missing_file_xyz`,
			wantSub: "outside working dir",
		},
		{
			name:    "redirect to root path",
			cmd:     `echo hi > /nonexistent_redirect_target_xyz`,
			wantSub: "outside working dir",
		},
		{
			name:    "secret config path",
			cmd:     `cat /home/kominfo/.picoclaw/config.json`,
			wantSub: "protected secret path",
		},
	}
	for _, tc := range blocked {
		t.Run(tc.name, func(t *testing.T) {
			msg := tool.guardCommand(tc.cmd, ws)
			if msg == "" || !strings.Contains(msg, tc.wantSub) {
				t.Fatalf("guardCommand(%q) = %q, want substring %q", tc.cmd, msg, tc.wantSub)
			}
		})
	}
}
