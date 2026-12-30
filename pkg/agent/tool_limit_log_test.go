package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sipeed/picoclaw/pkg/bus"
	"github.com/sipeed/picoclaw/pkg/config"
	"github.com/sipeed/picoclaw/pkg/logger"
)

func TestToolLimit_EmitsWarningLog(t *testing.T) {
	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "test.log")
	if err := logger.EnableFileLogging(logPath); err != nil {
		t.Fatalf("EnableFileLogging: %v", err)
	}
	defer logger.DisableFileLogging()

	cfg := &config.Config{
		Agents: config.AgentsConfig{
			Defaults: config.AgentDefaults{
				Workspace:         tmpDir,
				ModelName:         "test-model",
				MaxTokens:         4096,
				MaxToolIterations: 1,
			},
		},
	}

	al := NewAgentLoop(cfg, bus.NewMessageBus(), &toolLimitOnlyProvider{})
	al.RegisterTool(&toolLimitTestTool{})

	resp, err := al.ProcessDirectWithChannel(context.Background(), "hello", "tool-limit-log", "test", "chat-log")
	if err != nil {
		t.Fatalf("ProcessDirectWithChannel failed: %v", err)
	}
	if resp != toolLimitResponse {
		t.Fatalf("response = %q, want %q", resp, toolLimitResponse)
	}

	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("ReadFile log: %v", err)
	}
	text := string(data)
	for _, want := range []string{
		"Reached max_tool_iterations without final response",
		`"max_iterations":1`,
		`"chat_id":"chat-log"`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("expected log to contain %q, got:\n%s", want, text)
		}
	}
}
