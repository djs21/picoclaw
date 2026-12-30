package tools

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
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

	assertArgSeq("--ro-bind", "/", "/")
	assertArgSeq("--bind", ws, ws)
	assertArgSeq("--tmpfs", "/tmp")
	assertArgSeq("--ro-bind", "/dev/null", cfgFile)
	assertArgSeq("--ro-bind", "/dev/null", secFile)
	assertArgSeq("--tmpfs", sshDir)
	assertArgSeq("--chdir", ws)
	assertArgSeq("--", "sh", "-c", "echo hello")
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
