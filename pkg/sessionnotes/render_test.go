package sessionnotes

import (
	"strings"
	"testing"
)

func obsFixture(n int) []Observation {
	out := make([]Observation, 0, n)
	for i := 0; i < n; i++ {
		content := "observation number " + strings.Repeat("x", i)
		out = append(out, Observation{
			ID:            ObservationID("ws:1", content, []int{i + 1}),
			Content:       content,
			SourceIndices: []int{i + 1},
		})
	}
	return out
}

func TestRenderNotebookSectionDeterministicAndChronological(t *testing.T) {
	obs := obsFixture(8)
	budget := 140
	got := RenderNotebookSection(obs, budget)
	if got == "" {
		t.Fatal("RenderNotebookSection returned empty")
	}
	if got2 := RenderNotebookSection(obs, budget); got2 != got {
		t.Fatal("RenderNotebookSection not deterministic")
	}
	if !strings.HasPrefix(got, "## Session Notebook") {
		t.Fatalf("missing header: %q", got)
	}
	if !strings.Contains(got, "vcc_recall") || !strings.Contains(got, "most recent") {
		t.Fatalf("missing preamble guidance: %q", got)
	}
	// Newest observations are selected, rendered chronologically.
	newest := "[" + obs[7].ID + "] #8 " + obs[7].Content
	if !strings.Contains(got, newest) {
		t.Fatalf("newest observation missing: %q", got)
	}
	if strings.Contains(got, "["+obs[0].ID+"]") {
		t.Fatalf("oldest observation should have been omitted for budget: %q", got)
	}
	if !strings.Contains(got, "older observations omitted") {
		t.Fatalf("missing omitted note: %q", got)
	}
	lastPos := -1
	for i, o := range obs {
		pos := strings.Index(got, "["+o.ID+"]")
		if pos < 0 {
			continue
		}
		if pos < lastPos {
			t.Fatalf("observation #%d rendered out of chronological order: %q", i, got)
		}
		lastPos = pos
	}
}

func TestRenderNotebookSectionMultiSourceAndTinyBudget(t *testing.T) {
	obs := []Observation{{ID: "a1b2c3d4e5f6", Content: "multi source", SourceIndices: []int{12, 15}}}
	got := RenderNotebookSection(obs, 120)
	if !strings.Contains(got, "[a1b2c3d4e5f6] #12,#15 multi source") {
		t.Fatalf("multi-source line missing: %q", got)
	}
	if strings.Contains(got, "older observations omitted") {
		t.Fatalf("unexpected omitted note: %q", got)
	}
	if RenderNotebookSection(obs, MinMemoryBudgetTokens-1) != "" {
		t.Fatal("tiny budget should omit notebook section")
	}
}

func TestSummarySplitJoinAndBudgets(t *testing.T) {
	joined := JoinSummary("## Session Notebook\n\nmemory part", "vcc part")
	if joined != "## Session Notebook\n\nmemory part"+Separator+"vcc part" {
		t.Fatalf("JoinSummary = %q", joined)
	}
	if got := JoinSummary("", "vcc part"); got != "vcc part" {
		t.Fatalf("JoinSummary empty memory = %q", got)
	}
	if got := JoinSummary("memory part", ""); got != "memory part" {
		t.Fatalf("JoinSummary empty vcc = %q", got)
	}
	mem, vccPart, ok := SplitSummary(joined)
	if !ok || mem != "## Session Notebook\n\nmemory part" || vccPart != "vcc part" {
		t.Fatalf("SplitSummary = %q, %q, %v", mem, vccPart, ok)
	}
	mem, vccPart, ok = SplitSummary("plain summary")
	if ok || mem != "" || vccPart != "plain summary" {
		t.Fatalf("SplitSummary plain = %q, %q, %v", mem, vccPart, ok)
	}

	if got := VCCBudget(1000, 0.4); got != 400 {
		t.Fatalf("VCCBudget = %d, want 400", got)
	}
	if got := MemoryBudget(1000, 100); got != 880 {
		t.Fatalf("MemoryBudget = %d, want 880", got)
	}
	if got := MemoryBudget(100, 90); got != -10 {
		t.Fatalf("MemoryBudget negative = %d, want -10", got)
	}
}
