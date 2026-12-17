package agentmemory_test

import (
	"strings"
	"testing"

	"github.com/sipeed/picoclaw/pkg/agentmemory"
)

func TestRenderSectionHeaderAndEntries(t *testing.T) {
	doc := &agentmemory.Document{
		Target:   agentmemory.TargetMemory,
		Entries:  []string{"User prefers concise answers"},
		MaxChars: 100,
	}
	out := agentmemory.RenderSection(doc, "memory")
	if !strings.Contains(out, "Long-term Memory") {
		t.Fatalf("section missing title:\n%s", out)
	}
	if !strings.Contains(out, "memory/MEMORY.md") {
		t.Fatalf("section missing path:\n%s", out)
	}
	if !strings.Contains(out, "28% — 28/100 chars") {
		t.Fatalf("section missing usage header (want 28%% — 28/100 chars):\n%s", out)
	}
	if !strings.Contains(out, "User prefers concise answers") {
		t.Fatalf("section missing entry:\n%s", out)
	}

	userDoc := &agentmemory.Document{
		Target:   agentmemory.TargetUser,
		Entries:  []string{"Name: Kominfo"},
		MaxChars: 1375,
	}
	uout := agentmemory.RenderSection(userDoc, "memory")
	if !strings.Contains(uout, "User Profile") || !strings.Contains(uout, "`USER.md`") {
		t.Fatalf("user section header wrong:\n%s", uout)
	}
	if !strings.Contains(uout, "0% — 13/1375 chars") {
		t.Fatalf("user percent wrong:\n%s", uout)
	}
}

func TestRenderSectionEmpty(t *testing.T) {
	doc := &agentmemory.Document{Target: agentmemory.TargetMemory, MaxChars: 2200}
	out := agentmemory.RenderSection(doc, "memory")
	if !strings.Contains(out, "0% — 0/2200 chars") {
		t.Fatalf("empty header wrong:\n%s", out)
	}
	if !strings.Contains(out, "(no entries)") {
		t.Fatalf("empty marker missing:\n%s", out)
	}
}

func TestRenderSectionClipsOverBudgetWithNote(t *testing.T) {
	content := strings.Repeat("a", 50)
	doc := &agentmemory.Document{
		Target:   agentmemory.TargetMemory,
		Entries:  []string{content},
		MaxChars: 20,
		Legacy:   true,
	}
	withTool := agentmemory.RenderSection(doc, "memory")
	if !strings.Contains(withTool, strings.Repeat("a", 20)) {
		t.Fatalf("clipped render missing the first 20 runes:\n%s", withTool)
	}
	if strings.Contains(withTool, strings.Repeat("a", 21)) {
		t.Fatalf("clipped render kept more than the budgeted runes:\n%s", withTool)
	}
	for _, want := range []string{"over", "30", "read_file", "`memory` tool"} {
		if !strings.Contains(withTool, want) {
			t.Fatalf("overflow note missing %q:\n%s", want, withTool)
		}
	}

	noTool := agentmemory.RenderSection(doc, "")
	if strings.Contains(noTool, "`memory` tool") {
		t.Fatalf("disabled tool was named in overflow note:\n%s", noTool)
	}
	for _, want := range []string{"over", "30", "read_file"} {
		if !strings.Contains(noTool, want) {
			t.Fatalf("overflow note missing %q:\n%s", want, noTool)
		}
	}
}

func TestRenderGuidanceGatesToolName(t *testing.T) {
	on := agentmemory.RenderGuidance("memory")
	for _, want := range []string{"`memory` tool", "80%", "Save", "Skip", "patch", "restore"} {
		if !strings.Contains(on, want) {
			t.Fatalf("guidance missing %q:\n%s", want, on)
		}
	}
	off := agentmemory.RenderGuidance("")
	if strings.Contains(off, "`memory` tool") {
		t.Fatalf("disabled tool named in guidance:\n%s", off)
	}
	for _, want := range []string{"80%", "Save", "Skip"} {
		if !strings.Contains(off, want) {
			t.Fatalf("guidance missing %q:\n%s", want, off)
		}
	}
}
