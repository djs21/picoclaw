package memory

import (
	"context"
	"os"
	"testing"

	"github.com/sipeed/picoclaw/pkg/providers"
)

func TestSessionFileBase(t *testing.T) {
	tests := []struct {
		key  string
		want string
	}{
		{"simple", "simple"},
		{"telegram:123:456", "telegram_123_456"},
		{"telegram:123/456", "telegram_123_456"},
		{`slack:C123\thread`, "slack_C123_thread"},
		{"a:b/c\\d", "a_b_c_d"},
	}

	for _, tt := range tests {
		if got := SessionFileBase(tt.key); got != tt.want {
			t.Errorf("SessionFileBase(%q) = %q, want %q", tt.key, got, tt.want)
		}
		if got := sanitizeKey(tt.key); got != tt.want {
			t.Errorf("sanitizeKey(%q) = %q, want %q", tt.key, got, tt.want)
		}
	}
}

func TestSessionJSONLPath_MatchesAddFullMessage(t *testing.T) {
	dir := t.TempDir()
	store, err := NewJSONLStore(dir)
	if err != nil {
		t.Fatalf("NewJSONLStore: %v", err)
	}
	defer store.Close()

	key := "telegram:100/200"
	ctx := context.Background()
	if err := store.AddFullMessage(ctx, key, providers.Message{
		Role:    "user",
		Content: "hello",
	}); err != nil {
		t.Fatalf("AddFullMessage: %v", err)
	}

	gotPath := SessionJSONLPath(dir, key)
	if _, err := os.Stat(gotPath); err != nil {
		t.Fatalf("expected file at %q to exist: %v", gotPath, err)
	}
}

func TestJSONLStore_HistoryOffset(t *testing.T) {
	dir := t.TempDir()
	store, err := NewJSONLStore(dir)
	if err != nil {
		t.Fatalf("NewJSONLStore: %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	key := "sess:offset"

	// Before any messages or meta file exists.
	offset, err := store.HistoryOffset(ctx, key)
	if err != nil {
		t.Fatalf("HistoryOffset (empty): %v", err)
	}
	if offset != 0 {
		t.Fatalf("HistoryOffset (empty) = %d, want 0", offset)
	}

	// Add 5 messages.
	for i := 0; i < 5; i++ {
		if err := store.AddFullMessage(ctx, key, providers.Message{
			Role:    "user",
			Content: "msg",
		}); err != nil {
			t.Fatalf("AddFullMessage(%d): %v", i, err)
		}
	}

	// Before truncate, offset is 0.
	offset, err = store.HistoryOffset(ctx, key)
	if err != nil {
		t.Fatalf("HistoryOffset (before truncate): %v", err)
	}
	if offset != 0 {
		t.Fatalf("HistoryOffset (before truncate) = %d, want 0", offset)
	}

	// Truncate to keep last 2 messages => first 3 lines skipped (offset == 3).
	if err := store.TruncateHistory(ctx, key, 2); err != nil {
		t.Fatalf("TruncateHistory: %v", err)
	}
	offset, err = store.HistoryOffset(ctx, key)
	if err != nil {
		t.Fatalf("HistoryOffset (after truncate): %v", err)
	}
	if offset != 3 {
		t.Fatalf("HistoryOffset (after truncate) = %d, want 3", offset)
	}
}
