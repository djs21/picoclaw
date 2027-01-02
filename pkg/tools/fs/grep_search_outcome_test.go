package fstools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
