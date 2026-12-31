package tools

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sipeed/picoclaw/pkg/config"
)

func TestBuildBwrapArgs_IsolatesSecretsAndWorkspace(t *testing.T) {
	home := t.TempDir()
	ws := filepath.Join(home, ".picoclaw", "workspace")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	cfgFile := filepath.Join(home, ".picoclaw", "config.json")
	secFile := filepath.Join(home, ".picoclaw", ".security.yml")
	sshDir := filepath.Join(home, ".ssh")
	if err := os.WriteFile(cfgFile, []byte(`{"secret":"nope"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(secFile, []byte("token: secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatal(err)
	}

	args := BuildBwrapArgs(ws, ws, home, "echo hello")
	if slices.Contains(args, "--unshare-net") {
		t.Fatalf("expected network kept online (no --unshare-net), got args=%v", args)
	}
	assertArgSeq := func(want ...string) {
		t.Helper()
		for i := 0; i <= len(args)-len(want); i++ {
			if slices.Equal(args[i:i+len(want)], want) {
				return
			}
		}
		t.Fatalf("expected sequence %v in args=%v", want, args)
	}

	assertNotArgSeq := func(notWant ...string) {
		t.Helper()
		for i := 0; i <= len(args)-len(notWant); i++ {
			if slices.Equal(args[i:i+len(notWant)], notWant) {
				t.Fatalf("did not expect sequence %v in args=%v", notWant, args)
			}
		}
	}

	assertNotArgSeq("--ro-bind", "/", "/")
	assertArgSeq("--ro-bind", "/usr", "/usr")
	assertArgSeq("--bind", ws, ws)
	assertArgSeq("--setenv", "HOME", ws)
	assertArgSeq("--tmpfs", "/tmp")
	assertArgSeq("--ro-bind", "/dev/null", cfgFile)
	assertArgSeq("--ro-bind", "/dev/null", secFile)
	assertArgSeq("--tmpfs", sshDir)
	assertArgSeq("--chdir", ws)
	assertArgSeq("--", "sh", "-c", "echo hello")
}

func TestBuildBwrapArgsWithBinds_ExtraBindsAndSecretFilter(t *testing.T) {
	home := t.TempDir()
	ws := filepath.Join(home, "ws")
	roDir := filepath.Join(home, "ro-data")
	rwDir := filepath.Join(home, "rw-data")
	sshDir := filepath.Join(home, ".ssh")
	secretFile := filepath.Join(sshDir, "id_rsa")
	for _, d := range []string{ws, roDir, rwDir, sshDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(secretFile, []byte("SECRET=1"), 0o600); err != nil {
		t.Fatal(err)
	}

	args := BuildBwrapArgsWithBinds(ws, ws, home, "ls", []string{roDir, secretFile}, []string{rwDir})
	assertHas := func(want ...string) {
		t.Helper()
		for i := 0; i <= len(args)-len(want); i++ {
			if slices.Equal(args[i:i+len(want)], want) {
				return
			}
		}
		t.Fatalf("expected %v in args=%v", want, args)
	}
	assertHas("--ro-bind", roDir, roDir)
	assertHas("--bind", rwDir, rwDir)
	if slices.Contains(args, secretFile) {
		t.Fatalf("secret path %q must not be bound into bwrap: %v", secretFile, args)
	}
}

func TestExecTool_BwrapExtraBindsSyncedToGuardCommand(t *testing.T) {
	home := t.TempDir()
	ws := filepath.Join(home, "ws")
	roDir := filepath.Join(home, "ro-data")
	rwDir := filepath.Join(home, "rw-data")
	unboundDir := filepath.Join(home, "unbound")
	sshDir := filepath.Join(home, ".ssh")
	for _, d := range []string{ws, roDir, rwDir, unboundDir, sshDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	cfg := config.DefaultConfig()
	cfg.Tools.Exec.Sandbox = "bwrap"
	cfg.Tools.Exec.SandboxROBinds = []string{roDir}
	cfg.Tools.Exec.SandboxRWBinds = []string{rwDir}

	tool, err := NewExecToolWithConfig(ws, true, cfg)
	if err != nil {
		t.Fatalf("NewExecToolWithConfig failed: %v", err)
	}

	if got := tool.guardCommand("cat "+filepath.Join(roDir, "a.txt"), ws); got != "" {
		t.Fatalf("ro-bound path should be allowed by guardCommand, got: %q", got)
	}
	if got := tool.guardCommand("cat "+filepath.Join(rwDir, "b.txt"), ws); got != "" {
		t.Fatalf("rw-bound path should be allowed by guardCommand, got: %q", got)
	}
	if got := tool.guardCommand("cat "+filepath.Join(sshDir, "id_rsa"), ws); !strings.Contains(got, "protected secret path") {
		t.Fatalf("secret path must stay blocked, got: %q", got)
	}
	if got := tool.guardCommand("cat "+filepath.Join(unboundDir, "c.txt"), ws); !strings.Contains(got, "path outside working dir") {
		t.Fatalf("unbound path must stay blocked, got: %q", got)
	}
}

func TestExecTool_BwrapProbeFailClosed(t *testing.T) {
	ws := t.TempDir()
	t.Setenv("PATH", t.TempDir()) // Guarantee bwrap binary is missing on PATH.

	cfg := config.DefaultConfig()
	cfg.Tools.Exec.AllowRemote = true
	cfg.Tools.Exec.Sandbox = "bwrap"
	tool, err := NewExecToolWithConfig(ws, true, cfg)
	if err != nil {
		t.Fatal(err)
	}

	// Both foreground and background execution must fail closed when canary probe failed.
	for _, bg := range []bool{false, true} {
		res := tool.Execute(context.Background(), map[string]any{
			"action":     "run",
			"command":    "echo hi",
			"background": bg,
		})
		if !res.IsError || !strings.Contains(res.ForLLM, "canary probe") {
			t.Fatalf("background=%v: expected fail-closed canary probe error, got IsError=%v ForLLM=%q", bg, res.IsError, res.ForLLM)
		}
	}
}

func TestExecTool_BwrapBackgroundEnforcesSandbox(t *testing.T) {
	if _, err := exec.LookPath("bwrap"); err != nil {
		t.Skip("bwrap not installed")
	}
	home := t.TempDir()
	ws := filepath.Join(home, "ws")
	roDir := filepath.Join(home, "ro-data")
	for _, d := range []string{ws, roDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.DefaultConfig()
	cfg.Tools.Exec.AllowRemote = true
	cfg.Tools.Exec.Sandbox = "bwrap"
	cfg.Tools.Exec.SandboxROBinds = []string{roDir}
	cfg.Tools.Exec.UnknownCommandPolicy = "allow"

	tool, err := NewExecToolWithConfig(ws, true, cfg)
	if err != nil {
		t.Fatal(err)
	}

	// PTY + background under bwrap must fail closed (bwrap --new-session detaches PTY).
	ptyRes := tool.Execute(context.Background(), map[string]any{
		"action":     "run",
		"command":    "echo hi",
		"background": true,
		"pty":        true,
	})
	if !ptyRes.IsError || !strings.Contains(ptyRes.ForLLM, "pty") {
		t.Fatalf("expected pty+bwrap error, got IsError=%v ForLLM=%q", ptyRes.IsError, ptyRes.ForLLM)
	}

	// Non-PTY background command must run inside bwrap and fail to write into ro-bind.
	escapeFile := filepath.Join(roDir, "escape.txt")
	res := tool.Execute(context.Background(), map[string]any{
		"action":     "run",
		"command":    "touch " + escapeFile,
		"background": true,
	})
	if res.IsError {
		t.Fatalf("unexpected background start error: %s", res.ForLLM)
	}
	time.Sleep(300 * time.Millisecond)
	if _, statErr := os.Stat(escapeFile); statErr == nil {
		t.Fatalf("background=true bypassed bwrap and wrote to sandbox_ro_binds: %s", escapeFile)
	}
}

func TestBuildBwrapArgs_ResolvesSymlinkWorkspaceAndTildeBind(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	realWS := filepath.Join(home, "real-ws")
	subDir := filepath.Join(realWS, "sub")
	tildeDir := filepath.Join(home, "extra-ro")
	for _, d := range []string{subDir, tildeDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	wsLink := filepath.Join(home, "ws-link")
	if err := os.Symlink(realWS, wsLink); err != nil {
		t.Fatal(err)
	}

	args := BuildBwrapArgsWithBinds(wsLink, filepath.Join(wsLink, "sub"), home, "pwd", []string{"~/extra-ro"}, nil)
	assertHas := func(want ...string) {
		t.Helper()
		for i := 0; i <= len(args)-len(want); i++ {
			if slices.Equal(args[i:i+len(want)], want) {
				return
			}
		}
		t.Fatalf("expected %v in args=%v", want, args)
	}
	assertHas("--bind", realWS, realWS)
	assertHas("--setenv", "HOME", realWS)
	assertHas("--chdir", subDir)
	assertHas("--ro-bind", tildeDir, tildeDir)
}

func TestBuildBwrapArgs_LiveSecretHidden(t *testing.T) {
	bwrapPath, err := exec.LookPath("bwrap")
	if err != nil {
		t.Skip("bwrap not installed")
	}
	home := t.TempDir()
	ws := filepath.Join(home, ".picoclaw", "workspace")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	cfgFile := filepath.Join(home, ".picoclaw", "config.json")
	if err := os.WriteFile(cfgFile, []byte("SUPER_SECRET"), 0o600); err != nil {
		t.Fatal(err)
	}

	args := BuildBwrapArgs(ws, ws, home, "cat "+cfgFile)
	out, _ := exec.Command(bwrapPath, args...).CombinedOutput()
	if string(out) == "SUPER_SECRET" {
		t.Fatalf("secret leaked inside bwrap sandbox: %q", string(out))
	}
}
