package tools

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPruneDirByAge(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "oldsub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}

	stale := filepath.Join(sub, "stale.txt")
	fresh := filepath.Join(dir, "fresh.txt")
	if err := os.WriteFile(stale, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fresh, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(stale, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}

	removed, err := PruneDirByAge(dir, 24*time.Hour)
	if err != nil {
		t.Fatalf("PruneDirByAge error: %v", err)
	}
	if removed != 1 {
		t.Fatalf("removed = %d, want 1", removed)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("expected stale file removed, err=%v", err)
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Fatalf("expected fresh file kept, err=%v", err)
	}
	if _, err := os.Stat(sub); !os.IsNotExist(err) {
		t.Fatalf("expected empty stale subdir removed, err=%v", err)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("expected root dir intact, err=%v", err)
	}

	// Missing directory must not return an error.
	if n, err := PruneDirByAge(filepath.Join(dir, "missing"), time.Hour); err != nil || n != 0 {
		t.Fatalf("missing dir = (%d, %v), want (0, nil)", n, err)
	}
}
