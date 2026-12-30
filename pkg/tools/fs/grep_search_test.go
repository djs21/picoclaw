package fstools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGrepSearchTool_FindsMatchesAndSkipsNoise(t *testing.T) {
	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(ws, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(ws, "node_modules"), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(ws, "src", "main.go"), []byte("package main\n// TODO: fix bug\nfunc main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "src", "bin.dat"), []byte("TODO\x00binary"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, ".git", "HEAD"), []byte("TODO git internal"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "node_modules", "pkg.js"), []byte("TODO node_modules"), 0o600); err != nil {
		t.Fatal(err)
	}

	tool := NewGrepSearchTool(ws, true)
	res := tool.Execute(context.Background(), map[string]any{
		"pattern": "TODO",
	})
	if res.IsError {
		t.Fatalf("unexpected error: %s", res.ForLLM)
	}
	if !strings.Contains(res.ForLLM, "src/main.go:2: // TODO: fix bug") {
		t.Fatalf("expected match in src/main.go:2, got:\n%s", res.ForLLM)
	}
	if strings.Contains(res.ForLLM, "bin.dat") || strings.Contains(res.ForLLM, ".git") || strings.Contains(res.ForLLM, "node_modules") {
		t.Fatalf("expected binary/.git/node_modules skipped, got:\n%s", res.ForLLM)
	}

	// Case-insensitive search.
	resCI := tool.Execute(context.Background(), map[string]any{
		"pattern":          "todo",
		"case_insensitive": true,
	})
	if resCI.IsError || !strings.Contains(resCI.ForLLM, "src/main.go:2:") {
		t.Fatalf("case-insensitive search failed: %s", resCI.ForLLM)
	}

	// Invalid regex returns error.
	resBad := tool.Execute(context.Background(), map[string]any{"pattern": "[unclosed"})
	if !resBad.IsError {
		t.Fatalf("expected error for invalid regex, got: %s", resBad.ForLLM)
	}
}
