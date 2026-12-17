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
