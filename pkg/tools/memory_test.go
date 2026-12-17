package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMemoryToolMetadata(t *testing.T) {
	tool := NewMemoryTool(t.TempDir(), 0, 0)
	if tool.Name() != "memory" {
		t.Fatalf("Name() = %q, want memory", tool.Name())
	}
	params := tool.Parameters()
	props, _ := params["properties"].(map[string]any)
	target, _ := props["target"].(map[string]any)
	if target == nil {
		t.Fatalf("parameters missing target property: %#v", params)
	}
	ops, _ := props["operations"].(map[string]any)
	if ops == nil {
		t.Fatalf("parameters missing operations property: %#v", params)
	}
	items, _ := ops["items"].(map[string]any)
	itemProps, _ := items["properties"].(map[string]any)
	action, _ := itemProps["action"].(map[string]any)
	enum, _ := action["enum"].([]string)
	for _, want := range []string{"add", "patch", "remove", "restore"} {
		found := false
		for _, got := range enum {
			if got == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("action enum %#v missing %q", enum, want)
		}
	}
}

func TestMemoryToolArgumentValidation(t *testing.T) {
	ws := t.TempDir()
	tool := NewMemoryTool(ws, 0, 0)
	ctx := context.Background()

	cases := []struct {
		name string
		args map[string]any
		want string
	}{
		{"missing target", map[string]any{"operations": []any{map[string]any{"action": "add", "content": "x"}}}, "target"},
		{"unknown target", map[string]any{"target": "bogus", "operations": []any{map[string]any{"action": "add", "content": "x"}}}, "target"},
		{"missing operations", map[string]any{"target": "memory"}, "operations"},
		{"empty operations", map[string]any{"target": "memory", "operations": []any{}}, "operations"},
		{"operation not object", map[string]any{"target": "memory", "operations": []any{"add"}}, "operation"},
		{"unknown action", map[string]any{"target": "memory", "operations": []any{map[string]any{"action": "replace"}}}, "action"},
		{"add missing content", map[string]any{"target": "memory", "operations": []any{map[string]any{"action": "add"}}}, "content"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := tool.Execute(ctx, tc.args)
			if !res.IsError {
				t.Fatalf("IsError = false, want true (ForLLM: %s)", res.ForLLM)
			}
			if !strings.Contains(res.ForLLM, tc.want) {
				t.Fatalf("error %q missing %q", res.ForLLM, tc.want)
			}
		})
	}
	if _, err := os.Stat(filepath.Join(ws, "memory", "MEMORY.md")); err == nil {
		t.Fatalf("memory file was written on invalid arguments")
	}
}

func TestMemoryToolSuccessPaths(t *testing.T) {
	ws := t.TempDir()
	tool := NewMemoryTool(ws, 2200, 1375)
	ctx := context.Background()

	res := tool.Execute(ctx, map[string]any{
		"target": "memory",
		"operations": []any{
			map[string]any{"action": "add", "content": "User prefers concise answers"},
		},
	})
	if res.IsError {
		t.Fatalf("add error = %s", res.ForLLM)
	}
	if !strings.Contains(res.ForLLM, "updated") || !strings.Contains(res.ForLLM, "chars") {
		t.Fatalf("success summary missing usage: %q", res.ForLLM)
	}
	if !strings.Contains(res.ForLLM, "User prefers concise answers") {
		t.Fatalf("success summary missing entry: %q", res.ForLLM)
	}
	if !res.Silent {
		t.Fatalf("Silent = false, want true")
	}

	res = tool.Execute(ctx, map[string]any{
		"target": "memory",
		"operations": []any{
			map[string]any{"action": "patch", "old_text": "concise", "content": "short"},
		},
	})
	if res.IsError {
		t.Fatalf("patch error = %s", res.ForLLM)
	}
	if !strings.Contains(res.ForLLM, "User prefers short answers") {
		t.Fatalf("patch summary missing updated entry: %q", res.ForLLM)
	}

	data, err := os.ReadFile(filepath.Join(ws, "memory", "MEMORY.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "User prefers short answers") {
		t.Fatalf("MEMORY.md = %q", string(data))
	}

	res = tool.Execute(ctx, map[string]any{
		"target": "user",
		"operations": []any{
			map[string]any{"action": "add", "content": "Name: Kominfo"},
		},
	})
	if res.IsError {
		t.Fatalf("user add error = %s", res.ForLLM)
	}
	if data, err := os.ReadFile(filepath.Join(ws, "USER.md")); err != nil || !strings.Contains(string(data), "Name: Kominfo") {
		t.Fatalf("USER.md = %q, err = %v", string(data), err)
	}

	// Restore swaps back to the previous version of USER.md (empty file).
	res = tool.Execute(ctx, map[string]any{
		"target":     "user",
		"operations": []any{map[string]any{"action": "restore"}},
	})
	if res.IsError {
		t.Fatalf("restore error = %s", res.ForLLM)
	}
	if data, err := os.ReadFile(filepath.Join(ws, "USER.md")); err != nil || strings.TrimSpace(string(data)) != "" {
		t.Fatalf("USER.md after restore = %q, err = %v", string(data), err)
	}
}

func TestMemoryToolOverBudgetErrorPayload(t *testing.T) {
	ws := t.TempDir()
	tool := NewMemoryTool(ws, 20, 1375)
	ctx := context.Background()
	res := tool.Execute(ctx, map[string]any{
		"target": "memory",
		"operations": []any{
			map[string]any{"action": "add", "content": "1234567890"},
		},
	})
	if res.IsError {
		t.Fatalf("first add error = %s", res.ForLLM)
	}
	before, _ := os.ReadFile(filepath.Join(ws, "memory", "MEMORY.md"))

	res = tool.Execute(ctx, map[string]any{
		"target": "memory",
		"operations": []any{
			map[string]any{"action": "add", "content": "1234567890123"},
		},
	})
	if !res.IsError {
		t.Fatalf("over-budget IsError = false, want true")
	}
	for _, want := range []string{"free at least 6 characters", "1234567890", "20"} {
		if !strings.Contains(res.ForLLM, want) {
			t.Fatalf("over-budget error %q missing %q", res.ForLLM, want)
		}
	}
	after, _ := os.ReadFile(filepath.Join(ws, "memory", "MEMORY.md"))
	if string(after) != string(before) {
		t.Fatalf("file changed after over-budget error")
	}
}

func TestMemoryToolFailedBatchModifiesNoFile(t *testing.T) {
	ws := t.TempDir()
	tool := NewMemoryTool(ws, 0, 0)
	ctx := context.Background()
	res := tool.Execute(ctx, map[string]any{
		"target": "memory",
		"operations": []any{
			map[string]any{"action": "add", "content": "safe note"},
		},
	})
	if res.IsError {
		t.Fatalf("seed add error = %s", res.ForLLM)
	}
	before, _ := os.ReadFile(filepath.Join(ws, "memory", "MEMORY.md"))
	res = tool.Execute(ctx, map[string]any{
		"target": "memory",
		"operations": []any{
			map[string]any{"action": "add", "content": "safe note"},
		},
	})
	if !res.IsError {
		t.Fatalf("duplicate IsError = false, want true")
	}
	after, _ := os.ReadFile(filepath.Join(ws, "memory", "MEMORY.md"))
	if string(after) != string(before) {
		t.Fatalf("file changed after duplicate error")
	}
}
