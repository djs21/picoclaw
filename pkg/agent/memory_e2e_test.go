package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// End-to-end acceptance for curated workspace memory: over-budget legacy file
// clipped in the prompt, actionable rejection, successful consolidation batch,
// audited restore, and the edit_file guard.
func TestCuratedMemoryEndToEndScenario(t *testing.T) {
	ws := t.TempDir()
	legacy := strings.Repeat("x", 50) + "\n"
	memoryPath := filepath.Join(ws, "memory", "MEMORY.md")
	writeWorkspaceFile(t, ws, "memory/MEMORY.md", legacy)
	writeWorkspaceFile(t, ws, "USER.md", "profile legacy\n")
	original, err := os.ReadFile(memoryPath)
	if err != nil {
		t.Fatal(err)
	}

	cfg := memoryTestConfig(ws)
	cfg.Memory.MaxChars = 20
	cfg.Memory.UserMaxChars = 1375
	cfg.Tools.EditFile.Enabled = true
	agent := NewAgentInstance(nil, &cfg.Agents.Defaults, cfg, &mockProvider{})

	// 1. Prompt clips over-budget legacy content with an overflow note.
	prompt := agent.ContextBuilder.BuildSystemPrompt()
	if !strings.Contains(prompt, strings.Repeat("x", 20)) || strings.Contains(prompt, strings.Repeat("x", 21)) {
		t.Fatal("prompt did not clip legacy memory to the 20-rune budget")
	}
	for _, want := range []string{"over budget by 30 characters", "`memory` tool", "use read_file for the full file"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("over-budget prompt missing %q", want)
		}
	}

	memTool, ok := agent.Tools.Get("memory")
	if !ok {
		t.Fatal("memory tool not registered")
	}

	// 2. Add is rejected with exact characters to free and current entries.
	res := memTool.Execute(context.Background(), map[string]any{
		"target": "memory",
		"operations": []any{
			map[string]any{"action": "add", "content": "small entry"},
		},
	})
	if !res.IsError {
		t.Fatal("over-budget add succeeded")
	}
	for _, want := range []string{"over budget", "64/20", "free at least 44 characters", strings.Repeat("x", 50)} {
		if !strings.Contains(res.ForLLM, want) {
			t.Fatalf("rejection %q missing %q", res.ForLLM, want)
		}
	}
	if data, _ := os.ReadFile(memoryPath); string(data) != string(original) {
		t.Fatalf("rejected add changed MEMORY.md")
	}

	// 3. Consolidation batch succeeds and the prompt fits the budget.
	res = memTool.Execute(context.Background(), map[string]any{
		"target": "memory",
		"operations": []any{
			map[string]any{"action": "remove", "old_text": "xxxx"},
			map[string]any{"action": "add", "content": "consolidated note"},
		},
	})
	if res.IsError {
		t.Fatalf("consolidation batch failed: %s", res.ForLLM)
	}
	data, err := os.ReadFile(memoryPath)
	if err != nil || !strings.Contains(string(data), "consolidated note") {
		t.Fatalf("MEMORY.md after consolidation = %q, err=%v", string(data), err)
	}
	prompt = agent.ContextBuilder.BuildSystemPrompt()
	if strings.Contains(prompt, "over budget by") || !strings.Contains(prompt, "consolidated note") {
		t.Fatal("prompt still reports overflow or missing consolidated entry")
	}

	// 4. Restore returns the previous raw file content and is audited.
	res = memTool.Execute(context.Background(), map[string]any{
		"target":     "memory",
		"operations": []any{map[string]any{"action": "restore"}},
	})
	if res.IsError {
		t.Fatalf("restore failed: %s", res.ForLLM)
	}
	if data, _ := os.ReadFile(memoryPath); string(data) != string(original) {
		t.Fatalf("restored content = %q, want original %q", string(data), string(original))
	}
	audit, err := os.ReadFile(filepath.Join(ws, "memory", "memory_audit.jsonl"))
	if err != nil || !strings.Contains(string(audit), `"restore":1`) {
		t.Fatalf("audit missing restore record: %v %q", err, string(audit))
	}
	prompt = agent.ContextBuilder.BuildSystemPrompt()
	if !strings.Contains(prompt, "over budget by 30 characters") {
		t.Fatal("restored over-budget file is not clipped in the prompt")
	}

	// 5. edit_file refuses the managed path while the feature is enabled.
	editTool, ok := agent.Tools.Get("edit_file")
	if !ok {
		t.Fatal("edit_file not registered")
	}
	res = editTool.Execute(context.Background(), map[string]any{
		"path":     "memory/MEMORY.md",
		"new_text": "hacked",
	})
	if !res.IsError || !strings.Contains(strings.ToLower(res.ForLLM), "memory") {
		t.Fatalf("edit_file on managed path = %q, want refusal naming memory tool", res.ForLLM)
	}
	if data, _ := os.ReadFile(memoryPath); string(data) != string(original) {
		t.Fatalf("edit_file modified managed memory file")
	}
}

// Disabled regression: with tools.memory.enabled=false, prompt and edit
// behavior match the legacy builder and fixture exactly.
func TestCuratedMemoryDisabledMatchesLegacyFixture(t *testing.T) {
	ws := t.TempDir()
	writeWorkspaceFile(t, ws, "memory/MEMORY.md", "# Long-term Memory\n\nlegacy fact")
	writeWorkspaceFile(t, ws, "USER.md", "# User\nlegacy profile")
	writeWorkspaceFile(t, ws, todayDailyNoteRel(), "# today\nlegacy daily")

	cfg := memoryTestConfig(ws)
	cfg.Tools.Memory.Enabled = false
	cfg.Tools.EditFile.Enabled = true
	agent := NewAgentInstance(nil, &cfg.Agents.Defaults, cfg, &mockProvider{})

	legacyPrompt := NewContextBuilder(ws).BuildSystemPrompt()
	if got := agent.ContextBuilder.BuildSystemPrompt(); got != legacyPrompt {
		t.Fatalf("disabled instance prompt differs from legacy builder")
	}
	for _, want := range []string{
		"## Long-term Memory\n\n# Long-term Memory\n\nlegacy fact",
		"## Recent Daily Notes\n\n# today\nlegacy daily",
		"## USER.md\n\n# User\nlegacy profile",
		"**Memory** - When interacting with me if something seems memorable, update ",
	} {
		if !strings.Contains(legacyPrompt, want) {
			t.Fatalf("legacy fixture missing %q", want)
		}
	}
	if agent.Tools.HasRegistered("memory") {
		t.Fatal("memory tool registered while disabled")
	}
	editTool, ok := agent.Tools.Get("edit_file")
	if !ok {
		t.Fatal("edit_file not registered")
	}
	if res := editTool.Execute(context.Background(), map[string]any{
		"path":     "memory/MEMORY.md",
		"new_text": "legacy edit allowed",
	}); res.IsError {
		t.Fatalf("edit_file refused while memory disabled: %s", res.ForLLM)
	}
	if data, _ := os.ReadFile(filepath.Join(ws, "memory", "MEMORY.md")); string(data) != "legacy edit allowed" {
		t.Fatalf("MEMORY.md = %q", string(data))
	}
}
