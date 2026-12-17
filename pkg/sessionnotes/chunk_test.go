package sessionnotes

import (
	"strings"
	"testing"

	"github.com/sipeed/picoclaw/pkg/vcc"
)

func TestSelectChunkCoverageAndCap(t *testing.T) {
	entries := []vcc.Entry{
		{Index: 0, Role: "user", Text: "old covered"},
		{Index: 1, Role: "user", Text: "first uncovered"},
		{Index: 2, Role: "assistant", Text: "second uncovered"},
		{Index: 3, Role: "user", Text: "third uncovered"},
		{Index: 4, Role: "assistant", Text: "beyond cut"},
	}
	chunk, ok := SelectChunk(entries, 0, 2, 1500)
	if !ok {
		t.Fatal("SelectChunk returned no chunk")
	}
	if got, want := chunk.SourceIndices, []int{1, 2}; len(got) != len(want) || got[0] != 1 || got[1] != 2 {
		t.Fatalf("SourceIndices = %v, want %v", got, want)
	}
	if chunk.CoveredThrough != 2 {
		t.Fatalf("CoveredThrough = %d, want 2", chunk.CoveredThrough)
	}
	if !strings.Contains(chunk.Text, "[#1] user: first uncovered") || !strings.Contains(chunk.Text, "[#2] assistant: second uncovered") {
		t.Fatalf("chunk text = %q", chunk.Text)
	}
	if strings.Contains(chunk.Text, "old covered") || strings.Contains(chunk.Text, "beyond cut") {
		t.Fatalf("chunk leaked out-of-range entries: %q", chunk.Text)
	}

	if _, ok := SelectChunk(entries, 2, 2, 1500); ok {
		t.Fatal("covered up to cutEnd should return no chunk")
	}
	if _, ok := SelectChunk(entries, 4, 2, 1500); ok {
		t.Fatal("coverage > cutEnd should return no chunk")
	}
}

func TestSelectChunkTokenCapAndTruncation(t *testing.T) {
	entries := []vcc.Entry{
		{Index: 5, Role: "assistant", Text: strings.Repeat("a", 500)},
		{Index: 6, Role: "assistant", Text: "never included"},
	}
	chunk, ok := SelectChunk(entries, 0, 6, 40)
	if !ok {
		t.Fatal("SelectChunk returned no chunk")
	}
	if len(chunk.SourceIndices) != 1 || chunk.SourceIndices[0] != 5 {
		t.Fatalf("SourceIndices = %v, want [5]", chunk.SourceIndices)
	}
	if chunk.CoveredThrough != 5 {
		t.Fatalf("CoveredThrough = %d, want 5", chunk.CoveredThrough)
	}
	if strings.Contains(chunk.Text, "never included") {
		t.Fatalf("chunk exceeds cap: %q", chunk.Text)
	}
	if !strings.Contains(chunk.Text, "[#5] assistant: ") {
		t.Fatalf("chunk missing prefix: %q", chunk.Text)
	}
	if got := EstimateTokens(chunk.Text); got > 40 {
		t.Fatalf("chunk tokens = %d, want <= 40; text=%q", got, chunk.Text)
	}
}
