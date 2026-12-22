package usagecmd

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sipeed/picoclaw/pkg/usage"
)

func TestRenderUsage_TextAndJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "usage.jsonl")
	ledger := usage.NewLedger(path)
	if err := ledger.Append(usage.Record{
		Timestamp:         time.Now().UTC(),
		SessionKey:        "s1",
		Model:             "gpt-4o-mini",
		PromptTokens:      1000,
		CompletionTokens:  200,
		ReasoningTokens:   50,
		CachedInputTokens: 300,
	}); err != nil {
		t.Fatal(err)
	}

	sum, err := usage.SummarizeWindow(path, time.Now().UTC().Add(-7*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}

	var textBuf bytes.Buffer
	if err := writeUsageReport(&textBuf, sum, 7, false); err != nil {
		t.Fatal(err)
	}
	text := textBuf.String()
	for _, want := range []string{"7 days", "gpt-4o-mini", "1000", "250", "300"} {
		if !strings.Contains(text, want) {
			t.Fatalf("text report missing %q:\n%s", want, text)
		}
	}

	var jsonBuf bytes.Buffer
	if err := writeUsageReport(&jsonBuf, sum, 7, true); err != nil {
		t.Fatal(err)
	}
	var decoded usage.Summary
	if err := json.Unmarshal(jsonBuf.Bytes(), &decoded); err != nil {
		t.Fatalf("invalid JSON output: %v\n%s", err, jsonBuf.String())
	}
	if decoded.Turns != 1 || decoded.OutputTokens != 250 {
		t.Fatalf("unexpected decoded JSON summary: %+v", decoded)
	}
}
