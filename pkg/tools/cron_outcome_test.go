package tools

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sipeed/picoclaw/pkg/bus"
	"github.com/sipeed/picoclaw/pkg/config"
	"github.com/sipeed/picoclaw/pkg/cron"
)

func TestCronJobSeparatesNotificationFailureFromExecution(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Tools.Cron.AllowCommand = true
	tool := newTestCronToolWithConfig(t, cfg)
	tool.msgBus.Close()
	job := &cron.CronJob{ID: "job", Payload: cron.CronPayload{Command: "echo dummy", Channel: "cli"}}
	got := tool.ExecuteJob(context.Background(), job)
	if got.ExecutionErr != nil ||
		got.NotificationStatus != cron.NotificationStatusError ||
		!errors.Is(got.NotificationErr, bus.ErrBusClosed) {
		t.Fatalf("successful command with closed outbound bus: %+v", got)
	}
}

func TestCronJobReportsNotificationStatus(t *testing.T) {
	t.Run("command output queued", func(t *testing.T) {
		cfg := config.DefaultConfig()
		cfg.Tools.Cron.AllowCommand = true
		tool := newTestCronToolWithConfig(t, cfg)
		job := &cron.CronJob{ID: "cmd-ok", Payload: cron.CronPayload{Command: "echo ok", Channel: "cli"}}
		got := tool.ExecuteJob(context.Background(), job)
		if got.ExecutionErr != nil || got.NotificationErr != nil || got.NotificationStatus != cron.NotificationStatusQueued {
			t.Fatalf("got %+v, want queued notification without errors", got)
		}
	})

	t.Run("agent empty and duplicate replies skipped", func(t *testing.T) {
		for _, tc := range []struct {
			name     string
			executor *stubJobExecutor
		}{
			{name: "empty", executor: &stubJobExecutor{}},
			{name: "alreadySent", executor: &stubJobExecutor{response: "done", alreadySent: true}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				tool := newTestCronToolWithExecutorAndConfig(t, tc.executor, config.DefaultConfig())
				job := &cron.CronJob{ID: "agent-skip", Payload: cron.CronPayload{Message: "hi", Channel: "cli"}}
				got := tool.ExecuteJob(context.Background(), job)
				if got.ExecutionErr != nil || got.NotificationErr != nil || got.NotificationStatus != cron.NotificationStatusSkipped {
					t.Fatalf("got %+v, want skipped notification without errors", got)
				}
			})
		}
	})

	t.Run("agent publish error recorded separately", func(t *testing.T) {
		executor := &stubJobExecutor{response: "reply", publishErr: bus.ErrBusClosed}
		tool := newTestCronToolWithExecutorAndConfig(t, executor, config.DefaultConfig())
		job := &cron.CronJob{ID: "agent-pub-err", Payload: cron.CronPayload{Message: "hi", Channel: "cli"}}
		got := tool.ExecuteJob(context.Background(), job)
		if got.ExecutionErr != nil ||
			got.NotificationStatus != cron.NotificationStatusError ||
			!errors.Is(got.NotificationErr, bus.ErrBusClosed) {
			t.Fatalf("got %+v, want ok execution + bus closed notification error", got)
		}
	})

	t.Run("policy denial preserves notification outcome", func(t *testing.T) {
		cfg := config.DefaultConfig()
		cfg.Tools.Cron.AllowCommand = false
		tool := newTestCronToolWithConfig(t, cfg)
		job := &cron.CronJob{ID: "cmd-deny", Payload: cron.CronPayload{Command: "echo no", Channel: "cli"}}
		got := tool.ExecuteJob(context.Background(), job)
		if got.ExecutionErr == nil || got.NotificationErr != nil || got.NotificationStatus != cron.NotificationStatusQueued {
			t.Fatalf("got %+v, want execution error + queued denial notice", got)
		}

		tool.msgBus.Close()
		gotClosed := tool.ExecuteJob(context.Background(), job)
		if gotClosed.ExecutionErr == nil ||
			gotClosed.NotificationStatus != cron.NotificationStatusError ||
			!errors.Is(gotClosed.NotificationErr, bus.ErrBusClosed) {
			t.Fatalf("got %+v, want execution error + notification error", gotClosed)
		}
	})

	t.Run("manual run tool action reports queued and notification failure honestly", func(t *testing.T) {
		cfg := config.DefaultConfig()
		cfg.Tools.Cron.AllowCommand = true
		tool := newTestCronToolWithConfig(t, cfg)
		tool.cronService.SetOnJobOutcome(func(job *cron.CronJob) cron.JobExecutionOutcome {
			got := tool.ExecuteJob(context.Background(), job)
			return cron.JobExecutionOutcome{
				ExecutionErr:       got.ExecutionErr,
				NotificationStatus: got.NotificationStatus,
				NotificationErr:    got.NotificationErr,
			}
		})
		job := addTestCronJob(t, tool, "manual", "cli", "direct", "echo manual")

		resQueued := tool.Execute(context.Background(), map[string]any{"action": "run", "job_id": job.ID})
		if resQueued.IsError || !strings.Contains(resQueued.ForLLM, "queued; delivery unconfirmed") {
			t.Fatalf("queued manual run = %+v", resQueued)
		}

		tool.msgBus.Close()
		resNotifyFail := tool.Execute(context.Background(), map[string]any{"action": "run", "job_id": job.ID})
		if resNotifyFail.IsError ||
			!strings.Contains(resNotifyFail.ForLLM, "execution ok") ||
			!strings.Contains(resNotifyFail.ForLLM, "notification failed") {
			t.Fatalf("notification-failed manual run = %+v", resNotifyFail)
		}
	})
}

func TestCronJobReportsExecutionOutcome(t *testing.T) {
	for _, tc := range []struct {
		name, command string
		exec, allow   bool
		agentErr      error
		wantErr       bool
	}{
		{name: "disabled exec", command: "echo dummy", wantErr: true},
		{name: "denied command", command: "echo dummy", exec: true, wantErr: true},
		{name: "command failed", command: "false", exec: true, allow: true, wantErr: true},
		{name: "command succeeded", command: "echo dummy", exec: true, allow: true},
		{name: "agent failed", agentErr: errors.New("test provider failed"), wantErr: true},
		{name: "agent succeeded"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.DefaultConfig()
			cfg.Tools.Exec.Enabled = tc.exec
			cfg.Tools.Cron.AllowCommand = tc.allow
			tool := newTestCronToolWithExecutorAndConfig(t, &stubJobExecutor{err: tc.agentErr}, cfg)
			job := &cron.CronJob{ID: "job", Payload: cron.CronPayload{Command: tc.command, Channel: "cli"}}
			outcome := tool.ExecuteJob(context.Background(), job)
			if (outcome.ExecutionErr != nil) != tc.wantErr {
				t.Fatalf("execution error = %v, want failure %v", outcome.ExecutionErr, tc.wantErr)
			}
		})
	}
}

func TestCronTool_StatusConsumersHandleNotificationFailureAndLegacyStore(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "jobs.json")
	storeJSON := `{
  "version": 1,
  "jobs": [
    {
      "id": "legacy-job",
      "name": "Legacy",
      "enabled": true,
      "schedule": {"kind": "every", "everyMs": 60000},
      "payload": {"kind": "agent_turn", "message": "ping", "channel": "telegram", "to": "chat-1"},
      "state": {"nextRunAtMs": 1900000000000, "lastRunAtMs": 1700000000000, "lastStatus": "ok"}
    },
    {
      "id": "notify-err-job",
      "name": "NotifyFailed",
      "enabled": true,
      "schedule": {"kind": "every", "everyMs": 60000},
      "payload": {"kind": "agent_turn", "message": "ping2", "channel": "telegram", "to": "chat-1"},
      "state": {
        "nextRunAtMs": 1900000060000,
        "lastRunAtMs": 1700000000000,
        "lastStatus": "ok",
        "lastNotificationStatus": "error",
        "lastNotificationError": "message bus closed"
      }
    }
  ]
}`
	if err := os.WriteFile(storePath, []byte(storeJSON), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	cs := cron.NewCronService(storePath, nil)
	tool, err := NewCronTool(cs, nil, bus.NewMessageBus(), t.TempDir(), true, 0, config.DefaultConfig())
	if err != nil {
		t.Fatalf("NewCronTool: %v", err)
	}

	ctx := WithToolContext(context.Background(), "telegram", "chat-1")
	listRes := tool.Execute(ctx, map[string]any{"action": "list"})
	if listRes.IsError || !strings.Contains(listRes.ForLLM, "legacy-job") || !strings.Contains(listRes.ForLLM, "notify-err-job") {
		t.Fatalf("list failed: %+v", listRes)
	}

	getRes := tool.Execute(ctx, map[string]any{"action": "get", "job_id": "notify-err-job"})
	if getRes.IsError {
		t.Fatalf("get failed: %+v", getRes)
	}
	var got cron.CronJob
	if err := json.Unmarshal([]byte(getRes.ForLLM), &got); err != nil {
		t.Fatalf("unmarshal get JSON: %v", err)
	}
	if got.State.LastStatus != "ok" ||
		got.State.LastNotificationStatus != cron.NotificationStatusError ||
		got.State.LastNotificationError != "message bus closed" ||
		got.State.NextRunAtMS == nil || *got.State.NextRunAtMS != 1900000060000 {
		t.Fatalf("unexpected get job state: %+v", got.State)
	}

	updRes := tool.Execute(ctx, map[string]any{"action": "update", "job_id": "notify-err-job", "message": "ping2-updated"})
	if updRes.IsError {
		t.Fatalf("update failed: %+v", updRes)
	}
	updated, ok := cs.GetJob("notify-err-job")
	if !ok {
		t.Fatal("updated job missing")
	}
	if updated.State.LastStatus != "ok" ||
		updated.State.LastNotificationStatus != cron.NotificationStatusError ||
		updated.State.NextRunAtMS == nil || *updated.State.NextRunAtMS != 1900000060000 {
		t.Fatalf("update altered status or schedule: %+v", updated.State)
	}
}
