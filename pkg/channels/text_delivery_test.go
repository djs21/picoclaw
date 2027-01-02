package channels

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"golang.org/x/time/rate"

	"github.com/sipeed/picoclaw/pkg/bus"
)

func TestManagerSendMessageReportsDeliveryOutcome(t *testing.T) {
	for _, tc := range []struct {
		name, channel string
		fail          error
		failAt, calls int
		cancel        bool
	}{
		{name: "sent", channel: "mock", calls: 3},
		{name: "disconnected", channel: "pico", fail: ErrNoActiveConnections, failAt: 1, calls: 1},
		{name: "partial", channel: "telegram", fail: ErrSendFailed, failAt: 2, calls: 2},
		{name: "retry exhausted", channel: "discord", fail: ErrTemporary, failAt: 1, calls: maxRetries + 1},
		{name: "canceled", channel: "mock", fail: context.Canceled, cancel: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newTestManager()
			ch := &mockChannelWithLength{maxLen: 4}
			ch.sendFn = func(context.Context, bus.OutboundMessage) error {
				if tc.failAt != 0 && len(ch.sentMessages) >= tc.failAt {
					return fmt.Errorf("test send: %w", tc.fail)
				}
				return nil
			}
			m.channels[tc.channel] = ch
			m.workers[tc.channel] = &channelWorker{ch: ch, limiter: rate.NewLimiter(rate.Inf, 1)}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tc.cancel {
				cancel()
			}
			err := m.SendMessage(ctx, bus.OutboundMessage{Channel: tc.channel, ChatID: "1", Content: "abcdefgh"})
			if !errors.Is(err, tc.fail) {
				t.Fatalf("got error %v, want %v", err, tc.fail)
			}
			if n := len(ch.sentMessages); n != tc.calls {
				t.Fatalf("sent %d chunks, want %d", n, tc.calls)
			}
			if tc.failAt == 2 && !strings.Contains(err.Error(), "1 of 3") {
				t.Fatalf("partial delivery not reported: %v", err)
			}
		})
	}
}
