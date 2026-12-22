package fstools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadFileLinesTool_DefaultMaxLines(t *testing.T) {
	ws := t.TempDir()
	path := filepath.Join(ws, "sample.txt")
	if err := os.WriteFile(path, []byte("line1\nline2\nline3\nline4\nline5\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	tool := NewReadFileLinesTool(ws, true, MaxReadFileSize).WithDefaultMaxLines(2)
	res := tool.Execute(context.Background(), map[string]any{"path": "sample.txt"})
	if res.IsError {
		t.Fatalf("unexpected error: %s", res.ForLLM)
	}
	if !strings.Contains(res.ForLLM, "1|line1") || !strings.Contains(res.ForLLM, "2|line2") {
		t.Fatalf("expected first 2 lines, got: %s", res.ForLLM)
	}
	if strings.Contains(res.ForLLM, "3|line3") {
		t.Fatalf("expected line 3 to be truncated by default max_lines, got: %s", res.ForLLM)
	}
	if !strings.Contains(res.ForLLM, "[PARTIAL") {
		t.Fatalf("expected partial notice, got: %s", res.ForLLM)
	}
}
