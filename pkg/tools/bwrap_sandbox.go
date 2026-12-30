package tools

import (
	"os"
	"path/filepath"
)

// BuildBwrapArgs builds bubblewrap arguments that isolate foreground exec
// commands with a read-only root, read-write workspace, isolated /tmp,
// online network, and masked host secret files/directories.
func BuildBwrapArgs(workspace, cwd, homeDir, command string) []string {
	args := []string{
		"--die-with-parent",
		"--new-session",
		"--unshare-pid",
		"--ro-bind", "/", "/",
		"--dev", "/dev",
		"--proc", "/proc",
		"--tmpfs", "/tmp",
	}
	if workspace != "" {
		if info, err := os.Stat(workspace); err == nil && info.IsDir() {
			args = append(args, "--bind", workspace, workspace)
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
