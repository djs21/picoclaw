package agent

import (
	"testing"
	"time"

	"github.com/sipeed/picoclaw/pkg/providers/protocoltypes"
)

func TestUsageRecordFromInfo(t *testing.T) {
	now := time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC)

	t.Run("extracts cached and avoids double counting reasoning tokens", func(t *testing.T) {
		info := &protocoltypes.UsageInfo{
			PromptTokens:            3533,
			CompletionTokens:        15,
			TotalTokens:             3548,
			PromptTokensDetails:     &protocoltypes.PromptTokensDetails{CachedTokens: 1472},
			CompletionTokensDetails: &protocoltypes.CompletionTokensDetails{ReasoningTokens: 5},
		}
		rec := usageRecordFromInfo(now, "sess-1", "telegram", "miber-kana", info)
		if rec.CachedInputTokens != 1472 {
			t.Fatalf("CachedInputTokens = %d, want 1472", rec.CachedInputTokens)
		}
		if rec.ReasoningTokens != 5 {
			t.Fatalf("ReasoningTokens = %d, want 5", rec.ReasoningTokens)
		}
		if rec.CompletionTokens != 10 {
			t.Fatalf("CompletionTokens = %d, want 10 (total completion 15 minus reasoning 5)", rec.CompletionTokens)
		}
	})

	t.Run("all completion tokens are reasoning", func(t *testing.T) {
		info := &protocoltypes.UsageInfo{
			PromptTokens:            3533,
			CompletionTokens:        5,
			TotalTokens:             3538,
			CompletionTokensDetails: &protocoltypes.CompletionTokensDetails{ReasoningTokens: 5},
		}
		rec := usageRecordFromInfo(now, "sess-1", "telegram", "miber-kana", info)
		if rec.CompletionTokens != 0 || rec.ReasoningTokens != 5 {
			t.Fatalf("got completion=%d reasoning=%d, want 0 and 5", rec.CompletionTokens, rec.ReasoningTokens)
		}
	})

	t.Run("nil detail structs stay zero", func(t *testing.T) {
		info := &protocoltypes.UsageInfo{
			PromptTokens:     100,
			CompletionTokens: 20,
			TotalTokens:      120,
		}
		rec := usageRecordFromInfo(now, "sess-1", "telegram", "miber-kana", info)
		if rec.PromptTokens != 100 || rec.CompletionTokens != 20 || rec.CachedInputTokens != 0 || rec.ReasoningTokens != 0 {
			t.Fatalf("unexpected record: %+v", rec)
		}
	})
}
