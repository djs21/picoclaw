package tools

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

var minimalBwrapSystemROPaths = []string{
	"/usr",
	"/bin",
	"/sbin",
	"/lib",
	"/lib64",
	"/etc/ssl",
	"/etc/ca-certificates",
	"/etc/resolv.conf",
	"/etc/hosts",
	"/etc/nsswitch.conf",
	"/etc/passwd",
	"/etc/group",
	"/etc/ld.so.cache",
	"/etc/ld.so.conf",
	"/etc/ld.so.conf.d",
	"/etc/alternatives",
}

// BuildBwrapArgs builds bubblewrap arguments that isolate foreground exec
// commands with a minimal read-only system root allowlist, read-write workspace,
// isolated /tmp, online network, and masked host secret files/directories.
func BuildBwrapArgs(workspace, cwd, homeDir, command string) []string {
	return BuildBwrapArgsWithBinds(workspace, cwd, homeDir, command, nil, nil)
}

// BuildBwrapArgsWithBinds builds bubblewrap arguments with optional extra
// read-only and read-write bind mounts (filtering out secret paths).
func BuildBwrapArgsWithBinds(
	workspace, cwd, homeDir, command string,
	roBinds, rwBinds []string,
) []string {
	args := []string{
		"--die-with-parent",
		"--new-session",
		"--unshare-pid",
	}

	for _, sysPath := range minimalBwrapSystemROPaths {
		if _, err := os.Stat(sysPath); err == nil {
			args = append(args, "--ro-bind", sysPath, sysPath)
		}
	}

	args = append(args,
		"--dev", "/dev",
		"--proc", "/proc",
		"--tmpfs", "/tmp",
	)

	if workspace != "" {
		if info, err := os.Stat(workspace); err == nil && info.IsDir() {
			args = append(args, "--bind", workspace, workspace)
			args = append(args, "--setenv", "HOME", workspace)
		}
	}

	for _, ro := range roBinds {
		if p, ok := validExtraBindPath(ro); ok {
			args = append(args, "--ro-bind", p, p)
		}
	}
	for _, rw := range rwBinds {
		if p, ok := validExtraBindPath(rw); ok {
			args = append(args, "--bind", p, p)
		}
	}

	if homeDir != "" {
		secretFiles := []string{
			filepath.Join(homeDir, ".picoclaw", "config.json"),
			filepath.Join(homeDir, ".picoclaw", ".security.yml"),
		}
		for _, f := range secretFiles {
			if info, err := os.Stat(f); err == nil && !info.IsDir() {
				args = append(args, "--ro-bind", "/dev/null", f)
			}
		}
		secretDirs := []string{
			filepath.Join(homeDir, ".ssh"),
			filepath.Join(homeDir, ".gnupg"),
			filepath.Join(homeDir, ".aws"),
		}
		for _, d := range secretDirs {
			if info, err := os.Stat(d); err == nil && info.IsDir() {
				args = append(args, "--tmpfs", d)
			}
		}
	}

	if cwd != "" {
		args = append(args, "--chdir", cwd)
	}
	args = append(args, "--", "sh", "-c", command)
	return args
}

func validExtraBindPath(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", false
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		return "", false
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	if IsSecretPath(abs) {
		return "", false
	}
	if _, err := os.Stat(abs); err != nil {
		return "", false
	}
	return abs, true
}

// ProbeBwrapSandbox runs a quick canary command inside bwrap to verify that
// bubblewrap and user namespaces work on this host (fail-closed startup check).
func ProbeBwrapSandbox(workspace string) error {
	bwrapBin, err := exec.LookPath("bwrap")
	if err != nil {
		return fmt.Errorf("bwrap binary not found in PATH: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	homeDir, _ := os.UserHomeDir()
	args := BuildBwrapArgsWithBinds(workspace, workspace, homeDir, "true", nil, nil)
	cmd := exec.CommandContext(ctx, bwrapBin, args...)
	if out, runErr := cmd.CombinedOutput(); runErr != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("bwrap canary failed (%v): %s", runErr, msg)
		}
		return fmt.Errorf("bwrap canary failed: %w", runErr)
	}
	return nil
}
