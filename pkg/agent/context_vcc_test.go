package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sipeed/picoclaw/pkg/memory"
	"github.com/sipeed/picoclaw/pkg/providers"
	"github.com/sipeed/picoclaw/pkg/session"
)

// ---------------------------------------------------------------------------
// VCC ContextManager factory / registration tests
// ---------------------------------------------------------------------------

func TestVCCContextManager_RegistersAndResolves(t *testing.T) {
	cleanup := resetCMRegistry()
	defer cleanup()

	if err := RegisterContextManager("vcc", newVCCContextManager); err != nil {
		t.Fatalf("register vcc: %v", err)
	}
	f, ok := lookupContextManager("vcc")
	if !ok {
		t.Fatal("expected vcc factory to be registered")
	}
	if f == nil {
		t.Fatal("expected non-nil vcc factory")
	}

	cfg := testConfig(t)
	cfg.Agents.Defaults.ContextManager = "vcc"
	al := newCMTestAgentLoop(cfg)
	if _, ok := al.contextManager.(*vccContextManager); !ok {
		t.Fatalf("expected *vccContextManager, got %T", al.contextManager)
	}
}

func TestVCCContextManager_UnknownFallsBackToLegacy(t *testing.T) {
	cleanup := resetCMRegistry()
	defer cleanup()

	cfg := testConfig(t)
	cfg.Agents.Defaults.ContextManager = "unknown_cm"
	al := newCMTestAgentLoop(cfg)
	if _, ok := al.contextManager.(*legacyContextManager); !ok {
		t.Fatalf("expected fallback to *legacyContextManager, got %T", al.contextManager)
	}
}

func TestVCCContextManager_FactoryErrorFallsBackToLegacy(t *testing.T) {
	cleanup := resetCMRegistry()
	defer cleanup()

	factory := func(cfg json.RawMessage, al *AgentLoop) (ContextManager, error) {
		return nil, os.ErrPermission
	}
	if err := RegisterContextManager("broken_vcc", factory); err != nil {
		t.Fatalf("register failed: %v", err)
	}

	cfg := testConfig(t)
	cfg.Agents.Defaults.ContextManager = "broken_vcc"
	al := newCMTestAgentLoop(cfg)
	if _, ok := al.contextManager.(*legacyContextManager); !ok {
		t.Fatalf("expected fallback to *legacyContextManager on factory error, got %T", al.contextManager)
	}
}

func TestVCCContextManager_ParsesSettings(t *testing.T) {
	al := newCMTestAgentLoop(testConfig(t))

	cm, err := newVCCContextManager(json.RawMessage(`{"smartKeepTail":true}`), al)
	if err != nil {
		t.Fatalf("newVCCContextManager: %v", err)
	}
	vcm, ok := cm.(*vccContextManager)
	if !ok {
		t.Fatalf("expected *vccContextManager, got %T", cm)
	}
	if !vcm.settings.SmartKeepTail {
		t.Fatal("expected SmartKeepTail parsed=true")
	}

	if _, err := newVCCContextManager(json.RawMessage(`{"bad":`), al); err == nil {
		t.Fatal("expected parse error for invalid JSON")
	}
}

// ---------------------------------------------------------------------------
// VCC ContextManager behavior tests
// ---------------------------------------------------------------------------

func vccStoreSession(t *testing.T, al *AgentLoop, key string) {
	t.Helper()
	agent := al.registry.GetDefaultAgent()
	if agent == nil || agent.Sessions == nil {
		t.Fatal("default agent sessions not initialized")
	}
	agent.Sessions.AddFullMessage(key, providers.Message{Role: "user", Content: "Fix the login bug"})
	agent.Sessions.AddFullMessage(key, providers.Message{Role: "assistant", Content: "I will fix it now"})
}

func TestVCCCompact_ProducesSummaryAndPersists(t *testing.T) {
	cleanup := resetCMRegistry()
	defer cleanup()
	if err := RegisterContextManager("vcc", newVCCContextManager); err != nil {
		t.Fatalf("register vcc: %v", err)
	}

	cfg := testConfig(t)
	cfg.Agents.Defaults.ContextManager = "vcc"
	al := newCMTestAgentLoop(cfg)
	cm, ok := al.contextManager.(*vccContextManager)
	if !ok {
		t.Fatalf("expected *vccContextManager, got %T", al.contextManager)
	}

	sessionKey := "vcc-session-1"
	vccStoreSession(t, al, sessionKey)

	if err := cm.Compact(context.Background(), &CompactRequest{
		SessionKey: sessionKey,
		Reason:     ContextCompressReasonSummarize,
	}); err != nil {
		t.Fatalf("compact: %v", err)
	}

	resp, err := cm.Assemble(context.Background(), &AssembleRequest{SessionKey: sessionKey})
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}
	if resp.Summary == "" {
		t.Fatal("expected non-empty summary after compaction")
	}
	if !strings.Contains(resp.Summary, "[Session Goal]") && !strings.Contains(resp.Summary, "Use vcc_recall") {
		t.Fatalf("summary missing [Session Goal] or Use vcc_recall:\n%s", resp.Summary)
	}
	if len(resp.History) != 0 {
		t.Fatalf("expected raw history to be cleared after compaction, got %d messages", len(resp.History))
	}

	agent := al.registry.GetDefaultAgent()
	if got := agent.Sessions.GetSummary(sessionKey); got == "" {
		t.Fatal("expected summary persisted in SessionStore")
	}
}

func TestVCCClear_EmptiesSession(t *testing.T) {
	cleanup := resetCMRegistry()
	defer cleanup()
	if err := RegisterContextManager("vcc", newVCCContextManager); err != nil {
		t.Fatalf("register vcc: %v", err)
	}

	cfg := testConfig(t)
	cfg.Agents.Defaults.ContextManager = "vcc"
	al := newCMTestAgentLoop(cfg)
	cm, ok := al.contextManager.(*vccContextManager)
	if !ok {
		t.Fatalf("expected *vccContextManager, got %T", al.contextManager)
	}

	sessionKey := "vcc-session-clear"
	vccStoreSession(t, al, sessionKey)

	if err := cm.Clear(context.Background(), sessionKey); err != nil {
		t.Fatalf("clear: %v", err)
	}

	resp, err := cm.Assemble(context.Background(), &AssembleRequest{SessionKey: sessionKey})
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}
	if len(resp.History) != 0 {
		t.Fatalf("expected empty history after clear, got %d messages", len(resp.History))
	}
	if resp.Summary != "" {
		t.Fatalf("expected empty summary after clear, got %q", resp.Summary)
	}
}

func TestVCCCompact_PreservesJSONLTranscriptOnDisk(t *testing.T) {
	cleanup := resetCMRegistry()
	defer cleanup()
	if err := RegisterContextManager("vcc", newVCCContextManager); err != nil {
		t.Fatalf("register vcc: %v", err)
	}

	dir := t.TempDir()
	store, err := memory.NewJSONLStore(dir)
	if err != nil {
		t.Fatalf("NewJSONLStore: %v", err)
	}
	defer store.Close()

	cfg := testConfig(t)
	cfg.Agents.Defaults.ContextManager = "vcc"
	al := newCMTestAgentLoop(cfg)
	cm, ok := al.contextManager.(*vccContextManager)
	if !ok {
		t.Fatalf("expected *vccContextManager, got %T", al.contextManager)
	}

	agent := al.registry.GetDefaultAgent()
	agent.Sessions = session.NewJSONLBackend(store)

	sessionKey := "vcc-jsonl-persist"
	vccStoreSession(t, al, sessionKey)
	if err := agent.Sessions.Save(sessionKey); err != nil {
		t.Fatalf("initial save: %v", err)
	}

	files, err := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	if err != nil || len(files) != 1 {
		t.Fatalf("expected 1 jsonl file in %s, got %v (err=%v)", dir, files, err)
	}
	jsonlPath := files[0]

	readLines := func() []string {
		t.Helper()
		raw, err := os.ReadFile(jsonlPath)
		if err != nil {
			t.Fatalf("read %s: %v", jsonlPath, err)
		}
		trimmed := strings.TrimSpace(string(raw))
		if trimmed == "" {
			return nil
		}
		return strings.Split(trimmed, "\n")
	}

	beforeLines := readLines()
	if len(beforeLines) < 2 {
		t.Fatalf("expected at least 2 jsonl lines before compact, got %d", len(beforeLines))
	}

	if err := cm.Compact(context.Background(), &CompactRequest{
		SessionKey: sessionKey,
		Reason:     ContextCompressReasonSummarize,
	}); err != nil {
		t.Fatalf("compact: %v", err)
	}

	if hist := agent.Sessions.GetHistory(sessionKey); len(hist) != 0 {
		t.Fatalf("expected empty GetHistory after compact, got %d", len(hist))
	}

	afterCompactRaw, err := os.ReadFile(jsonlPath)
	if err != nil {
		t.Fatalf("read after compact: %v", err)
	}
	afterCompactContent := string(afterCompactRaw)
	if !strings.Contains(afterCompactContent, "Fix the login bug") || !strings.Contains(afterCompactContent, "I will fix it now") {
		t.Fatalf("expected original transcript messages to remain on disk after compact, got:\n%s", afterCompactContent)
	}
	afterCompactLines := readLines()
	if len(afterCompactLines) < len(beforeLines) {
		t.Fatalf("expected jsonl line count >= %d after compact, got %d", len(beforeLines), len(afterCompactLines))
	}

	agent.Sessions.AddFullMessage(sessionKey, providers.Message{Role: "user", Content: "Follow-up message"})
	if err := agent.Sessions.Save(sessionKey); err != nil {
		t.Fatalf("save after append: %v", err)
	}

	afterAppendRaw, err := os.ReadFile(jsonlPath)
	if err != nil {
		t.Fatalf("read after append: %v", err)
	}
	afterAppendContent := string(afterAppendRaw)
	if !strings.Contains(afterAppendContent, "Fix the login bug") || !strings.Contains(afterAppendContent, "Follow-up message") {
		t.Fatalf("expected both old and new messages on disk after append, got:\n%s", afterAppendContent)
	}
	afterAppendLines := readLines()
	if len(afterAppendLines) <= len(afterCompactLines) {
		t.Fatalf("expected jsonl line count to increase after append (%d -> %d)", len(afterCompactLines), len(afterAppendLines))
	}
}

func TestVCCContextManager_Compact_EmitsSourceIndicesRef(t *testing.T) {
	store, err := memory.NewJSONLStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewJSONLStore: %v", err)
	}
	defer store.Close()

	backend := session.NewJSONLBackend(store)
	const sessKey = "sess:vcc-ref"

	// Add 2 older messages that will be truncated (offset = 2).
	backend.AddFullMessage(sessKey, providers.Message{Role: "user", Content: "old 0"})
	backend.AddFullMessage(sessKey, providers.Message{Role: "assistant", Content: "old 1"})

	// Add 3 retained messages: tool-call is at index 1 of retained window => global index 2 + 1 = 3 => (#3).
	backend.AddFullMessage(sessKey, providers.Message{Role: "user", Content: "Inspect config.go"})
	backend.AddFullMessage(sessKey, providers.Message{
		Role:    "assistant",
		Content: "Reading config.go",
		ToolCalls: []providers.ToolCall{
			{
				ID:   "call-ref-1",
				Type: "function",
				Name: "read_file",
				Function: &providers.FunctionCall{
					Name:      "read_file",
					Arguments: `{"path":"config.go"}`,
				},
			},
		},
	})
	backend.AddFullMessage(sessKey, providers.Message{
		Role:       "tool",
		ToolCallID: "call-ref-1",
		Content:    "package config",
	})
	backend.TruncateHistory(sessKey, 3)

	offset, err := store.HistoryOffset(context.Background(), sessKey)
	if err != nil {
		t.Fatalf("HistoryOffset: %v", err)
	}

	mgr := &vccContextManager{
		al: &AgentLoop{
			registry: &AgentRegistry{
				agents: map[string]*AgentInstance{
					"default": {
						ID:       "default",
						Sessions: backend,
					},
				},
			},
		},
	}

	if err := mgr.Compact(context.Background(), &CompactRequest{
		SessionKey: sessKey,
		Reason:     ContextCompressReasonProactive,
	}); err != nil {
		t.Fatalf("Compact: %v", err)
	}

	summary := backend.GetSummary(sessKey)
	wantRef := fmt.Sprintf("(#%d)", offset+1)
	if !strings.Contains(summary, wantRef) {
		t.Fatalf("expected summary to contain %s for offset=%d + pos=1, got:\n%s", wantRef, offset, summary)
	}
}
