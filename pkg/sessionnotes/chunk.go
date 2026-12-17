package sessionnotes

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/sipeed/picoclaw/pkg/vcc"
)

const maxEntryRunes = 2000

// Chunk is a bounded set of uncovered source entries for one observer pass.
type Chunk struct {
	Text           string
	SourceIndices  []int
	CoveredThrough int
}

// EstimateTokens estimates tokens for a string using the notebook line cost
// ceil(runes/4)+1 (0 for the empty string).
func EstimateTokens(s string) int {
	if s == "" {
		return 0
	}
	runes := utf8.RuneCountInString(s)
	return (runes+3)/4 + 1
}

// SelectChunk selects uncovered source entries in (coverage, cutEnd], serializes
// them as [#N] role: text lines, and stops at maxTokens. The final entry may be
// truncated to fit; it returns false when no entry can be included.
func SelectChunk(entries []vcc.Entry, coverage, cutEnd, maxTokens int) (Chunk, bool) {
	chunk := Chunk{CoveredThrough: coverage}
	if maxTokens <= 0 || cutEnd <= coverage {
		return chunk, false
	}
	var lines []string
	for _, entry := range entries {
		if entry.Index <= coverage || entry.Index > cutEnd {
			continue
		}
		text := collapseWhitespace(entry.Text)
		runes := []rune(text)
		if len(runes) > maxEntryRunes {
			runes = runes[:maxEntryRunes]
			text = string(runes)
		}
		prefix := fmt.Sprintf("[#%d] %s: ", entry.Index, entry.Role)
		full := prefix + text
		if cost := estimateJoined(lines, full); cost <= maxTokens {
			lines = append(lines, full)
			chunk.SourceIndices = append(chunk.SourceIndices, entry.Index)
			chunk.CoveredThrough = entry.Index
			continue
		}
		// Try truncating this entry to fit the remaining budget.
		lo, hi := 0, len(runes)
		best := ""
		for lo <= hi {
			mid := (lo + hi) / 2
			candidate := prefix + string(runes[:mid])
			if mid < len(runes) {
				candidate += "…"
			}
			if estimateJoined(lines, candidate) <= maxTokens {
				best = candidate
				lo = mid + 1
			} else {
				hi = mid - 1
			}
		}
		if best != "" && len(best) > len(prefix) {
			lines = append(lines, best)
			chunk.SourceIndices = append(chunk.SourceIndices, entry.Index)
			chunk.CoveredThrough = entry.Index
		}
		break
	}
	if len(lines) == 0 {
		return chunk, false
	}
	chunk.Text = strings.Join(lines, "\n")
	return chunk, true
}

func collapseWhitespace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func estimateJoined(lines []string, extra string) int {
	if len(lines) == 0 {
		return EstimateTokens(extra)
	}
	return EstimateTokens(strings.Join(lines, "\n") + "\n" + extra)
}
