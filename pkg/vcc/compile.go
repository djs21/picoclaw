package vcc

// CompileInput contains the raw session messages and optional prior summary
// used by the deterministic VCC compiler (algo spec summarize.ts CompileInput).
type CompileInput struct {
	// Messages are raw session messages in the shape produced by the JSONL
	// backend before conversion ({role, content, ...}).
	Messages []map[string]any

	// PreviousSummary is the prior VCC summary, if any. It is stripped of a
	// trailing RECALL_NOTE before merge to avoid restacking.
	PreviousSummary string

	// SourceIndices are optional 0-based JSONL line indices, parallel to
	// Messages, including any leading lines skipped by truncation.
	// A missing entry (nil or shorter than Messages) renders no (#N) ref for
	// that message.
	SourceIndices []int

	// FileOps is an optional hook-provided file activity tracker.
	FileOps FileOps

	// RecallNote is an optional trailing note appended after SECTION_SEPARATOR.
	// When empty, no trailing note is appended.
	RecallNote string
}

// Compile runs the deterministic VCC pipeline and returns a compact,
// merge-compatible summary ending with RECALL_NOTE (algo spec summarize.ts).
func Compile(input CompileInput) string {
	blocks := filterNoise(normalize(input.Messages, input.SourceIndices...))
	data := buildSections(BuildSectionsInput{
		Blocks:  blocks,
		FileOps: input.FileOps,
	})
	fresh := formatSummary(data)
	prev := stripRecallNote(input.PreviousSummary)

	var merged string
	if prev == "" {
		merged = fresh
	} else if fresh == "" {
		merged = prev
	} else {
		merged = mergePrevious(prev, fresh)
	}
	if merged == "" {
		return ""
	}
	out := wrapLongLines(merged, TUI_SAFE_LINE_CHARS)
	if input.RecallNote != "" {
		out += SECTION_SEPARATOR + input.RecallNote
	}
	return out
}
