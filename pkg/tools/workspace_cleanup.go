package tools

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

const (
	// DefaultTmpMaxAge is the retention window for <workspace>/tmp/.
	DefaultTmpMaxAge = 7 * 24 * time.Hour
	// DefaultArtifactsMaxAge is the retention window for <workspace>/.artifacts/.
	DefaultArtifactsMaxAge = 24 * time.Hour
)

// PruneDirByAge removes regular files strictly older than maxAge under dir
// (skipping symlinks) and cleans up emptied subdirectories beneath dir.
// Missing directories return (0, nil).
func PruneDirByAge(dir string, maxAge time.Duration) (int, error) {
	if maxAge <= 0 {
		return 0, nil
	}
	info, err := os.Stat(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, nil
		}
		return 0, err
	}
	if !info.IsDir() {
		return 0, nil
	}

	cutoff := time.Now().Add(-maxAge)
	removed := 0
	var dirs []string

	walkErr := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != dir {
				dirs = append(dirs, path)
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		fi, statErr := d.Info()
		if statErr != nil || !fi.Mode().IsRegular() {
			return nil
		}
		if fi.ModTime().Before(cutoff) {
			if rmErr := os.Remove(path); rmErr == nil {
				removed++
			}
		}
		return nil
	})

	// Remove empty subdirectories deepest-first (never removes dir itself).
	for i := len(dirs) - 1; i >= 0; i-- {
		_ = os.Remove(dirs[i])
	}
	return removed, walkErr
}

// PruneWorkspaceScratch removes stale files from <workspace>/tmp/ (7d)
// and <workspace>/.artifacts/ (24h).
func PruneWorkspaceScratch(workspace string) (int, error) {
	if workspace == "" {
		return 0, nil
	}
	n1, err1 := PruneDirByAge(filepath.Join(workspace, "tmp"), DefaultTmpMaxAge)
	n2, err2 := PruneDirByAge(filepath.Join(workspace, artifactsDirName), DefaultArtifactsMaxAge)
	if err1 != nil {
		return n1 + n2, err1
	}
	return n1 + n2, err2
}
