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

type channelPartialErr struct{ err error }

func (e channelPartialErr) Error() string {
	return "partial sub-chunk failure: " + e.err.Error()
}
func (e channelPartialErr) Unwrap() error         { return e.err }
func (e channelPartialErr) PartialDelivery() bool { return true }

func TestManagerSendMessageStopsRetryOnChannelPartialDelivery(t *testing.T) {
	m := newTestManager()
	ch := &mockChannelWithLength{maxLen: 4000}
	ch.sendFn = func(context.Context, bus.OutboundMessage) error {
		return channelPartialErr{err: ErrTemporary}
	}
	m.channels["telegram"] = ch
	m.workers["telegram"] = &channelWorker{ch: ch, limiter: rate.NewLimiter(rate.Inf, 1)}

	err := m.SendMessage(context.Background(), bus.OutboundMessage{
		Channel: "telegram",
		ChatID:  "1",
		Content: "hello",
	})
	if !errors.Is(err, ErrTemporary) {
		t.Fatalf("expected underlying ErrTemporary, got %v", err)
	}
	var partial interface{ PartialDelivery() bool }
	if !errors.As(err, &partial) || !partial.PartialDelivery() {
		t.Fatalf("expected PartialDelivery() error, got %v", err)
	}
	if got := len(ch.sentMessages); got != 1 {
		t.Fatalf("Send called %d times, want 1 (must not retry after partial delivery)", got)
	}
}
