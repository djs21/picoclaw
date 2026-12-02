package vcc

import (
	"strings"
	"testing"
)

func TestCompileFirstCompaction(t *testing.T) {
	input := CompileInput{
		Messages: []map[string]any{
			{"role": "user", "content": "Fix the login bug"},
			{"role": "assistant", "content": "I will fix it now"},
		},
		RecallNote: RECALL_NOTE,
	}
	got := Compile(input)
	if got == "" {
		t.Fatal("Compile returned empty summary")
	}
	if !strings.Contains(got, "[Session Goal]") {
		t.Errorf("Compile missing session goal:\n%s", got)
	}
	if !strings.HasSuffix(strings.TrimSpace(got), RECALL_NOTE) {
		t.Errorf("Compile missing trailing RECALL_NOTE:\n%s", got)
	}
	if strings.Count(got, RECALL_NOTE) != 1 {
		t.Errorf("Compile RECALL_NOTE count = %d, want 1:\n%s", strings.Count(got, RECALL_NOTE), got)
	}
}

func TestCompileMergesPrevious(t *testing.T) {
	input := CompileInput{
		PreviousSummary: "[Session Goal]\n- fix landing page\n\n---\n\n" + RECALL_NOTE,
		Messages: []map[string]any{
			{"role": "user", "content": "Fix the login bug"},
			{"role": "assistant", "content": "I will fix it now"},
		},
		RecallNote: RECALL_NOTE,
	}
	got := Compile(input)
	if got == "" {
		t.Fatal("Compile returned empty summary")
	}
	if strings.Count(got, RECALL_NOTE) != 1 {
		t.Errorf("merged Compile RECALL_NOTE count = %d, want 1:\n%s", strings.Count(got, RECALL_NOTE), got)
	}
	if !strings.Contains(got, "fix landing page") {
		t.Errorf("merged Compile dropped sticky goal:\n%s", got)
	}
	if !strings.Contains(got, "Fix the login bug") {
		t.Errorf("merged Compile missing fresh goal:\n%s", got)
	}
}

func TestCompileSecondCompactionKeepsBriefAndSingleNote(t *testing.T) {
	first := Compile(CompileInput{
		Messages: []map[string]any{
			{"role": "user", "content": "Scout the config system"},
			{"role": "assistant", "content": "The config lives in pkg/config"},
		},
		RecallNote: RECALL_NOTE,
	})
	if first == "" {
		t.Fatal("first Compile returned empty summary")
	}
	second := Compile(CompileInput{
		PreviousSummary: first,
		Messages: []map[string]any{
			{"role": "user", "content": "Update the configuration docs"},
			{"role": "assistant", "content": "Docs updated now"},
		},
		RecallNote: RECALL_NOTE,
	})
	if second == "" {
		t.Fatal("second Compile returned empty summary")
	}
	normalized := strings.ReplaceAll(second, "\n", " ")
	if got := strings.Count(normalized, "Use vcc_recall"); got != 1 {
		t.Errorf("second compaction vcc_recall count = %d, want 1:\n%s", got, second)
	}
	for _, token := range []string{"[user]", "[assistant]", "Scout the config system", "Update the configuration docs"} {
		if !strings.Contains(second, token) {
			t.Errorf("second compaction missing %q:\n%s", token, second)
		}
	}
}

func TestCompile_SourceIndicesNilOrShort(t *testing.T) {
	msgs := []map[string]any{
		{"role": "user", "content": "Check main.go"},
		{
			"role": "assistant",
			"tool_calls": []map[string]any{
				{
					"id":   "tc-1",
					"type": "function",
					"function": map[string]any{
						"name":      "read_file",
						"arguments": `{"path":"main.go"}`,
					},
				},
			},
		},
		{
			"role":         "tool",
			"tool_call_id": "tc-1",
			"content":      "package main",
		},
	}

	for _, tc := range []struct {
		name      string
		indices   []int
		forbidden string
	}{
		{name: "nil", indices: nil, forbidden: "(#"},
		{name: "short", indices: []int{10}, forbidden: "read_file (#"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := Compile(CompileInput{
				Messages:      msgs,
				SourceIndices: tc.indices,
			})
			if out == "" {
				t.Fatal("Compile returned empty summary")
			}
			if strings.Contains(out, tc.forbidden) {
				t.Errorf("expected no %q when SourceIndices=%v, got:\n%s", tc.forbidden, tc.indices, out)
			}
		})
	}
}

func TestCompile_RecallNoteEmptyOmitsNote(t *testing.T) {
	out := Compile(CompileInput{
		Messages: []map[string]any{
			{"role": "user", "content": "Check main.go"},
		},
		RecallNote: "",
	})
	if out == "" {
		t.Fatal("Compile returned empty summary")
	}
	if strings.Contains(out, RECALL_NOTE) || strings.Contains(out, TRANSCRIPT_NOTE) {
		t.Fatalf("expected no trailing note when RecallNote is empty, got:\n%s", out)
	}
}

func TestStripRecallNote_HandlesFallback(t *testing.T) {
	body := "[Session Goal]\n- Check main.go"
	for _, note := range []string{RECALL_NOTE, TRANSCRIPT_NOTE} {
		withNote := body + SECTION_SEPARATOR + note
		got := stripRecallNote(withNote)
		if strings.Contains(got, note) {
			t.Errorf("stripRecallNote(%q) still contains note: %q", note, got)
		}
	}
}
