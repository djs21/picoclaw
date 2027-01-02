package gateway

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sipeed/picoclaw/pkg/agent"
	"github.com/sipeed/picoclaw/pkg/bus"
	"github.com/sipeed/picoclaw/pkg/config"
	"github.com/sipeed/picoclaw/pkg/cron"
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
