package tools

import (
	"context"
	"errors"
	"testing"

	"github.com/sipeed/picoclaw/pkg/config"
	"github.com/sipeed/picoclaw/pkg/cron"
)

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
