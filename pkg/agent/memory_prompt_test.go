package agent

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func writeWorkspaceFile(t *testing.T, ws, rel, content string) {
	t.Helper()
	path := filepath.Join(ws, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func todayDailyNoteRel() string {
	date := time.Now().Format("20060102")
	return "memory/" + date[:6] + "/" + date + ".md"
}

func TestBoundedMemoryPromptRendersSectionsAndGuidance(t *testing.T) {
	ws := t.TempDir()
	writeWorkspaceFile(t, ws, "memory/MEMORY.md", "User prefers concise answers\n§\nProject uses Go 1.25\n")
	writeWorkspaceFile(t, ws, "USER.md", "Name: Kominfo\n§\nLikes tea\n")

	cb := NewContextBuilder(ws).WithMemoryConfig(MemoryPromptConfig{
		Enabled:      true,
		ToolEnabled:  true,
		MaxChars:     2200,
		UserMaxChars: 1375,
	})
	prompt := cb.BuildSystemPrompt()

	for _, want := range []string{
		"Long-term Memory (`memory/MEMORY.md`)",
		"/2200 chars",
		"User prefers concise answers",
		"Project uses Go 1.25",
		"User Profile (`USER.md`)",
		"/1375 chars",
		"Name: Kominfo",
		"Likes tea",
		"Save: durable user preferences",
		"Skip: small talk",
		"Consolidate entries",
		"80%",
		"`memory` tool",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("bounded prompt missing %q", want)
		}
	}

	bootstrap := cb.LoadBootstrapFiles()
	if strings.Contains(bootstrap, "Likes tea") || strings.Contains(bootstrap, "## USER.md") {
		t.Fatalf("USER.md should render from the bounded store, not bootstrap: %q", bootstrap)
	}
	if wp, _ := filepath.Abs(ws); strings.Contains(prompt, "update "+wp+"/memory/MEMORY.md") {
		t.Fatalf("legacy free-form memory write rule should be removed while enabled")
	}
}

func TestBoundedMemoryPromptDoesNotNameDisabledTool(t *testing.T) {
	ws := t.TempDir()
	// Over budget legacy file to exercise the overflow note too.
	writeWorkspaceFile(t, ws, "memory/MEMORY.md", strings.Repeat("a", 50))
	writeWorkspaceFile(t, ws, "USER.md", "Name: Kominfo\n")

	cb := NewContextBuilder(ws).WithMemoryConfig(MemoryPromptConfig{
		Enabled:      true,
		ToolEnabled:  false,
		MaxChars:     20,
		UserMaxChars: 1375,
	})
	rendered := cb.memory.GetBoundedMemoryContext("", 20, 1375)
	prompt := cb.BuildSystemPrompt()

	for name, text := range map[string]string{"rendered": rendered, "prompt": prompt} {
		if strings.Contains(text, "`memory` tool") || strings.Contains(text, "memory tool") {
			t.Fatalf("%s names the disabled memory tool", name)
		}
		if regexp.MustCompile("(?i)\\bmemory\\b[^\\n]{0,10}\\btool\\b").MatchString(text) {
			t.Fatalf("%s matches disabled tool mention", name)
		}
	}
	if strings.Contains(prompt, "`memory`") {
		t.Fatalf("prompt has backticked `memory` while the tool is disabled")
	}
	if !strings.Contains(prompt, "over budget by 30 characters") {
		t.Fatalf("over-budget note missing from prompt")
	}
}

func TestMemoryPromptDisabledPreservesLegacyOutput(t *testing.T) {
	ws := t.TempDir()
	writeWorkspaceFile(t, ws, "memory/MEMORY.md", "# Long-term Memory\n\nfree form legacy fact")
	writeWorkspaceFile(t, ws, "USER.md", "# User\nlegacy user profile")
	writeWorkspaceFile(t, ws, todayDailyNoteRel(), "# today\nlegacy daily note body")

	cb := NewContextBuilder(ws)
	prompt := cb.BuildSystemPrompt()
	bootstrap := cb.LoadBootstrapFiles()
	wp, _ := filepath.Abs(ws)

	for _, want := range []string{
		"## Long-term Memory",
		"free form legacy fact",
		"## Recent Daily Notes",
		"legacy daily note body",
		"## USER.md",
		"legacy user profile",
		"update " + wp + "/memory/MEMORY.md",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("legacy prompt missing %q", want)
		}
	}
	if !strings.Contains(bootstrap, "legacy user profile") {
		t.Fatalf("legacy bootstrap missing USER.md content")
	}
	if strings.Contains(prompt, "(`memory/MEMORY.md`)") || strings.Contains(prompt, "Memory guidance") {
		t.Fatalf("legacy prompt contains bounded memory markers")
	}

	// Explicitly disabled config must behave identically to the default.
	disabled := NewContextBuilder(ws).WithMemoryConfig(MemoryPromptConfig{Enabled: false}).BuildSystemPrompt()
	if disabled != prompt {
		t.Fatalf("WithMemoryConfig(Enabled:false) changed prompt output")
	}
}

func TestBoundedMemoryPromptOmitsDailyNotes(t *testing.T) {
	ws := t.TempDir()
	writeWorkspaceFile(t, ws, "memory/MEMORY.md", "bounded entry")
	writeWorkspaceFile(t, ws, "USER.md", "user entry")
	writeWorkspaceFile(t, ws, todayDailyNoteRel(), "# today\nephemeral daily body")

	cb := NewContextBuilder(ws).WithMemoryConfig(MemoryPromptConfig{
		Enabled:      true,
		ToolEnabled:  true,
		MaxChars:     2200,
		UserMaxChars: 1375,
	})
	prompt := cb.BuildSystemPrompt()
	if strings.Contains(prompt, "ephemeral daily body") || strings.Contains(prompt, "Recent Daily Notes") {
		t.Fatalf("daily notes were injected into bounded prompt")
	}
	if !strings.Contains(prompt, "memory/YYYYMM/YYYYMMDD.md") {
		t.Fatalf("daily note path listing should remain in workspace section")
	}
}

func TestBoundedMemoryPromptClipsOverBudgetLegacyFile(t *testing.T) {
	ws := t.TempDir()
	writeWorkspaceFile(t, ws, "memory/MEMORY.md", strings.Repeat("a", 50))
	writeWorkspaceFile(t, ws, "USER.md", "user entry")

	cb := NewContextBuilder(ws).WithMemoryConfig(MemoryPromptConfig{
		Enabled:      true,
		ToolEnabled:  true,
		MaxChars:     20,
		UserMaxChars: 1375,
	})
	prompt := cb.BuildSystemPrompt()
	if !strings.Contains(prompt, strings.Repeat("a", 20)) {
		t.Fatalf("bounded prompt missing the first 20 budgeted runes")
	}
	if strings.Contains(prompt, strings.Repeat("a", 21)) {
		t.Fatalf("bounded prompt rendered more than the 20-character budget")
	}
	for _, want := range []string{
		"over budget by 30 characters",
		"20-character budget",
		"30 characters omitted",
		"`memory` tool",
		"use read_file for the full file",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("over-budget prompt missing %q", want)
		}
	}
}

func TestBoundedMemoryContextEmptyStores(t *testing.T) {
	ws := t.TempDir()
	ms := NewMemoryStore(ws)
	out := ms.GetBoundedMemoryContext("memory", 2200, 1375)
	for _, want := range []string{
		"Long-term Memory (`memory/MEMORY.md`) [0% — 0/2200 chars]",
		"(no entries)",
		"User Profile (`USER.md`) [0% — 0/1375 chars]",
		"Memory guidance",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("empty bounded context missing %q in %q", want, out)
		}
	}
}
