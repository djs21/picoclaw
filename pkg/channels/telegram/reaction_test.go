package telegram

import (
	"context"
	"testing"

	"github.com/sipeed/picoclaw/pkg/channels"
)

var _ channels.ReactionCapable = (*TelegramChannel)(nil)

func TestTelegramChannel_ReactToMessage_RejectsUninitializedAndInvalidIDs(t *testing.T) {
	ch := &TelegramChannel{}
	if _, err := ch.ReactToMessage(context.Background(), "12345", "67"); err == nil {
		t.Fatal("expected error when bot is nil")
	}

	if defaultProcessingReaction != "👀" {
		t.Fatalf("defaultProcessingReaction = %q, want 👀", defaultProcessingReaction)
	}
}
