package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"path/filepath"
	"sync"

	runtimeevents "github.com/sipeed/picoclaw/pkg/events"
	"github.com/sipeed/picoclaw/pkg/logger"
	"github.com/sipeed/picoclaw/pkg/memory"
	"github.com/sipeed/picoclaw/pkg/providers"
	"github.com/sipeed/picoclaw/pkg/sessionnotes"
	"github.com/sipeed/picoclaw/pkg/vcc"
)

const notebookLockShards = 64

type notebookSessionLocks struct {
	locks [notebookLockShards]sync.Mutex
}

func (l *notebookSessionLocks) lock(key string) func() {
	h := fnv.New32a()
	_, _ = h.Write([]byte(key))
	mu := &l.locks[h.Sum32()%notebookLockShards]
	mu.Lock()
	return mu.Unlock
}

// notebookContextManager composes a session notebook section with the
// deterministic VCC summary. Only the synchronous observer calls an LLM.
type notebookContextManager struct {
	al       *AgentLoop
	settings sessionnotes.Settings
	locks    notebookSessionLocks
}

func newNotebookContextManager(cfg json.RawMessage, al *AgentLoop) (ContextManager, error) {
	if al == nil {
		return nil, fmt.Errorf("notebook: AgentLoop is required")
	}
	settings := sessionnotes.DefaultSettings()
	if len(cfg) > 0 {
		parsed, err := sessionnotes.ParseSettings(cfg)
		if err != nil {
			return nil, fmt.Errorf("notebook: parse settings: %w", err)
		}
		settings = parsed
	}
	return &notebookContextManager{al: al, settings: settings}, nil
}

func (m *notebookContextManager) sessionsFor(key string) (*AgentInstance, error) {
	agent := m.al.agentForSession(key)
	if agent == nil || agent.Sessions == nil {
		return nil, fmt.Errorf("notebook: sessions not initialized")
	}
	return agent, nil
}

// Assemble returns the persistent session history and summary unchanged.
func (m *notebookContextManager) Assemble(_ context.Context, req *AssembleRequest) (*AssembleResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("notebook assemble: nil request")
	}
	agent, err := m.sessionsFor(req.SessionKey)
	if err != nil {
		return nil, err
	}
	return &AssembleResponse{
		History: agent.Sessions.GetHistory(req.SessionKey),
		Summary: agent.Sessions.GetSummary(req.SessionKey),
	}, nil
}

// Compact runs one synchronous observer pass over uncovered entries, compiles
// the VCC summary, persists the combined summary, and truncates active history.
func (m *notebookContextManager) Compact(ctx context.Context, req *CompactRequest) error {
	if req == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	unlock := m.locks.lock(req.SessionKey)
	defer unlock()

	agent, err := m.sessionsFor(req.SessionKey)
	if err != nil {
		return err
	}
	history := agent.Sessions.GetHistory(req.SessionKey)
	if len(history) == 0 {
		return nil
	}
	switch req.Reason {
	case ContextCompressReasonSummarize:
		threshold := agent.ContextWindow * agent.SummarizeTokenPercent / 100
		if len(history) <= agent.SummarizeMessageThreshold && estimateHistoryTokensVCC(history) <= threshold {
			return nil
		}
	case ContextCompressReasonProactive, ContextCompressReasonRetry:
	}
	offset := 0
	if provider, ok := agent.Sessions.(historyOffsetProvider); ok {
		offset = provider.HistoryOffset(req.SessionKey)
	}
	cutEnd := offset + len(history) - 1
	sessionsDir := filepath.Join(agent.Workspace, "sessions")
	store := sessionnotes.NewStore(memory.SessionNotebookPath(sessionsDir, req.SessionKey))
	proj, err := store.Project()
	if err != nil {
		logger.WarnCF("agent", "notebook ledger read failed; continuing without notebook", map[string]any{
			"session_key": req.SessionKey, "error": err.Error(),
		})
		proj = sessionnotes.Projection{Observations: []sessionnotes.Observation{}, Coverage: -1}
	}

	if proj.Coverage < cutEnd || proj.Coverage < 0 {
		entries, _, loadErr := vcc.LoadEntries(memory.SessionJSONLPath(sessionsDir, req.SessionKey))
		if loadErr != nil {
			logger.WarnCF("agent", "notebook transcript read failed; skipping observer", map[string]any{
				"session_key": req.SessionKey, "error": loadErr.Error(),
			})
		} else if chunk, ok := sessionnotes.SelectChunk(entries, proj.Coverage, cutEnd, m.settings.ObserverChunkMaxTokens); ok {
			pass, recorded := newNotebookObserver(m.al, m.settings).Observe(ctx, req.SessionKey, chunk)
			if recorded {
				proj.Coverage = pass.CoveredThrough
				seen := make(map[string]struct{}, len(proj.Observations))
				for _, obs := range proj.Observations {
					seen[obs.ID] = struct{}{}
				}
				for _, obs := range pass.Observations {
					if _, ok := seen[obs.ID]; !ok {
						seen[obs.ID] = struct{}{}
						proj.Observations = append(proj.Observations, obs)
					}
				}
			}
		}
	}

	recallNote := vcc.TRANSCRIPT_NOTE
	if agent.Tools != nil && agent.Tools.HasRegistered("vcc_recall") {
		recallNote = vcc.RECALL_NOTE
	}
	stored := agent.Sessions.GetSummary(req.SessionKey)
	_, prevVCC, _ := sessionnotes.SplitSummary(stored)
	vccSummary, err := compileVCC(history, prevVCC, offset, recallNote)
	if err != nil {
		return err
	}

	totalBudget := m.settings.SummaryMaxTokens
	if req.Budget > 0 && req.Budget < totalBudget {
		totalBudget = req.Budget
	}
	vccBudget := sessionnotes.VCCBudget(totalBudget, m.settings.VCCBudgetRatio)
	if vccSummary != "" && vccBudget > 0 {
		vccSummary = fitSummaryToBudget(vccSummary, history, prevVCC, vccBudget, offset, recallNote)
	}
	memoryBudget := sessionnotes.MemoryBudget(totalBudget, vcc.EstimateTokensFromChars(len([]rune(vccSummary))))
	memoryPart := sessionnotes.RenderNotebookSection(proj.Observations, memoryBudget)
	summary := sessionnotes.JoinSummary(memoryPart, vccSummary)
	if summary == "" {
		return nil
	}
	if err := m.persistAndEmit(agent, req, history, summary); err != nil {
		return err
	}
	return nil
}

func (m *notebookContextManager) persistAndEmit(
	agent *AgentInstance,
	req *CompactRequest,
	history []providers.Message,
	summary string,
) error {
	agent.Sessions.SetSummary(req.SessionKey, summary)
	agent.Sessions.TruncateHistory(req.SessionKey, 0)
	if err := agent.Sessions.Save(req.SessionKey); err != nil {
		return fmt.Errorf("notebook compact: save session: %w", err)
	}
	dropped := len(history)
	m.al.emitEvent(
		runtimeevents.KindAgentContextCompress,
		m.al.newTurnEventScope(agent.ID, req.SessionKey, nil).meta(0, "notebookCompact", "turn.context.compress"),
		ContextCompressPayload{
			Reason:            req.Reason,
			DroppedMessages:   dropped,
			RemainingMessages: 0,
		},
	)
	m.al.emitEvent(
		runtimeevents.KindAgentSessionSummarize,
		m.al.newTurnEventScope(agent.ID, req.SessionKey, nil).meta(0, "notebookCompact", "turn.session.summarize"),
		SessionSummarizePayload{
			SummarizedMessages: dropped,
			KeptMessages:       0,
			SummaryLen:         len(summary),
			OmittedOversized:   false,
		},
	)
	return nil
}

// Ingest is a no-op because the pipeline persists messages before calling it.
func (m *notebookContextManager) Ingest(_ context.Context, _ *IngestRequest) error {
	return nil
}

// Clear resets the session history and summary and removes the notebook sidecar.
func (m *notebookContextManager) Clear(_ context.Context, sessionKey string) error {
	unlock := m.locks.lock(sessionKey)
	defer unlock()
	agent, err := m.sessionsFor(sessionKey)
	if err != nil {
		return err
	}
	agent.Sessions.SetHistory(sessionKey, []providers.Message{})
	agent.Sessions.SetSummary(sessionKey, "")
	if err := agent.Sessions.Save(sessionKey); err != nil {
		return err
	}
	store := sessionnotes.NewStore(sessionnotesPath(agent.Workspace, sessionKey))
	if err := store.Remove(); err != nil {
		return fmt.Errorf("notebook clear: remove notebook: %w", err)
	}
	return nil
}

func init() {
	if err := RegisterContextManager("notebook", newNotebookContextManager); err != nil {
		panic(fmt.Sprintf("register notebook context manager: %v", err))
	}
}
