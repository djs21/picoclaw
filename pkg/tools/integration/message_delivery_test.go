package integrationtools

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/sipeed/picoclaw/pkg/bus"
)

type testPartialDelivery struct{ error }

func (testPartialDelivery) PartialDelivery() bool { return true }

func TestMessageSeparatesDeliveryFromReplySuppression(t *testing.T) {
	for _, tc := range []struct {
		name, status          string
		result                error
		failed, sent, handled bool
	}{
		{"confirmed", "Message sent", nil, false, true, true},
		{"queued", "Message queued", ErrMessageQueued, false, false, true},
		{"partial", "partial delivery", testPartialDelivery{errors.New("partial delivery")}, true, false, true},
		{"failed", "sending message", errors.New("disconnected"), true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tool := NewMessageTool()
			tool.SetSendCallback(func(context.Context, string, string, string, string, []bus.MediaPart) error { return tc.result })
			res := tool.Execute(WithToolContext(context.Background(), "pico", "test"), map[string]any{"content": "dummy"})
			if res.IsError != tc.failed || !strings.Contains(res.ForLLM, tc.status) {
				t.Fatalf("unexpected result: %+v", res)
			}
			if tool.HasSentTo("", "pico", "test") != tc.sent || tool.HasSentInRound("") != tc.sent ||
				tool.ShouldSuppressReplyTo("", "pico", "test") != tc.handled || tool.ShouldSuppressReplyTo("", "telegram", "test") {
				t.Fatal("wrong delivery status or suppression scope")
			}
		})
	}
}
