package agent

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/sipeed/picoclaw/pkg/bus"
	"github.com/sipeed/picoclaw/pkg/config"
	"github.com/sipeed/picoclaw/pkg/tools"
)

func TestAgentLoop_PublishResponseOutcome(t *testing.T) {
	newLoop := func(t *testing.T, withMessageTool bool) (*AgentLoop, *bus.MessageBus) {
		t.Helper()
		cfg := config.DefaultConfig()
		cfg.Agents.Defaults.Workspace = t.TempDir()
		cfg.Agents.Defaults.ModelName = "test-model"
		cfg.Tools.Message.Enabled = withMessageTool
		msgBus := bus.NewMessageBus()
		al := NewAgentLoop(cfg, msgBus, &mockProvider{})
		t.Cleanup(al.Close)
		return al, msgBus
	}

	t.Run("queued", func(t *testing.T) {
		al, msgBus := newLoop(t, false)
		status, err := al.PublishResponseOutcome(context.Background(), "telegram", "-1001", "sess-1", "hello")
		if err != nil || status != "queued" {
			t.Fatalf("got (%q, %v), want (queued, nil)", status, err)
		}
		select {
		case msg := <-msgBus.OutboundChan():
			if msg.Content != "hello" {
				t.Fatalf("outbound content = %q, want hello", msg.Content)
			}
		case <-time.After(time.Second):
			t.Fatal("expected queued outbound message")
		}
	})

	t.Run("empty skipped", func(t *testing.T) {
		al, msgBus := newLoop(t, false)
		status, err := al.PublishResponseOutcome(context.Background(), "telegram", "-1001", "sess-1", "")
		if err != nil || status != "skipped" {
			t.Fatalf("got (%q, %v), want (skipped, nil)", status, err)
		}
		select {
		case msg := <-msgBus.OutboundChan():
			t.Fatalf("unexpected outbound for empty reply: %+v", msg)
		case <-time.After(50 * time.Millisecond):
		}
	})

	t.Run("duplicate target skipped", func(t *testing.T) {
		al, _ := newLoop(t, true)
		cm := &recordingChannelManager{}
		al.channelManager = cm
		rawTool, ok := al.registry.GetDefaultAgent().Tools.Get("message")
		if !ok {
			t.Fatal("expected message tool")
		}
		mt := rawTool.(*tools.MessageTool)
		mt.SetSendCallback(func(context.Context, string, string, string, string, []bus.MediaPart) error {
			return nil
		})
		res := mt.Execute(
			tools.WithToolSessionContext(context.Background(), "main", "sess-dup", nil),
			map[string]any{"channel": "telegram", "chat_id": "-1001", "content": "sent"},
		)
		if res == nil || res.IsError {
			t.Fatalf("message tool failed: %+v", res)
		}

		status, err := al.PublishResponseOutcome(context.Background(), "telegram", "-1001", "sess-dup", "final")
		if err != nil || status != "skipped" {
			t.Fatalf("got (%q, %v), want (skipped, nil)", status, err)
		}
		if len(cm.dismissed) != 1 || cm.dismissed[0] != "telegram:-1001" {
			t.Fatalf("dismissed = %v, want [telegram:-1001]", cm.dismissed)
		}
	})

	t.Run("closed bus error", func(t *testing.T) {
		al, msgBus := newLoop(t, false)
		msgBus.Close()
		status, err := al.PublishResponseOutcome(context.Background(), "telegram", "-1001", "sess-1", "hello")
		if !errors.Is(err, bus.ErrBusClosed) || status != "error" {
			t.Fatalf("got (%q, %v), want (error, ErrBusClosed)", status, err)
		}
	})

	t.Run("nil bus error", func(t *testing.T) {
		al, _ := newLoop(t, false)
		al.bus = nil
		status, err := al.PublishResponseOutcome(context.Background(), "telegram", "-1001", "sess-1", "hello")
		if err == nil || status != "error" {
			t.Fatalf("got (%q, %v), want (error, non-nil)", status, err)
		}
	})

	t.Run("non-default agent skips duplicate reply", func(t *testing.T) {
		cfg := config.DefaultConfig()
		cfg.Agents.Defaults.Workspace = t.TempDir()
		cfg.Agents.Defaults.ModelName = "test-model"
		cfg.Agents.List = []config.AgentConfig{
			{ID: "sales", Default: true},
			{ID: "support"},
		}
		cfg.Tools.Message.Enabled = true
		msgBus := bus.NewMessageBus()
		al := NewAgentLoop(cfg, msgBus, &mockProvider{})
		t.Cleanup(al.Close)

		support, ok := al.registry.GetAgent("support")
		if !ok {
			t.Fatal("expected support agent")
		}
		rawTool, ok := support.Tools.Get("message")
		if !ok {
			t.Fatal("expected support message tool")
		}
		mt := rawTool.(*tools.MessageTool)
		mt.SetSendCallback(func(context.Context, string, string, string, string, []bus.MediaPart) error {
			return nil
		})
		sessKey := "agent:support:telegram:-1001"
		res := mt.Execute(
			tools.WithToolSessionContext(context.Background(), "support", sessKey, nil),
			map[string]any{"channel": "telegram", "chat_id": "-1001", "content": "sent"},
		)
		if res == nil || res.IsError {
			t.Fatalf("message tool failed: %+v", res)
		}

		status, err := al.PublishResponseOutcome(context.Background(), "telegram", "-1001", sessKey, "final")
		if err != nil || status != "skipped" {
			t.Fatalf("got (%q, %v), want (skipped, nil)", status, err)
		}
	})

	t.Run("partial message delivery suppresses reply and surfaces notification error", func(t *testing.T) {
		for _, resp := range []string{"summary after partial failure", ""} {
			al, msgBus := newLoop(t, true)
			cm := &recordingChannelManager{}
			al.channelManager = cm
			mt, ok := al.registry.GetDefaultAgent().Tools.Get("message")
			if !ok {
				t.Fatal("expected message tool")
			}
			msgTool := mt.(*tools.MessageTool)
			msgTool.SetSendCallback(func(context.Context, string, string, string, string, []bus.MediaPart) error {
				return partialOutcomeErr{errors.New("partial text delivery: 1 of 2 chunks confirmed")}
			})
			res := msgTool.Execute(
				tools.WithToolSessionContext(context.Background(), "main", "sess-partial", nil),
				map[string]any{"channel": "telegram", "chat_id": "-1001", "content": "abcdefgh"},
			)
			if res == nil || !res.IsError {
				t.Fatalf("expected error tool result, got %+v", res)
			}

			status, err := al.PublishResponseOutcome(context.Background(), "telegram", "-1001", "sess-partial", resp)
			if status != "error" || err == nil || !strings.Contains(err.Error(), "partial text delivery") {
				t.Fatalf("resp=%q: got (%q, %v), want (error, partial text delivery)", resp, status, err)
			}
			select {
			case extra := <-msgBus.OutboundChan():
				t.Fatalf("unexpected duplicate outbound after partial delivery: %+v", extra)
			case <-time.After(50 * time.Millisecond):
			}
		}
	})
}

type partialOutcomeErr struct{ error }

func (partialOutcomeErr) PartialDelivery() bool { return true }
