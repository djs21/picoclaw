package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sipeed/picoclaw/pkg/config"
)

func memoryTestConfig(ws string) *config.Config {
	cfg := config.DefaultConfig()
	cfg.Agents.Defaults.Workspace = ws
	cfg.Agents.Defaults.ModelName = "test-model"
	return cfg
}

func TestNewAgentInstance_MemoryToolRegisteredWhenEnabled(t *testing.T) {
	ws := t.TempDir()
	cfg := memoryTestConfig(ws)
	agent := NewAgentInstance(nil, &cfg.Agents.Defaults, cfg, &mockProvider{})

	if !agent.Tools.HasRegistered("memory") {
		t.Fatal("memory tool not registered when tools.memory.enabled is true")
	}
	prompt := agent.ContextBuilder.BuildSystemPrompt()
	for _, want := range []string{
		"Long-term Memory (`memory/MEMORY.md`)",
		"User Profile (`USER.md`)",
		"`memory` tool",
		"Memory guidance",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("enabled prompt missing %q", want)
		}
	}
	if wp, _ := filepath.Abs(ws); strings.Contains(prompt, "update "+wp+"/memory/MEMORY.md") {
		t.Fatal("legacy memory write rule still present while enabled")
	}

	memTool, ok := agent.Tools.Get("memory")
	if !ok {
		t.Fatal("memory tool not retrievable")
	}
	res := memTool.Execute(context.Background(), map[string]any{
		"target": "memory",
		"operations": []any{
			map[string]any{"action": "add", "content": "User prefers concise answers"},
		},
	})
	if res.IsError {
		t.Fatalf("memory tool execute error: %s", res.ForLLM)
	}
	data, err := os.ReadFile(filepath.Join(ws, "memory", "MEMORY.md"))
	if err != nil || !strings.Contains(string(data), "User prefers concise answers") {
		t.Fatalf("MEMORY.md = %q, err = %v", string(data), err)
	}
}

func TestNewAgentInstance_MemoryToolDisabledKeepsLegacy(t *testing.T) {
	ws := t.TempDir()
	writeWorkspaceFile(t, ws, "memory/MEMORY.md", "# Long-term Memory\n\nlegacy fact")
	writeWorkspaceFile(t, ws, "USER.md", "# User\nlegacy profile")
	writeWorkspaceFile(t, ws, todayDailyNoteRel(), "# today\nlegacy daily")

	cfg := memoryTestConfig(ws)
	cfg.Tools.Memory.Enabled = false
	agent := NewAgentInstance(nil, &cfg.Agents.Defaults, cfg, &mockProvider{})

	if agent.Tools.HasRegistered("memory") {
		t.Fatal("memory tool registered while disabled")
	}
	prompt := agent.ContextBuilder.BuildSystemPrompt()
	for _, want := range []string{
		"## Long-term Memory",
		"legacy fact",
		"## Recent Daily Notes",
		"legacy daily",
		"## USER.md",
		"legacy profile",
		"update ",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("disabled prompt missing legacy marker %q", want)
		}
	}
	if strings.Contains(prompt, "Memory guidance") || strings.Contains(prompt, "(`memory/MEMORY.md`)") {
		t.Fatal("disabled prompt contains bounded memory markers")
	}
}

func TestNewAgentInstance_MemoryToolLazyLoadingHidden(t *testing.T) {
	ws := t.TempDir()
	cfg := memoryTestConfig(ws)
	cfg.Tools.LazyLoading.Enabled = true
	cfg.Tools.Memory.Enabled = true
	agent := NewAgentInstance(nil, &cfg.Agents.Defaults, cfg, &mockProvider{})

	if !agent.Tools.HasRegistered("memory") {
		t.Fatal("lazy-loaded memory tool not registered")
	}
	found := false
	for _, doc := range agent.Tools.SnapshotManifest() {
		if doc.Name == "memory" {
			found = true
		}
	}
	if !found {
		t.Fatal("lazy-loaded memory tool missing from deferred manifest")
	}
	if _, visible := agent.Tools.Get("memory"); visible {
		t.Fatal("lazy-loaded memory tool should be hidden, not visible in Get")
	}
}

func TestNewAgentInstance_EditFileGuardFollowsMemoryEnabled(t *testing.T) {
	ws := t.TempDir()
	writeWorkspaceFile(t, ws, "memory/MEMORY.md", "original memory")
	writeWorkspaceFile(t, ws, "USER.md", "original user")
	writeWorkspaceFile(t, ws, "memory/notes.md", "sibling notes")

	cfg := memoryTestConfig(ws)
	cfg.Tools.EditFile.Enabled = true
	cfg.Tools.ReadFile.Enabled = true
	agent := NewAgentInstance(nil, &cfg.Agents.Defaults, cfg, &mockProvider{})

	editTool, ok := agent.Tools.Get("edit_file")
	if !ok {
		t.Fatal("edit_file not registered")
	}
	for _, rel := range []string{"memory/MEMORY.md", "USER.md"} {
		res := editTool.Execute(context.Background(), map[string]any{
			"path":     rel,
			"new_text": "hacked",
		})
		if !res.IsError || !strings.Contains(strings.ToLower(res.ForLLM), "memory") {
			t.Fatalf("edit_file on %s = error:%v %q, want refusal naming memory tool", rel, res.IsError, res.ForLLM)
		}
	}
	if data, _ := os.ReadFile(filepath.Join(ws, "memory", "MEMORY.md")); string(data) != "original memory" {
		t.Fatalf("MEMORY.md changed while guarded: %q", string(data))
	}
	if res := editTool.Execute(context.Background(), map[string]any{
		"path":     "memory/notes.md",
		"old_text": "sibling",
		"new_text": "updated",
	}); res.IsError {
		t.Fatalf("sibling edit refused: %s", res.ForLLM)
	}
	readTool, ok := agent.Tools.Get("read_file")
	if !ok {
		t.Fatal("read_file not registered")
	}
	if res := readTool.Execute(context.Background(), map[string]any{"path": "memory/MEMORY.md"}); res.IsError || !strings.Contains(res.ForLLM, "original memory") {
		t.Fatalf("read_file on managed path failed: %v %q", res.IsError, res.ForLLM)
	}

	// Disabled memory lifts the guard.
	cfgDisabled := memoryTestConfig(ws)
	cfgDisabled.Tools.EditFile.Enabled = true
	cfgDisabled.Tools.Memory.Enabled = false
	agentDisabled := NewAgentInstance(nil, &cfgDisabled.Agents.Defaults, cfgDisabled, &mockProvider{})
	editDisabled, ok := agentDisabled.Tools.Get("edit_file")
	if !ok {
		t.Fatal("edit_file not registered when memory disabled")
	}
	if res := editDisabled.Execute(context.Background(), map[string]any{
		"path":     "USER.md",
		"new_text": "edited while disabled",
	}); res.IsError {
		t.Fatalf("edit_file on USER.md refused while memory disabled: %s", res.ForLLM)
	}
	if data, _ := os.ReadFile(filepath.Join(ws, "USER.md")); string(data) != "edited while disabled" {
		t.Fatalf("USER.md = %q", string(data))
	}
}
