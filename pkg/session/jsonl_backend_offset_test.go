package session

import (
	"context"
	"testing"

	"github.com/sipeed/picoclaw/pkg/memory"
	"github.com/sipeed/picoclaw/pkg/providers"
)

type stubStoreWithoutOffset struct{}

func (s *stubStoreWithoutOffset) AddMessage(context.Context, string, string, string) error {
	return nil
}
func (s *stubStoreWithoutOffset) AddFullMessage(context.Context, string, providers.Message) error {
	return nil
}
func (s *stubStoreWithoutOffset) GetHistory(context.Context, string) ([]providers.Message, error) {
	return nil, nil
}
func (s *stubStoreWithoutOffset) GetSummary(context.Context, string) (string, error) {
	return "", nil
}
func (s *stubStoreWithoutOffset) SetSummary(context.Context, string, string) error {
	return nil
}
func (s *stubStoreWithoutOffset) SetHistory(context.Context, string, []providers.Message) error {
	return nil
}
func (s *stubStoreWithoutOffset) TruncateHistory(context.Context, string, int) error {
	return nil
}
func (s *stubStoreWithoutOffset) Compact(context.Context, string) error { return nil }
func (s *stubStoreWithoutOffset) ListSessions() []string { return nil }
func (s *stubStoreWithoutOffset) Close() error { return nil }

func TestJSONLBackend_HistoryOffset(t *testing.T) {
	t.Run("delegates to JSONLStore", func(t *testing.T) {
		dir := t.TempDir()
		store, err := memory.NewJSONLStore(dir)
		if err != nil {
			t.Fatalf("NewJSONLStore: %v", err)
		}
		defer store.Close()

		backend := NewJSONLBackend(store)
		key := "sess:backend-offset"

		if got := backend.HistoryOffset(key); got != 0 {
			t.Fatalf("HistoryOffset before truncate = %d, want 0", got)
		}

		for i := 0; i < 4; i++ {
			backend.AddFullMessage(key, providers.Message{Role: "user", Content: "hi"})
		}
		backend.TruncateHistory(key, 1)

		if got := backend.HistoryOffset(key); got != 3 {
			t.Fatalf("HistoryOffset after truncate = %d, want 3", got)
		}
	})

	t.Run("returns 0 when store lacks HistoryOffset", func(t *testing.T) {
		backend := NewJSONLBackend(&stubStoreWithoutOffset{})
		if got := backend.HistoryOffset("any"); got != 0 {
			t.Fatalf("HistoryOffset = %d, want 0", got)
		}
	})
}
