package gateway

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sipeed/picoclaw/pkg/agent"
	"github.com/sipeed/picoclaw/pkg/bus"
	"github.com/sipeed/picoclaw/pkg/channels"
	"github.com/sipeed/picoclaw/pkg/config"
	"github.com/sipeed/picoclaw/pkg/cron"
	"github.com/sipeed/picoclaw/pkg/media"
	"github.com/sipeed/picoclaw/pkg/providers"
)

type cronTestProvider struct {
	mu       sync.Mutex
	calls    int
	useTool  bool
	response string
	err      error
}

func (p *cronTestProvider) Chat(
	_ context.Context,
	_ []providers.Message,
	_ []providers.ToolDefinition,
	_ string,
	_ map[string]any,
) (*providers.LLMResponse, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	if p.err != nil {
		return nil, p.err
	}
	if p.useTool && p.calls == 1 {
		return &providers.LLMResponse{
			ToolCalls: []providers.ToolCall{{
				ID:   "call-msg-1",
				Type: "function",
				Name: "message",
				Arguments: map[string]any{
					"channel": "cli",
					"chat_id": "direct",
					"content": "sent via tool",
				},
			}},
		}, nil
	}
	return &providers.LLMResponse{Content: p.response}, nil
}

func (p *cronTestProvider) GetDefaultModel() string { return "test-model" }

func TestSetupCronTool_SeparatesExecutionAndNotificationStatus(t *testing.T) {
	ws := t.TempDir()
	cfg := config.DefaultConfig()
	cfg.Agents.Defaults.Workspace = ws
	cfg.Agents.Defaults.ModelName = "test-model"
	cfg.Tools.Cron.Enabled = true
	cfg.Tools.Cron.AllowCommand = true
	cfg.Tools.Exec.Enabled = true

	msgBus := bus.NewMessageBus()
	provider := &cronTestProvider{}
	al := agent.NewAgentLoop(cfg, msgBus, provider)
	t.Cleanup(al.Close)

	cs, err := setupCronTool(al, msgBus, ws, true, 5*time.Second, cfg)
	if err != nil {
		t.Fatalf("setupCronTool: %v", err)
	}

	everyMS := int64(60_000)
	cmdOK, err := cs.AddJob("CmdOK", cron.CronSchedule{Kind: "every", EveryMS: &everyMS}, "run", "cli", "direct")
	if err != nil {
		t.Fatalf("AddJob cmdOK: %v", err)
	}
	cmdOK.Payload.Command = "echo ok"
	if err := cs.UpdateJob(cmdOK); err != nil {
		t.Fatalf("UpdateJob cmdOK: %v", err)
	}

	cmdFail, err := cs.AddJob("CmdFail", cron.CronSchedule{Kind: "every", EveryMS: &everyMS}, "fail", "cli", "direct")
	if err != nil {
		t.Fatalf("AddJob cmdFail: %v", err)
	}
	cmdFail.Payload.Command = "false"
	if err := cs.UpdateJob(cmdFail); err != nil {
		t.Fatalf("UpdateJob cmdFail: %v", err)
	}

	agentJob, err := cs.AddJob("AgentTurn", cron.CronSchedule{Kind: "every", EveryMS: &everyMS}, "hello", "cli", "direct")
	if err != nil {
		t.Fatalf("AddJob agentJob: %v", err)
	}

	// Failing command with open bus records execution error and queued error notice.
	if err := cs.RunJobNow(cmdFail.ID); err == nil {
		t.Fatal("expected failed command to return error from RunJobNow")
	}
	gotFail, _ := cs.GetJob(cmdFail.ID)
	if gotFail.State.LastStatus != "error" || gotFail.State.LastNotificationStatus != cron.NotificationStatusQueued {
		t.Fatalf("failed cmd state = %+v", gotFail.State)
	}
	select {
	case msg := <-msgBus.OutboundChan():
		if !strings.Contains(msg.Content, "Error executing scheduled command") {
			t.Fatalf("unexpected failed cmd notice = %q", msg.Content)
		}
	case <-time.After(time.Second):
		t.Fatal("expected queued error notice for failed command")
	}

	// Duplicate final reply skipped when the agent already sent via message tool.
	provider.mu.Lock()
	provider.calls = 0
	provider.useTool = true
	provider.response = "duplicate summary"
	provider.mu.Unlock()
	if err := cs.RunJobNow(agentJob.ID); err != nil {
		t.Fatalf("message-tool agent RunJobNow: %v", err)
	}
	gotAgent, _ := cs.GetJob(agentJob.ID)
	if gotAgent.State.LastStatus != "ok" || gotAgent.State.LastNotificationStatus != cron.NotificationStatusSkipped {
		t.Fatalf("message-tool agent state = %+v", gotAgent.State)
	}
	select {
	case msg := <-msgBus.OutboundChan():
		if msg.Content != "sent via tool" {
			t.Fatalf("outbound content = %q, want sent via tool", msg.Content)
		}
	case <-time.After(time.Second):
		t.Fatal("expected message tool outbound")
	}

	// Close outbound bus: successful command and non-empty agent turn keep ok execution status
	// while recording notification failure separately without altering the existing schedule.
	msgBus.Close()
	origNext := *cmdOK.State.NextRunAtMS
	if err := cs.RunJobNow(cmdOK.ID); err != nil {
		t.Fatalf("RunJobNow cmdOK with closed bus should keep execution ok: %v", err)
	}
	gotCmdOK, _ := cs.GetJob(cmdOK.ID)
	if gotCmdOK.State.LastStatus != "ok" || gotCmdOK.State.LastError != "" {
		t.Fatalf("cmdOK execution state = %+v", gotCmdOK.State)
	}
	if gotCmdOK.State.LastNotificationStatus != cron.NotificationStatusError ||
		!strings.Contains(gotCmdOK.State.LastNotificationError, "closed") {
		t.Fatalf("cmdOK notification state = %+v", gotCmdOK.State)
	}
	if gotCmdOK.State.NextRunAtMS == nil || *gotCmdOK.State.NextRunAtMS != origNext {
		t.Fatalf("cmdOK schedule changed from %d to %v", origNext, gotCmdOK.State.NextRunAtMS)
	}

	provider.mu.Lock()
	provider.calls = 0
	provider.useTool = false
	provider.response = "non-empty reply"
	provider.mu.Unlock()
	if err := cs.RunJobNow(agentJob.ID); err != nil {
		t.Fatalf("RunJobNow agentJob with closed bus should keep execution ok: %v", err)
	}
	gotAgentFail, _ := cs.GetJob(agentJob.ID)
	if gotAgentFail.State.LastStatus != "ok" || gotAgentFail.State.LastNotificationStatus != cron.NotificationStatusError {
		t.Fatalf("agentJob state with closed bus = %+v", gotAgentFail.State)
	}
}

type gatewayMockChannel struct {
	channels.BaseChannel
	name   string
	maxLen int
	mu     sync.Mutex
	sent   []string
	sendFn func(ctx context.Context, msg bus.OutboundMessage, call int) error
}

func (c *gatewayMockChannel) Name() string          { return c.name }
func (c *gatewayMockChannel) MaxMessageLength() int { return c.maxLen }
func (c *gatewayMockChannel) Start(context.Context) error {
	c.SetRunning(true)
	return nil
}
func (c *gatewayMockChannel) Stop(context.Context) error {
	c.SetRunning(false)
	return nil
}
func (c *gatewayMockChannel) Send(ctx context.Context, msg bus.OutboundMessage) ([]string, error) {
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

type cronMessageInteractionProvider struct {
	mu       sync.Mutex
	calls    int
	channel  string
	chatID   string
	content  string
	response string
}

func (p *cronMessageInteractionProvider) Chat(
	_ context.Context,
	_ []providers.Message,
	_ []providers.ToolDefinition,
	_ string,
	_ map[string]any,
) (*providers.LLMResponse, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	if p.calls == 1 {
		return &providers.LLMResponse{
			ToolCalls: []providers.ToolCall{{
				ID:   "call-msg-1",
				Type: "function",
				Name: "message",
				Arguments: map[string]any{
					"channel": p.channel,
					"chat_id": p.chatID,
					"content": p.content,
				},
			}},
		}, nil
	}
	return &providers.LLMResponse{Content: p.response}, nil
}

func (p *cronMessageInteractionProvider) GetDefaultModel() string { return "test-model" }

func TestSetupCronTool_MessageToolInteractions(t *testing.T) {
	t.Run("partial delivery suppresses duplicate resend and records notification error", func(t *testing.T) {
		ws := t.TempDir()
		cfg := config.DefaultConfig()
		cfg.Agents.Defaults.Workspace = ws
		cfg.Agents.Defaults.ModelName = "test-model"
		cfg.Tools.Cron.Enabled = true
		cfg.Tools.Message.Enabled = true

		msgBus := bus.NewMessageBus()
		provider := &cronMessageInteractionProvider{
			channel:  "telegram",
			chatID:   "-1001",
			content:  "abcdefgh",
			response: "partial failure summary",
		}
		al := agent.NewAgentLoop(cfg, msgBus, provider)
		t.Cleanup(al.Close)

		ch := &gatewayMockChannel{
			name:   "telegram",
			maxLen: 4,
			sendFn: func(_ context.Context, _ bus.OutboundMessage, call int) error {
				if call == 2 {
					return channels.ErrSendFailed
				}
				return nil
			},
		}
		cm, err := channels.NewManager(&config.Config{}, msgBus, media.NewFileMediaStore())
		if err != nil {
			t.Fatalf("NewManager: %v", err)
		}
		cm.RegisterChannel("telegram", ch)
		if err := cm.StartAll(context.Background()); err != nil {
			t.Fatalf("StartAll: %v", err)
		}
		t.Cleanup(func() { _ = cm.StopAll(context.Background()) })
		al.SetChannelManager(cm)

		cs, err := setupCronTool(al, msgBus, ws, true, 5*time.Second, cfg)
		if err != nil {
			t.Fatalf("setupCronTool: %v", err)
		}
		everyMS := int64(60_000)
		job, err := cs.AddJob("PartialMsg", cron.CronSchedule{Kind: "every", EveryMS: &everyMS}, "send", "telegram", "-1001")
		if err != nil {
			t.Fatalf("AddJob: %v", err)
		}

		if err := cs.RunJobNow(job.ID); err != nil {
			t.Fatalf("RunJobNow: %v", err)
		}
		got, _ := cs.GetJob(job.ID)
		if got.State.LastStatus != "ok" {
			t.Fatalf("LastStatus = %q, want ok", got.State.LastStatus)
		}
		if got.State.LastNotificationStatus != cron.NotificationStatusError ||
			!strings.Contains(got.State.LastNotificationError, "partial text delivery") {
			t.Fatalf("unexpected notification state after partial delivery: %+v", got.State)
		}
		select {
		case extra := <-msgBus.OutboundChan():
			t.Fatalf("unexpected duplicate outbound after partial delivery: %+v", extra)
		case <-time.After(100 * time.Millisecond):
		}
	})

	t.Run("bus-only queued message suppresses duplicate final reply", func(t *testing.T) {
		ws := t.TempDir()
		cfg := config.DefaultConfig()
		cfg.Agents.Defaults.Workspace = ws
		cfg.Agents.Defaults.ModelName = "test-model"
		cfg.Tools.Cron.Enabled = true
		cfg.Tools.Message.Enabled = true

		msgBus := bus.NewMessageBus()
		provider := &cronMessageInteractionProvider{
			channel:  "telegram",
			chatID:   "-1001",
			content:  "queued via message",
			response: "duplicate summary",
		}
		al := agent.NewAgentLoop(cfg, msgBus, provider)
		t.Cleanup(al.Close)

		cs, err := setupCronTool(al, msgBus, ws, true, 5*time.Second, cfg)
		if err != nil {
			t.Fatalf("setupCronTool: %v", err)
		}
		everyMS := int64(60_000)
		job, err := cs.AddJob("QueuedMsg", cron.CronSchedule{Kind: "every", EveryMS: &everyMS}, "send", "telegram", "-1001")
		if err != nil {
			t.Fatalf("AddJob: %v", err)
		}

		if err := cs.RunJobNow(job.ID); err != nil {
			t.Fatalf("RunJobNow: %v", err)
		}
		got, _ := cs.GetJob(job.ID)
		if got.State.LastStatus != "ok" || got.State.LastNotificationStatus != cron.NotificationStatusSkipped {
			t.Fatalf("unexpected state for queued message tool: %+v", got.State)
		}
		select {
		case msg := <-msgBus.OutboundChan():
			if msg.Content != "queued via message" {
				t.Fatalf("outbound content = %q, want queued via message", msg.Content)
			}
		case <-time.After(time.Second):
			t.Fatal("expected queued outbound from message tool")
		}
		select {
		case extra := <-msgBus.OutboundChan():
			t.Fatalf("unexpected duplicate final outbound: %+v", extra)
		case <-time.After(100 * time.Millisecond):
		}
	})

	t.Run("total message failure queues fallback final reply", func(t *testing.T) {
		ws := t.TempDir()
		cfg := config.DefaultConfig()
		cfg.Agents.Defaults.Workspace = ws
		cfg.Agents.Defaults.ModelName = "test-model"
		cfg.Tools.Cron.Enabled = true
		cfg.Tools.Message.Enabled = true

		msgBus := bus.NewMessageBus()
		provider := &cronMessageInteractionProvider{
			channel:  "pico",
			chatID:   "pico:1",
			content:  "hello",
			response: "delivery failed fallback",
		}
		al := agent.NewAgentLoop(cfg, msgBus, provider)
		t.Cleanup(al.Close)

		ch := &gatewayMockChannel{
			name: "pico",
			sendFn: func(_ context.Context, _ bus.OutboundMessage, _ int) error {
				return errors.Join(channels.ErrNoActiveConnections, channels.ErrSendFailed)
			},
		}
		cm, err := channels.NewManager(&config.Config{}, msgBus, media.NewFileMediaStore())
		if err != nil {
			t.Fatalf("NewManager: %v", err)
		}
		cm.RegisterChannel("pico", ch)
		if err := cm.StartAll(context.Background()); err != nil {
			t.Fatalf("StartAll: %v", err)
		}
		t.Cleanup(func() { _ = cm.StopAll(context.Background()) })
		al.SetChannelManager(cm)

		cs, err := setupCronTool(al, msgBus, ws, true, 5*time.Second, cfg)
		if err != nil {
			t.Fatalf("setupCronTool: %v", err)
		}
		everyMS := int64(60_000)
		job, err := cs.AddJob("FailMsg", cron.CronSchedule{Kind: "every", EveryMS: &everyMS}, "send", "pico", "pico:1")
		if err != nil {
			t.Fatalf("AddJob: %v", err)
		}

		if err := cs.RunJobNow(job.ID); err != nil {
			t.Fatalf("RunJobNow: %v", err)
		}
		got, _ := cs.GetJob(job.ID)
		if got.State.LastStatus != "ok" || got.State.LastNotificationStatus != cron.NotificationStatusQueued {
			t.Fatalf("unexpected state after total message failure: %+v", got.State)
		}
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			ch.mu.Lock()
			gotSent := append([]string(nil), ch.sent...)
			ch.mu.Unlock()
			if slices.Contains(gotSent, "delivery failed fallback") {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		ch.mu.Lock()
		gotSent := append([]string(nil), ch.sent...)
		ch.mu.Unlock()
		t.Fatalf("expected fallback outbound reply after total message failure, sent=%v", gotSent)
	})
}
