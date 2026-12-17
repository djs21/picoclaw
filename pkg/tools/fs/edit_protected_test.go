package fstools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func protectedTestTool(ws string) *EditFileTool {
	return NewEditFileTool(ws, true).WithProtectedPaths(
		filepath.Join(ws, "memory", "MEMORY.md"),
		filepath.Join(ws, "USER.md"),
	)
}

func TestEditFileTool_ProtectedPathsRefuseAllWriteModes(t *testing.T) {
	ws := t.TempDir()
	mustWrite := func(rel, content string) {
		t.Helper()
		path := filepath.Join(ws, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite("memory/MEMORY.md", "original memory")
	mustWrite("USER.md", "original user")

	tool := protectedTestTool(ws)
	for _, rel := range []string{"memory/MEMORY.md", "USER.md"} {
		abs := filepath.Join(ws, filepath.FromSlash(rel))
		cases := []struct {
			name string
			args map[string]any
		}{
			{"overwrite relative", map[string]any{"path": rel, "new_text": "hacked"}},
			{"overwrite absolute", map[string]any{"path": abs, "new_text": "hacked"}},
			{"patch", map[string]any{"path": rel, "old_text": "original", "new_text": "hacked"}},
			{"create_if_missing", map[string]any{"path": rel, "new_text": "hacked", "create_if_missing": true}},
		}
		for _, tc := range cases {
			res := tool.Execute(context.Background(), tc.args)
			if !res.IsError {
				t.Fatalf("%s (%s): expected error, got success: %s", rel, tc.name, res.ForLLM)
			}
			if !strings.Contains(strings.ToLower(res.ForLLM), "memory") {
				t.Fatalf("%s (%s): error %q does not direct to the memory tool", rel, tc.name, res.ForLLM)
			}
			data, _ := os.ReadFile(abs)
			want := "original memory"
			if rel == "USER.md" {
				want = "original user"
			}
			if string(data) != want {
				t.Fatalf("%s (%s): file changed to %q", rel, tc.name, string(data))
			}
		}
	}

	// Creating a protected file that does not exist yet is refused too.
	ws2 := t.TempDir()
	tool2 := protectedTestTool(ws2)
	res := tool2.Execute(context.Background(), map[string]any{
		"path":              "memory/MEMORY.md",
		"new_text":          "created",
		"create_if_missing": true,
	})
	if !res.IsError {
		t.Fatalf("expected create to be refused, got: %s", res.ForLLM)
	}
	if _, err := os.Stat(filepath.Join(ws2, "memory", "MEMORY.md")); !os.IsNotExist(err) {
		t.Fatalf("protected file was created, stat err = %v", err)
	}
}

func TestEditFileTool_ProtectedPathsSymlinkAliasRefused(t *testing.T) {
	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, "memory"), 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(ws, "memory", "MEMORY.md")
	if err := os.WriteFile(target, []byte("original memory"), 0o600); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(ws, "alias.md")
	if err := os.Symlink(target, alias); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	tool := protectedTestTool(ws)
	res := tool.Execute(context.Background(), map[string]any{
		"path":     "alias.md",
		"new_text": "hacked",
	})
	if !res.IsError {
		t.Fatalf("expected symlink alias to be refused, got: %s", res.ForLLM)
	}
	data, _ := os.ReadFile(target)
	if string(data) != "original memory" {
		t.Fatalf("target changed through symlink alias: %q", string(data))
	}
}

func TestEditFileTool_ProtectedPathsAllowSiblingsAndReads(t *testing.T) {
	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, "memory"), 0o755); err != nil {
		t.Fatal(err)
	}
	memoryPath := filepath.Join(ws, "memory", "MEMORY.md")
	if err := os.WriteFile(memoryPath, []byte("readable memory"), 0o600); err != nil {
		t.Fatal(err)
	}
	notesPath := filepath.Join(ws, "memory", "notes.md")
	if err := os.WriteFile(notesPath, []byte("old notes"), 0o600); err != nil {
		t.Fatal(err)
	}

	tool := protectedTestTool(ws)
	res := tool.Execute(context.Background(), map[string]any{
		"path":     "memory/notes.md",
		"old_text": "old",
		"new_text": "new",
	})
	if res.IsError {
		t.Fatalf("sibling file edit refused: %s", res.ForLLM)
	}
	if data, _ := os.ReadFile(notesPath); string(data) != "new notes" {
		t.Fatalf("sibling content = %q", string(data))
	}

	readTool := NewReadFileTool(ws, true, 64*1024)
	readRes := readTool.Execute(context.Background(), map[string]any{"path": "memory/MEMORY.md"})
	if readRes.IsError {
		t.Fatalf("read_file on managed path failed: %s", readRes.ForLLM)
	}
	if !strings.Contains(readRes.ForLLM, "readable memory") {
		t.Fatalf("read_file output missing content: %q", readRes.ForLLM)
	}
}

func TestEditFileTool_WithoutProtectedPathsKeepsLegacyBehavior(t *testing.T) {
	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, "memory"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(ws, "memory", "MEMORY.md")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	tool := NewEditFileTool(ws, true)
	res := tool.Execute(context.Background(), map[string]any{
		"path":     "memory/MEMORY.md",
		"new_text": "edited freely",
	})
	if res.IsError {
		t.Fatalf("legacy edit_file refused without protected paths: %s", res.ForLLM)
	}
	if data, _ := os.ReadFile(path); string(data) != "edited freely" {
		t.Fatalf("file content = %q", string(data))
	}
}
