package vcc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeRecallFixture(t *testing.T, lines ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "session.jsonl")
	content := strings.Join(lines, "\n") + "\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	return path
}

func TestLoadEntries_SkipsCorruptAndEmptyPreservesIndex(t *testing.T) {
	path := writeRecallFixture(t,
		`{"role":"user","content":"first message"}`,
		``,
		`{not valid json`,
		`{"role":"assistant","content":"fourth line"}`,
	)

	entries, skipped, err := LoadEntries(path)
	if err != nil {
		t.Fatalf("LoadEntries: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(entries))
	}
	if entries[0].Index != 0 || entries[1].Index != 3 {
		t.Fatalf("expected indices [0, 3], got [%d, %d]", entries[0].Index, entries[1].Index)
	}
	if len(skipped) != 2 || skipped[0] != 1 || skipped[1] != 2 {
		t.Fatalf("expected skipped [1, 2], got %v", skipped)
	}
}

func TestRecall_BM25ORRankingAndFloorPruning(t *testing.T) {
	path := writeRecallFixture(t,
		`{"role":"user","content":"auth token refresh"}`,
		`{"role":"assistant","content":"auth token refresh token refresh"}`,
		`{"role":"user","content":"unrelated filler message with many extra words one two three four five six seven eight nine ten"}`,
	)

	out, err := Recall(path, RecallRequest{Query: "auth token"})
	if err != nil {
		t.Fatalf("Recall: %v", err)
	}
	if !strings.Contains(out, "[#0]") || !strings.Contains(out, "[#1]") {
		t.Fatalf("expected #0 and #1 in results, got:\n%s", out)
	}
	if strings.Contains(out, "[#2]") {
		t.Fatalf("did not expect unrelated #2 in results, got:\n%s", out)
	}
}

func TestRecall_RegexAndKeywordFallback(t *testing.T) {
	path := writeRecallFixture(t,
		`{"role":"user","content":"error code E404 on login"}`,
		`{"role":"assistant","content":"checking auth handler"}`,
	)

	// Regex match
	outRegex, err := Recall(path, RecallRequest{Query: `E\d{3}`})
	if err != nil {
		t.Fatalf("Recall regex: %v", err)
	}
	if !strings.Contains(outRegex, "Search (regex)") || !strings.Contains(outRegex, "[#0]") {
		t.Fatalf("expected regex match for #0, got:\n%s", outRegex)
	}

	// Regex with no match falls back to keyword OR-ranking
	outFallback, err := Recall(path, RecallRequest{Query: `login nonexistent_xyz`})
	if err != nil {
		t.Fatalf("Recall fallback: %v", err)
	}
	if !strings.Contains(outFallback, "Search (keyword)") || !strings.Contains(outFallback, "[#0]") {
		t.Fatalf("expected keyword fallback match for #0, got:\n%s", outFallback)
	}
}

func TestRecall_PageOutOfRangeAndUnusedArgs(t *testing.T) {
	path := writeRecallFixture(t,
		`{"role":"user","content":"alpha"}`,
		`{"role":"assistant","content":"beta"}`,
	)

	out, err := Recall(path, RecallRequest{Range: []int{0, 1}, Page: 9})
	if err != nil {
		t.Fatalf("Recall: %v", err)
	}
	if !strings.Contains(out, "out of range") || !strings.Contains(out, "1..1") {
		t.Fatalf("expected page out of range guidance, got:\n%s", out)
	}

	outExpand, err := Recall(path, RecallRequest{Expand: []int{0}, Page: 2})
	if err != nil {
		t.Fatalf("Recall expand: %v", err)
	}
	if !strings.Contains(outExpand, "unused arguments") || !strings.Contains(outExpand, "page") {
		t.Fatalf("expected unused argument 'page' noted, got:\n%s", outExpand)
	}
}

func TestRecall_ExpandFullTextVsClippedSummary(t *testing.T) {
	longText := strings.Repeat("a", 500) + "TAIL_MARKER"
	path := writeRecallFixture(t,
		`{"role":"user","content":"`+longText+`"}`,
	)

	recentOut, err := Recall(path, RecallRequest{})
	if err != nil {
		t.Fatalf("Recall recent: %v", err)
	}
	if strings.Contains(recentOut, "TAIL_MARKER") {
		t.Fatalf("expected recent summary to clip long text")
	}

	expandOut, err := Recall(path, RecallRequest{Expand: []int{0}})
	if err != nil {
		t.Fatalf("Recall expand: %v", err)
	}
	if !strings.Contains(expandOut, "TAIL_MARKER") {
		t.Fatalf("expected expand to include full untruncated text")
	}
}

func TestRecall_TouchedAggregation(t *testing.T) {
	path := writeRecallFixture(t,
		`{"role":"assistant","content":"","tool_calls":[{"function":{"name":"edit_file","arguments":"{\"path\":\"b.go\"}"}}]}`,
		`{"role":"assistant","content":"","tool_calls":[{"function":{"name":"read_file","arguments":"{\"file_path\":\"a.go\"}"}}]}`,
		`{"role":"assistant","content":"","tool_calls":[{"function":{"name":"edit_file","arguments":"{\"path\":\"b.go\"}"}}]}`,
	)

	out, err := Recall(path, RecallRequest{Mode: "touched"})
	if err != nil {
		t.Fatalf("Recall touched: %v", err)
	}
	if !strings.Contains(out, "- a.go (#1)") || !strings.Contains(out, "- b.go (#0, #2)") {
		t.Fatalf("unexpected touched output:\n%s", out)
	}
}

func TestRecall_ClipsAt50KBAndDeterministic(t *testing.T) {
	huge := strings.Repeat("x", 60*1024)
	path := writeRecallFixture(t,
		`{"role":"user","content":"`+huge+`"}`,
	)

	out1, err := Recall(path, RecallRequest{Expand: []int{0}})
	if err != nil {
		t.Fatalf("Recall 1: %v", err)
	}
	out2, err := Recall(path, RecallRequest{Expand: []int{0}})
	if err != nil {
		t.Fatalf("Recall 2: %v", err)
	}

	if out1 != out2 {
		t.Fatal("expected byte-identical output across identical calls")
	}
	if len(out1) > maxRecallBytes {
		t.Fatalf("expected output <= %d bytes, got %d", maxRecallBytes, len(out1))
	}
	if !strings.HasPrefix(out1, "[WARNING: output clipped to 50 KB limit]") {
		t.Fatalf("expected clip warning on first line, got: %q", out1[:80])
	}
}
