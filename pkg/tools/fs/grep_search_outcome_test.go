package fstools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestGrepSearchDoesNotReportFalseNoMatch(t *testing.T) {
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "input.txt"), []byte(strings.Repeat("x", 513*1024)+"\nneedle\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "oversize.txt"), []byte(strings.Repeat("x", grepMaxFileBytes+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	tool := NewGrepSearchTool(ws, true)
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	for _, tc := range []struct {
		name, path, pattern, want string
		ctx                       context.Context
		failed                    bool
	}{
		{"missing", "missing.txt", "needle", "missing.txt", context.Background(), true},
		{"long line", "input.txt", "needle", "input.txt:2: needle", context.Background(), false},
		{"canceled", "input.txt", "needle", "context canceled", canceled, true},
		{"no match", "input.txt", "absent", "No matches found.", context.Background(), false},
		{"partial", ".", "needle", "Search incomplete", context.Background(), false},
		{"incomplete no match", "oversize.txt", "needle", "Search incomplete", context.Background(), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := tool.Execute(tc.ctx, map[string]any{"path": tc.path, "pattern": tc.pattern})
			if res.IsError != tc.failed || !strings.Contains(res.ForLLM, tc.want) {
				t.Fatalf("error=%t, result=%q, want error=%t and %q", res.IsError, res.ForLLM, tc.failed, tc.want)
			}
		})
	}
}

func TestGrepSearchExplicitSymlinkAndUTF8Boundary(t *testing.T) {
	outer := t.TempDir()
	ws := filepath.Join(outer, "ws")
	sub := filepath.Join(ws, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	targetFile := filepath.Join(sub, "notes.txt")
	longUTF8 := "match " + strings.Repeat("a", 233) + "éclair" // 'é' spans byte 239-240
	if err := os.WriteFile(targetFile, []byte(longUTF8+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	outsideFile := filepath.Join(outer, "outside.txt")
	if err := os.WriteFile(outsideFile, []byte("match outside\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	linkFile := filepath.Join(ws, "link-file.txt")
	linkDir := filepath.Join(ws, "link-dir")
	linkOutside := filepath.Join(ws, "link-outside.txt")
	linkBroken := filepath.Join(ws, "link-broken.txt")
	if err := os.Symlink(targetFile, linkFile); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if err := os.Symlink(sub, linkDir); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideFile, linkOutside); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(ws, "missing-target.txt"), linkBroken); err != nil {
		t.Fatal(err)
	}

	tool := NewGrepSearchTool(ws, true)

	for _, tc := range []struct {
		name, path string
	}{
		{"explicit symlink file", "link-file.txt"},
		{"explicit symlink dir", "link-dir"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := tool.Execute(context.Background(), map[string]any{"path": tc.path, "pattern": "match"})
			if res.IsError {
				t.Fatalf("unexpected error: %s", res.ForLLM)
			}
			if !strings.Contains(res.ForLLM, "match ") {
				t.Fatalf("expected match for %s, got %q", tc.name, res.ForLLM)
			}
			if !utf8.ValidString(res.ForLLM) {
				t.Fatalf("expected valid UTF-8 output after line truncation, got %q", res.ForLLM)
			}
		})
	}

	t.Run("escaping symlink rejected", func(t *testing.T) {
		res := tool.Execute(context.Background(), map[string]any{"path": "link-outside.txt", "pattern": "match"})
		if !res.IsError || !strings.Contains(res.ForLLM, "access denied") {
			t.Fatalf("expected access denied for escaping symlink, got %+v", res)
		}
	})

	t.Run("broken symlink errors instead of no matches", func(t *testing.T) {
		res := tool.Execute(context.Background(), map[string]any{"path": "link-broken.txt", "pattern": "match"})
		if !res.IsError {
			t.Fatalf("expected error for broken symlink, got %+v", res)
		}
	})
}
