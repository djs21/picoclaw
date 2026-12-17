package agent

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/sipeed/picoclaw/pkg/logger"
	"github.com/sipeed/picoclaw/pkg/memory"
	"github.com/sipeed/picoclaw/pkg/providers"
	"github.com/sipeed/picoclaw/pkg/sessionnotes"
)

const notebookObserverTemperature = 0.2

// notebookObserver calls the session agent's provider to record validated
// observations for one bounded transcript chunk.
type notebookObserver struct {
	al       *AgentLoop
	settings sessionnotes.Settings
}

func newNotebookObserver(al *AgentLoop, settings sessionnotes.Settings) *notebookObserver {
	return &notebookObserver{al: al, settings: settings}
}

// Observe runs one synchronous observer pass. On any failure it logs a warning,
// writes no ledger line, and returns false.
func (o *notebookObserver) Observe(
	ctx context.Context,
	sessionKey string,
	chunk sessionnotes.Chunk,
) (sessionnotes.ObserverPass, bool) {
	fail := func(reason string, err error) (sessionnotes.ObserverPass, bool) {
		fields := map[string]any{
			"session_key": sessionKey,
			"reason":      reason,
		}
		if err != nil {
			fields["error"] = err.Error()
		}
		logger.WarnCF("agent", "notebook observer skipped", fields)
		return sessionnotes.ObserverPass{}, false
	}

	if o == nil || o.al == nil {
		return fail("no_agent_loop", nil)
	}
	if len(chunk.SourceIndices) == 0 {
		return fail("empty_chunk", nil)
	}
	agent := o.al.agentForSession(sessionKey)
	if agent == nil || agent.Provider == nil {
		return fail("provider_unavailable", nil)
	}
	model := strings.TrimSpace(agent.Model)
	if model == "" {
		model = strings.TrimSpace(agent.Provider.GetDefaultModel())
	}
	if model == "" {
		return fail("model_unavailable", nil)
	}

	timeout := time.Duration(o.settings.ObserverTimeoutSeconds) * time.Second
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	resp, err := agent.Provider.Chat(callCtx, []providers.Message{
		{
			Role:    "system",
			Content: sessionnotes.ObserverSystemPrompt(),
		},
		{
			Role:    "user",
			Content: sessionnotes.BuildObserverPrompt(chunk),
		},
	}, nil, model, map[string]any{"temperature": notebookObserverTemperature})
	if err != nil {
		return fail("provider_error", err)
	}
	if resp == nil {
		return fail("nil_response", nil)
	}
	content := strings.TrimSpace(resp.Content)
	if content == "" {
		return fail("empty_response", nil)
	}
	observations, err := sessionnotes.ParseObserverResponse(sessionKey, content, chunk.SourceIndices)
	if err != nil {
		return fail("invalid_response", err)
	}

	pass := sessionnotes.ObserverPass{
		Type:           sessionnotes.ObserverPassType,
		CoveredThrough: chunk.CoveredThrough,
		CreatedAt:      time.Now().UTC(),
		Observations:   observations,
	}
	sidecar := sessionnotesPath(agent.Workspace, sessionKey)
	if err := sessionnotes.NewStore(sidecar).Append(sessionKey, pass); err != nil {
		return fail("ledger_write_error", err)
	}
	return pass, true
}

func sessionnotesPath(workspace, sessionKey string) string {
	return memory.SessionNotebookPath(filepath.Join(workspace, "sessions"), sessionKey)
}

func (o *notebookObserver) String() string {
	if o == nil {
		return "notebookObserver<nil>"
	}
	return fmt.Sprintf("notebookObserver[timeout=%ds chunk=%d]", o.settings.ObserverTimeoutSeconds, o.settings.ObserverChunkMaxTokens)
}
