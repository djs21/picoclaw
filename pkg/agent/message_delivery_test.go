package agent

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sipeed/picoclaw/pkg/bus"
	"github.com/sipeed/picoclaw/pkg/channels"
	"github.com/sipeed/picoclaw/pkg/config"
	"github.com/sipeed/picoclaw/pkg/media"
	"github.com/sipeed/picoclaw/pkg/providers"
	"github.com/sipeed/picoclaw/pkg/tools"
)

type deliveryTestChannel struct {
	fakeChannel
	name   string
	maxLen int
	mu     sync.Mutex
	sent   []string
	sendFn func(ctx context.Context, msg bus.OutboundMessage, call int) error
}

func (c *deliveryTestChannel) Name() string          { return c.name }
func (c *deliveryTestChannel) MaxMessageLength() int { return c.maxLen }

func (c *deliveryTestChannel) Send(ctx context.Context, msg bus.OutboundMessage) ([]string, error) {
	c.mu.Lock()
	call := len(c.sent) + 1
	c.sent = append(c.sent, msg.Content)
	c.mu.Unlock()
	if c.sendFn != nil {
		if err := c.sendFn(ctx, msg, call); err != nil {
			return nil, err
		}
	}
	return []string{"msg-1"}, nil
}

type failMessageNoReplyProvider struct {
	mu          sync.Mutex
	calls       int
	content     string
	sawErrorMsg bool
	done        chan struct{}
}

func (p *failMessageNoReplyProvider) Chat(
	_ context.Context,
	messages []providers.Message,
	_ []providers.ToolDefinition,
	_ string,
	_ map[string]any,
) (*providers.LLMResponse, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	if p.calls == 1 {
		content := p.content
		if content == "" {
			content = "hello"
		}
		return &providers.LLMResponse{
			ToolCalls: []providers.ToolCall{{
				ID:   "call-msg-fail",
				Type: "function",
				Name: "message",
				Arguments: map[string]any{
					"channel": "telegram",
					"chat_id": "-100123",
					"content": content,
				},
			}},
		}, nil
	}
	for _, m := range messages {
		if m.Role == "tool" && strings.Contains(m.Content, "sending message:") {
			p.sawErrorMsg = true
		}
	}
	select {
	case <-p.done:
	default:
		close(p.done)
	}
	return &providers.LLMResponse{Content: "could not deliver message"}, nil
}

func (p *failMessageNoReplyProvider) GetDefaultModel() string { return "test-model" }

func newMessageDeliveryTestAgentLoop(t *testing.T) (*AgentLoop, *bus.MessageBus) {
	t.Helper()
	cfg := config.DefaultConfig()
	cfg.Agents.Defaults.Workspace = t.TempDir()
	cfg.Agents.Defaults.ModelName = "test-model"
	cfg.Agents.Defaults.MaxTokens = 4096
	cfg.Agents.Defaults.MaxToolIterations = 10
	cfg.Tools.Message.Enabled = true
	msgBus := bus.NewMessageBus()
	al := NewAgentLoop(cfg, msgBus, &mockProvider{})
	t.Cleanup(al.Close)
	return al, msgBus
}

func TestMessageTool_BusOnlyQueuesAndSuppressesSameTargetOnly(t *testing.T) {
	al, msgBus := newMessageDeliveryTestAgentLoop(t)

	defaultAgent := al.registry.GetDefaultAgent()
	if defaultAgent == nil {
		t.Fatal("expected default agent")
	}
	rawTool, ok := defaultAgent.Tools.Get("message")
	if !ok {
		t.Fatal("expected message tool")
	}
	mt := rawTool.(*tools.MessageTool)

	res := mt.Execute(
		tools.WithToolSessionContext(context.Background(), "main", "session-q", nil),
		map[string]any{
			"channel": "telegram",
			"chat_id": "-100123",
			"content": "queued hello",
		},
	)
	if res == nil || res.IsError {
		t.Fatalf("message tool failed: %+v", res)
	}
	if !strings.Contains(res.ForLLM, "Message queued") || !strings.Contains(res.ForLLM, "delivery unconfirmed") {
		t.Fatalf("ForLLM = %q, want queued unconfirmed status", res.ForLLM)
	}
	if mt.HasSentTo("session-q", "telegram", "-100123") {
		t.Fatal("queued send must not be treated as confirmed delivery")
	}
	if !mt.ShouldSuppressReplyTo("session-q", "telegram", "-100123") {
		t.Fatal("queued send must suppress duplicate final reply to same target")
	}

	// Drain queued tool outbound.
	select {
	case outbound := <-msgBus.OutboundChan():
		if outbound.Content != "queued hello" {
			t.Fatalf("queued outbound content = %q, want queued hello", outbound.Content)
		}
	case <-time.After(time.Second):
		t.Fatal("expected queued outbound message")
	}

	// Same target is suppressed; different target still publishes.
	al.PublishResponseIfNeeded(context.Background(), "telegram", "-100123", "session-q", "duplicate")
	al.PublishResponseIfNeeded(context.Background(), "pico", "pico:1", "session-q", "origin summary")

	select {
	case outbound := <-msgBus.OutboundChan():
		if outbound.Channel != "pico" || outbound.ChatID != "pico:1" || outbound.Content != "origin summary" {
			t.Fatalf("unexpected outbound: %+v", outbound)
		}
	case <-time.After(time.Second):
		t.Fatal("expected outbound to different target")
	}
	select {
	case extra := <-msgBus.OutboundChan():
		t.Fatalf("unexpected duplicate outbound to telegram: %+v", extra)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestMessageTool_SynchronousPartialAndFailedDeliverySuppression(t *testing.T) {
	t.Run("partial delivery suppresses same-target reply", func(t *testing.T) {
		al, msgBus := newMessageDeliveryTestAgentLoop(t)

		ch := &deliveryTestChannel{
			name:   "telegram",
			maxLen: 4,
			sendFn: func(_ context.Context, _ bus.OutboundMessage, call int) error {
				if call == 2 {
					return channels.ErrSendFailed
				}
				return nil
			},
		}
		cm := newStartedTestChannelManager(t, msgBus, media.NewFileMediaStore(), "telegram", ch)
		al.SetChannelManager(cm)

		rawTool, ok := al.registry.GetDefaultAgent().Tools.Get("message")
		if !ok {
			t.Fatal("expected message tool")
		}
		mt := rawTool.(*tools.MessageTool)

		res := mt.Execute(
			tools.WithToolSessionContext(context.Background(), "main", "session-p", nil),
			map[string]any{
				"channel": "telegram",
				"chat_id": "-100123",
				"content": "abcdefgh",
			},
		)
		if res == nil || !res.IsError {
			t.Fatalf("expected error on partial delivery, got %+v", res)
		}
		if !strings.Contains(res.ForLLM, "partial text delivery: 1 of ") {
			t.Fatalf("ForLLM = %q, want partial delivery details", res.ForLLM)
		}
		if mt.HasSentTo("session-p", "telegram", "-100123") {
			t.Fatal("partial delivery must not be treated as confirmed full delivery")
		}
		if !mt.ShouldSuppressReplyTo("session-p", "telegram", "-100123") {
			t.Fatal("partial delivery must suppress duplicate final reply to same target")
		}

		al.PublishResponseIfNeeded(context.Background(), "telegram", "-100123", "session-p", "whole resend")
		select {
		case extra := <-msgBus.OutboundChan():
			t.Fatalf("unexpected duplicate outbound after partial delivery: %+v", extra)
		case <-time.After(100 * time.Millisecond):
		}
	})

	t.Run("total failure does not suppress same-target reply", func(t *testing.T) {
		al, msgBus := newMessageDeliveryTestAgentLoop(t)

		ch := &deliveryTestChannel{
			name: "pico",
			sendFn: func(_ context.Context, _ bus.OutboundMessage, _ int) error {
				return channels.ErrNoActiveConnections
			},
		}
		cm := newStartedTestChannelManager(t, msgBus, media.NewFileMediaStore(), "pico", ch)
		al.SetChannelManager(cm)

		rawTool, ok := al.registry.GetDefaultAgent().Tools.Get("message")
		if !ok {
			t.Fatal("expected message tool")
		}
		mt := rawTool.(*tools.MessageTool)

		res := mt.Execute(
			tools.WithToolSessionContext(context.Background(), "main", "session-f", nil),
			map[string]any{
				"channel": "pico",
				"chat_id": "pico:1",
				"content": "hello",
			},
		)
		if res == nil || !res.IsError || !errors.Is(res.Err, channels.ErrNoActiveConnections) {
			t.Fatalf("expected ErrNoActiveConnections tool error, got %+v", res)
		}
		if mt.ShouldSuppressReplyTo("session-f", "pico", "pico:1") {
			t.Fatal("total failure must not suppress final reply")
		}

		al.PublishResponseIfNeeded(context.Background(), "pico", "pico:1", "session-f", "fallback reply")
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			ch.mu.Lock()
			got := append([]string(nil), ch.sent...)
			ch.mu.Unlock()
			if len(got) >= 2 && got[1] == "fallback reply" {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		ch.mu.Lock()
		got := append([]string(nil), ch.sent...)
		ch.mu.Unlock()
		t.Fatalf("expected fallback reply after total delivery failure, sent=%v", got)
	})
}

func TestRun_PicoNoReplySuppressesOriginWhenMessageToolFails(t *testing.T) {
	cfg := &config.Config{
		Agents: config.AgentsConfig{
			Defaults: config.AgentDefaults{
				Workspace:         t.TempDir(),
				ModelName:         "test-model",
				MaxTokens:         4096,
				MaxToolIterations: 5,
			},
		},
		Tools: config.ToolsConfig{
			Message: config.MessageToolsConfig{
				ToolConfig: config.ToolConfig{Enabled: true},
			},
		},
	}

	msgBus := bus.NewMessageBus()
	provider := &failMessageNoReplyProvider{done: make(chan struct{})}
	al := NewAgentLoop(cfg, msgBus, provider)

	ch := &deliveryTestChannel{
		name: "telegram",
		sendFn: func(_ context.Context, _ bus.OutboundMessage, _ int) error {
			return channels.ErrSendFailed
		},
	}
	cm := newStartedTestChannelManager(t, msgBus, media.NewFileMediaStore(), "telegram", ch)
	al.SetChannelManager(cm)

	runCtx, runCancel := context.WithCancel(context.Background())
	defer runCancel()

	runDone := make(chan error, 1)
	go func() {
		runDone <- al.Run(runCtx)
	}()

	if err := msgBus.PublishInbound(context.Background(), bus.InboundMessage{
		Channel:  "pico",
		SenderID: "pico-user",
		ChatID:   "pico:caltree",
		Context: bus.InboundContext{
			Channel:  "pico",
			ChatID:   "pico:caltree",
			ChatType: "direct",
			SenderID: "pico-user",
			Raw:      map[string]string{"no_reply": "true"},
		},
		Content: "send to telegram",
	}); err != nil {
		t.Fatalf("PublishInbound() error = %v", err)
	}

	select {
	case <-provider.done:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for turn completion")
	}

	select {
	case outbound := <-msgBus.OutboundChan():
		t.Fatalf("unexpected origin outbound when no_reply=true: %+v", outbound)
	case <-time.After(200 * time.Millisecond):
	}

	runCancel()
	select {
	case err := <-runDone:
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for Run() to exit")
	}

	provider.mu.Lock()
	sawErr := provider.sawErrorMsg
	provider.mu.Unlock()
	if !sawErr {
		t.Fatal("expected provider turn to observe message delivery failure tool result")
	}

	t.Run("partial delivery under no_reply suppresses origin reply and avoids resend", func(t *testing.T) {
		msgBus := bus.NewMessageBus()
		p2 := &failMessageNoReplyProvider{content: "abcdefgh", done: make(chan struct{})}
		al2 := NewAgentLoop(cfg, msgBus, p2)

		var sentMu sync.Mutex
		var sentChunks []string
		ch2 := &deliveryTestChannel{
			name:   "telegram",
			maxLen: 4,
			sendFn: func(_ context.Context, msg bus.OutboundMessage, call int) error {
				sentMu.Lock()
				sentChunks = append(sentChunks, msg.Content)
				sentMu.Unlock()
				if call == 2 {
					return channels.ErrSendFailed
				}
				return nil
			},
		}
		cm2 := newStartedTestChannelManager(t, msgBus, media.NewFileMediaStore(), "telegram", ch2)
		al2.SetChannelManager(cm2)

		ctx2, cancel2 := context.WithCancel(context.Background())
		defer cancel2()
		done2 := make(chan error, 1)
		go func() { done2 <- al2.Run(ctx2) }()

		if err := msgBus.PublishInbound(context.Background(), bus.InboundMessage{
			Channel:  "pico",
			SenderID: "pico-user",
			ChatID:   "pico:caltree",
			Context: bus.InboundContext{
				Channel:  "pico",
				ChatID:   "pico:caltree",
				ChatType: "direct",
				SenderID: "pico-user",
				Raw:      map[string]string{"no_reply": "true"},
			},
			Content: "send partial",
		}); err != nil {
			t.Fatalf("PublishInbound() error = %v", err)
		}

		select {
		case <-p2.done:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for partial no_reply turn")
		}

		select {
		case outbound := <-msgBus.OutboundChan():
			t.Fatalf("unexpected origin outbound when no_reply=true: %+v", outbound)
		case <-time.After(200 * time.Millisecond):
		}

		cancel2()
		if err := <-done2; err != nil {
			t.Fatalf("Run() error = %v", err)
		}

		sentMu.Lock()
		nSent := len(sentChunks)
		sentMu.Unlock()
		if nSent != 2 {
			t.Fatalf("expected 2 chunk send attempts (1 confirmed + 1 failed) with no resend, got %d (%v)", nSent, sentChunks)
		}
	})
}

func TestMessageTool_MultiAgentSuppressionAndReset(t *testing.T) {
	ws := t.TempDir()
	cfg := &config.Config{
		Agents: config.AgentsConfig{
			Defaults: config.AgentDefaults{
				Workspace:         ws,
				ModelName:         "test-model",
				MaxTokens:         4096,
				MaxToolIterations: 5,
			},
			List: []config.AgentConfig{
				{ID: "sales", Default: true},
				{ID: "support"},
			},
		},
		Tools: config.ToolsConfig{
			Message: config.MessageToolsConfig{
				ToolConfig: config.ToolConfig{Enabled: true},
			},
		},
	}

	msgBus := bus.NewMessageBus()
	al := NewAgentLoop(cfg, msgBus, &mockProvider{})
	t.Cleanup(al.Close)

	support, ok := al.registry.GetAgent("support")
	if !ok || support == nil {
		t.Fatal("expected support agent")
	}
	rawTool, ok := support.Tools.Get("message")
	if !ok {
		t.Fatal("expected support message tool")
	}
	mt := rawTool.(*tools.MessageTool)

	sessionKey := "agent:support:telegram:123"
	res := mt.Execute(
		tools.WithToolSessionContext(context.Background(), "support", sessionKey, nil),
		map[string]any{
			"channel": "telegram",
			"chat_id": "123",
			"content": "handled by support",
		},
	)
	if res == nil || res.IsError {
		t.Fatalf("support message tool failed: %+v", res)
	}
	select {
	case <-msgBus.OutboundChan():
	case <-time.After(time.Second):
		t.Fatal("expected outbound from message tool")
	}

	al.PublishResponseIfNeeded(context.Background(), "telegram", "123", sessionKey, "duplicate from support")
	select {
	case extra := <-msgBus.OutboundChan():
		t.Fatalf("expected duplicate final reply suppressed for non-default support agent, got %+v", extra)
	case <-time.After(100 * time.Millisecond):
	}

	al.resetMessageToolRound(sessionKey)
	if mt.ShouldSuppressReplyTo(sessionKey, "telegram", "123") {
		t.Fatal("expected resetMessageToolRound to clear support agent's message tracker")
	}
}
