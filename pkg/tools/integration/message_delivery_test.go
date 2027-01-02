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
	partialErr := testPartialDelivery{errors.New("partial delivery")}
	for _, tc := range []struct {
		name, status          string
		result                error
		failed, sent, handled bool
		wantPartial           bool
	}{
		{"confirmed", "Message sent", nil, false, true, true, false},
		{"queued", "Message queued", ErrMessageQueued, false, false, true, false},
		{"partial", "partial delivery", partialErr, true, false, true, true},
		{"failed", "sending message", errors.New("disconnected"), true, false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tool := NewMessageTool()
			tool.SetSendCallback(func(context.Context, string, string, string, string, []bus.MediaPart) error { return tc.result })
			res := tool.Execute(WithToolContext(context.Background(), "pico", "test"), map[string]any{"content": "dummy"})
			if res.IsError != tc.failed || !strings.Contains(res.ForLLM, tc.status) {
				t.Fatalf("unexpected result: %+v", res)
			}
			suppress, gotPartial := tool.SuppressionOutcome("", "pico", "test")
			if tool.HasSentTo("", "pico", "test") != tc.sent || tool.HasSentInRound("") != tc.sent ||
				tool.ShouldSuppressReplyTo("", "pico", "test") != tc.handled ||
				suppress != tc.handled ||
				(gotPartial != nil) != tc.wantPartial ||
				tool.ShouldSuppressReplyTo("", "telegram", "test") {
				t.Fatalf("wrong delivery status or suppression scope: suppress=%v partial=%v", suppress, gotPartial)
			}
		})
	}
}
