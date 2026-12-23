package tools

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestStripANSI(t *testing.T) {
	in := "\x1b[31mERROR\x1b[0m\tline1\n\x1b]0;window title\x07\x1b[1;32mOK\x1b[m\n"
	want := "ERROR\tline1\nOK\n"
	if got := stripANSI(in); got != want {
		t.Fatalf("stripANSI() = %q, want %q", got, want)
	}
}

func TestExitNoteForCommand(t *testing.T) {
	tests := []struct {
		command  string
		exitCode int
		wantSub  string
	}{
		{"grep foo bar.txt", 1, "no matches"},
		{"/usr/bin/rg -n pattern .", 1, "no matches"},
		{"LANG=C diff a.txt b.txt", 1, "files differ"},
		{"test -f missing.txt", 1, "false"},
		{"[ -d /nope ]", 1, "false"},
		{"grep foo bar.txt", 2, ""},
		{"ls /missing", 1, ""},
	}
	for _, tc := range tests {
		got := exitNoteForCommand(tc.command, tc.exitCode)
		if tc.wantSub == "" && got != "" {
			t.Fatalf("exitNote(%q, %d) = %q, want empty", tc.command, tc.exitCode, got)
		}
		if tc.wantSub != "" && !strings.Contains(strings.ToLower(got), tc.wantSub) {
			t.Fatalf("exitNote(%q, %d) = %q, want substring %q", tc.command, tc.exitCode, got, tc.wantSub)
		}
	}
}

func TestSanitizedExecEnv(t *testing.T) {
	parent := []string{
		"PATH=/usr/bin:/bin",
		"HOME=/home/test",
		"LANG=en_US.UTF-8",
		"LC_ALL=C.UTF-8",
		"TERM=xterm-256color",
		"TMPDIR=/tmp",
		"XDG_CONFIG_HOME=/home/test/.config",
		"SSL_CERT_FILE=/etc/ssl/cert.pem",
		"HTTP_PROXY=http://proxy:8080",
		"OPENAI_API_KEY=sk-secret",
		"TELEGRAM_BOT_TOKEN=123:abc",
		"DB_PASSWORD=pw",
		"APP_SECRET=xyz",
		"UNRELATED_VAR=dropme",
	}
	got := sanitizedExecEnv(parent, "/work/dir")
	envMap := make(map[string]string, len(got))
	for _, kv := range got {
		k, v, ok := strings.Cut(kv, "=")
		if ok {
			envMap[k] = v
		}
	}

	for _, keep := range []string{"PATH", "HOME", "LANG", "LC_ALL", "TERM", "TMPDIR", "XDG_CONFIG_HOME", "SSL_CERT_FILE", "HTTP_PROXY"} {
		if _, ok := envMap[keep]; !ok {
			t.Fatalf("expected %s to be preserved", keep)
		}
	}
	if envMap["PWD"] != "/work/dir" {
		t.Fatalf("PWD = %q, want /work/dir", envMap["PWD"])
	}
	for _, drop := range []string{"OPENAI_API_KEY", "TELEGRAM_BOT_TOKEN", "DB_PASSWORD", "APP_SECRET", "UNRELATED_VAR"} {
		if _, ok := envMap[drop]; ok {
			t.Fatalf("expected %s to be omitted from sanitized env", drop)
		}
	}
}

func TestExecTool_PersistentCwdAndMarkerStripped(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix persistent cwd marker test")
	}
	ws := t.TempDir()
	sub := filepath.Join(ws, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	subResolved, err := filepath.EvalSymlinks(sub)
	if err != nil {
		subResolved = sub
	}

	tool, err := NewExecTool(ws, true)
	if err != nil {
		t.Fatal(err)
	}
	ctx := WithToolSessionContext(context.Background(), "main", "sess-cwd-1", nil)

	res1 := tool.Execute(ctx, map[string]any{"action": "run", "command": "cd sub && echo moved"})
	if res1.IsError {
		t.Fatalf("step 1 failed: %s", res1.ForLLM)
	}
	if strings.Contains(res1.ForLLM, cwdMarkerPrefix) {
		t.Fatalf("expected cwd marker to be stripped, got: %q", res1.ForLLM)
	}

	res2 := tool.Execute(ctx, map[string]any{"action": "run", "command": "pwd"})
	if res2.IsError {
		t.Fatalf("step 2 failed: %s", res2.ForLLM)
	}
	if strings.TrimSpace(res2.ForLLM) != subResolved {
		t.Fatalf("step 2 pwd = %q, want %q", strings.TrimSpace(res2.ForLLM), subResolved)
	}

	// Attempt to escape workspace; persistent cwd must remain subResolved.
	_ = tool.Execute(ctx, map[string]any{"action": "run", "command": "cd /tmp"})
	res3 := tool.Execute(ctx, map[string]any{"action": "run", "command": "pwd"})
	if strings.TrimSpace(res3.ForLLM) != subResolved {
		t.Fatalf("after escape attempt, pwd = %q, want %q", strings.TrimSpace(res3.ForLLM), subResolved)
	}

	// While persistent cwd is inside a subdir, paths inside the workspace root
	// must still be allowed by guardCommand.
	wsResolved, err := filepath.EvalSymlinks(ws)
	if err != nil {
		wsResolved = ws
	}
	res4 := tool.Execute(ctx, map[string]any{"action": "run", "command": "ls " + wsResolved})
	if res4.IsError {
		t.Fatalf("step 4 (access workspace root from persistent subdir cwd) failed: %s", res4.ForLLM)
	}
}
