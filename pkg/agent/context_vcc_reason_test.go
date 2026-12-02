package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/sipeed/picoclaw/pkg/memory"
	"github.com/sipeed/picoclaw/pkg/providers"
	"github.com/sipeed/picoclaw/pkg/session"
)

func newTestVCCManagerForReason(t *testing.T, msgThresh, ctxWin, tokPct int) (*vccContextManager, *session.JSONLBackend) {
	t.Helper()
	store, err := memory.NewJSONLStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewJSONLStore: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	backend := session.NewJSONLBackend(store)
	mgr := &vccContextManager{
		al: &AgentLoop{
			registry: &AgentRegistry{
				agents: map[string]*AgentInstance{
					"default": {
						ID:                        "default",
						Sessions:                  backend,
						SummarizeMessageThreshold: msgThresh,
						ContextWindow:             ctxWin,
						SummarizeTokenPercent:     tokPct,
					},
				},
			},
		},
	}
	return mgr, backend
}

func TestVCCContextManager_Compact_ReasonAware(t *testing.T) {
	ctx := context.Background()

	t.Run("nil request returns nil", func(t *testing.T) {
		mgr, _ := newTestVCCManagerForReason(t, 5, 1000, 75)
		if err := mgr.Compact(ctx, nil); err != nil {
			t.Fatalf("Compact(nil) = %v, want nil", err)
		}
	})

	t.Run("summarize below thresholds is no-op", func(t *testing.T) {
		mgr, backend := newTestVCCManagerForReason(t, 5, 1000, 75)
		const key = "sess:below"
		backend.AddFullMessage(key, providers.Message{Role: "user", Content: "hi"})
		backend.AddFullMessage(key, providers.Message{Role: "assistant", Content: "hello"})

		if err := mgr.Compact(ctx, &CompactRequest{
			SessionKey: key,
			Reason:     ContextCompressReasonSummarize,
		}); err != nil {
			t.Fatalf("Compact: %v", err)
		}
		if got := len(backend.GetHistory(key)); got != 2 {
			t.Fatalf("expected history intact (len=2), got %d", got)
		}
		if got := backend.GetSummary(key); got != "" {
			t.Fatalf("expected empty summary, got %q", got)
		}
	})

	t.Run("summarize above message threshold compacts", func(t *testing.T) {
		mgr, backend := newTestVCCManagerForReason(t, 2, 10000, 75)
		const key = "sess:above-msg"
		backend.AddFullMessage(key, providers.Message{Role: "user", Content: "m1"})
		backend.AddFullMessage(key, providers.Message{Role: "assistant", Content: "m2"})
		backend.AddFullMessage(key, providers.Message{Role: "user", Content: "m3"})

		if err := mgr.Compact(ctx, &CompactRequest{
			SessionKey: key,
			Reason:     ContextCompressReasonSummarize,
		}); err != nil {
			t.Fatalf("Compact: %v", err)
		}
		if got := len(backend.GetHistory(key)); got != 0 {
			t.Fatalf("expected history truncated to 0, got %d", got)
		}
		if got := backend.GetSummary(key); got == "" {
			t.Fatal("expected non-empty summary")
		}
	})

	t.Run("summarize above token threshold compacts", func(t *testing.T) {
		// threshold = 100 * 50 / 100 = 50 tokens (~200 chars)
		mgr, backend := newTestVCCManagerForReason(t, 20, 100, 50)
		const key = "sess:above-tok"
		backend.AddFullMessage(key, providers.Message{Role: "user", Content: strings.Repeat("a", 300)})

		if err := mgr.Compact(ctx, &CompactRequest{
			SessionKey: key,
			Reason:     ContextCompressReasonSummarize,
		}); err != nil {
			t.Fatalf("Compact: %v", err)
		}
		if got := len(backend.GetHistory(key)); got != 0 {
			t.Fatalf("expected history truncated to 0, got %d", got)
		}
		if got := backend.GetSummary(key); got == "" {
			t.Fatal("expected non-empty summary")
		}
	})

	for _, reason := range []ContextCompressReason{ContextCompressReasonProactive, ContextCompressReasonRetry} {
		t.Run("always compacts on "+string(reason), func(t *testing.T) {
			mgr, backend := newTestVCCManagerForReason(t, 100, 100000, 90)
			key := "sess:" + string(reason)
			backend.AddFullMessage(key, providers.Message{Role: "user", Content: "short"})

			if err := mgr.Compact(ctx, &CompactRequest{
				SessionKey: key,
				Reason:     reason,
			}); err != nil {
				t.Fatalf("Compact: %v", err)
			}
			if got := len(backend.GetHistory(key)); got != 0 {
				t.Fatalf("expected history truncated to 0, got %d", got)
			}
			if got := backend.GetSummary(key); got == "" {
				t.Fatal("expected non-empty summary")
			}
		})
	}
}
