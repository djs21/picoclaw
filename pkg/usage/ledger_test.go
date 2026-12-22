package usage

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLedger_AppendAndSummarizeSession(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "usage.jsonl")
	ledger := NewLedger(path)

	now := time.Now().UTC()
	if err := ledger.Append(Record{
		Timestamp:         now,
		SessionKey:        "sess-a",
		Channel:           "telegram",
		Model:             "gpt-4o-mini",
		PromptTokens:      1000,
		CompletionTokens:  200,
		ReasoningTokens:   50,
		CachedInputTokens: 400,
	}); err != nil {
		t.Fatalf("Append 1: %v", err)
	}
	if err := ledger.Append(Record{
		Timestamp:        now,
		SessionKey:       "sess-a",
		Channel:          "telegram",
		Model:            "unknown-local-model",
		PromptTokens:     500,
		CompletionTokens: 100,
	}); err != nil {
		t.Fatalf("Append 2: %v", err)
	}
	if err := ledger.Append(Record{
		Timestamp:        now,
		SessionKey:       "sess-b",
		Channel:          "discord",
		Model:            "gpt-4o-mini",
		PromptTokens:     999,
		CompletionTokens: 999,
	}); err != nil {
		t.Fatalf("Append 3: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("file mode = %o, want 0600", mode)
	}

	sum, err := SummarizeSession(path, "sess-a")
	if err != nil {
		t.Fatalf("SummarizeSession: %v", err)
	}
	if sum.Turns != 2 {
		t.Fatalf("Turns = %d, want 2", sum.Turns)
	}
	if sum.PromptTokens != 1500 {
		t.Fatalf("PromptTokens = %d, want 1500", sum.PromptTokens)
	}
	if sum.OutputTokens != 350 {
		t.Fatalf("OutputTokens (completion+reasoning) = %d, want 350", sum.OutputTokens)
	}
	if sum.ReasoningTokens != 50 {
		t.Fatalf("ReasoningTokens = %d, want 50", sum.ReasoningTokens)
	}
	if sum.CachedInputTokens != 400 {
		t.Fatalf("CachedInputTokens = %d, want 400", sum.CachedInputTokens)
	}
	if len(sum.ByModel) != 2 {
		t.Fatalf("ByModel len = %d, want 2", len(sum.ByModel))
	}
	if sum.ByModel["unknown-local-model"].EstimatedCostUSD != 0 {
		t.Fatalf("unknown model cost = %f, want 0", sum.ByModel["unknown-local-model"].EstimatedCostUSD)
	}
	if sum.ByModel["gpt-4o-mini"].EstimatedCostUSD <= 0 {
		t.Fatalf("expected positive estimated cost for gpt-4o-mini, got %f", sum.ByModel["gpt-4o-mini"].EstimatedCostUSD)
	}
}

func TestSummarizeWindow_SkipsMalformedAndMissing(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist.jsonl")
	sum, err := SummarizeWindow(missing, time.Now().Add(-24*time.Hour))
	if err != nil {
		t.Fatalf("missing file returned error: %v", err)
	}
	if sum.Turns != 0 {
		t.Fatalf("missing file Turns = %d, want 0", sum.Turns)
	}

	path := filepath.Join(t.TempDir(), "usage.jsonl")
	oldTS := time.Now().UTC().Add(-10 * 24 * time.Hour).Format(time.RFC3339)
	newTS := time.Now().UTC().Format(time.RFC3339)
	content := "{not valid json\n" +
		`{"ts":"` + oldTS + `","session_key":"s1","model":"gpt-4o","prompt_tokens":100,"completion_tokens":50}` + "\n" +
		`{"ts":"` + newTS + `","session_key":"s1","model":"gpt-4o","prompt_tokens":200,"completion_tokens":100,"reasoning_tokens":25}` + "\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	sum, err = SummarizeWindow(path, time.Now().UTC().Add(-7*24*time.Hour))
	if err != nil {
		t.Fatalf("SummarizeWindow: %v", err)
	}
	if sum.Turns != 1 {
		t.Fatalf("Turns = %d, want 1", sum.Turns)
	}
	if sum.OutputTokens != 125 {
		t.Fatalf("OutputTokens = %d, want 125", sum.OutputTokens)
	}
}
