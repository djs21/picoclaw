package agent

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sipeed/picoclaw/pkg/memory"
	"github.com/sipeed/picoclaw/pkg/providers"
	"github.com/sipeed/picoclaw/pkg/sessionnotes"
)

func newNotebookManagerFixture(
	t *testing.T,
	rawCfg json.RawMessage,
	fake *notebookObserverProvider,
) (*AgentLoop, *notebookContextManager) {
	t.Helper()
	cleanup := resetCMRegistry()
	t.Cleanup(cleanup)
	if err := RegisterContextManager("notebook", newNotebookContextManager); err != nil {
		t.Fatalf("register notebook: %v", err)
	}
	cfg := testConfig(t)
	cfg.Agents.Defaults.ContextManager = "notebook"
	cfg.Agents.Defaults.ContextManagerConfig = rawCfg
	al := newCMTestAgentLoop(cfg)
	cm, ok := al.contextManager.(*notebookContextManager)
	if !ok {
		t.Fatalf("expected *notebookContextManager, got %T", al.contextManager)
	}
	agent := al.registry.GetDefaultAgent()
	if agent == nil {
		t.Fatal("expected default agent")
	}
	if fake != nil {
		agent.Provider = fake
		agent.Model = "session-model"
	}
	return al, cm
}

func addNotebookMessages(t *testing.T, al *AgentLoop, key string, msgs ...providers.Message) {
	t.Helper()
	agent := al.registry.GetDefaultAgent()
	for _, msg := range msgs {
		agent.Sessions.AddFullMessage(key, msg)
	}
	if err := agent.Sessions.Save(key); err != nil {
		t.Fatalf("Save: %v", err)
	}
}

func TestNotebookContextManager_RegistersResolvesAndParsesSettings(t *testing.T) {
	al, cm := newNotebookManagerFixture(t, json.RawMessage(`{"summaryMaxTokens":800,"vccBudgetRatio":0.5,"observerTimeoutSeconds":10,"observerChunkMaxTokens":600}`), nil)
	if got := cm.settings; got.SummaryMaxTokens != 800 || got.VCCBudgetRatio != 0.5 || got.ObserverTimeoutSeconds != 10 || got.ObserverChunkMaxTokens != 600 {
		t.Fatalf("settings = %+v", got)
	}
	if _, err := newNotebookContextManager(json.RawMessage(`{"bad":`), al); err == nil {
		t.Fatal("expected parse error for malformed settings")
	}
	if _, err := newNotebookContextManager(nil, nil); err == nil {
		t.Fatal("expected error for nil AgentLoop")
	}

	// Malformed context_manager_config resolves to legacy with a warning.
	cleanup := resetCMRegistry()
	defer cleanup()
	if err := RegisterContextManager("notebook", newNotebookContextManager); err != nil {
		t.Fatal(err)
	}
	cfg := testConfig(t)
	cfg.Agents.Defaults.ContextManager = "notebook"
	cfg.Agents.Defaults.ContextManagerConfig = json.RawMessage(`{"summaryMaxTokens":`)
	bad := newCMTestAgentLoop(cfg)
	if _, ok := bad.contextManager.(*legacyContextManager); !ok {
		t.Fatalf("expected legacy fallback on bad config, got %T", bad.contextManager)
	}
}

func TestNotebookContextManager_AssembleIngestClear(t *testing.T) {
	al, cm := newNotebookManagerFixture(t, nil, nil)
	key := "notebook-lifecycle"
	addNotebookMessages(t, al, key,
		providers.Message{Role: "user", Content: "hello"},
		providers.Message{Role: "assistant", Content: "hi"},
	)
	agent := al.registry.GetDefaultAgent()
	store := sessionnotes.NewStore(sessionnotesPath(agent.Workspace, key))
	if err := store.Append(key, sessionnotes.ObserverPass{
		CoveredThrough: 1,
		Observations:   []sessionnotes.Observation{{Content: "greeting", SourceIndices: []int{0}}},
	}); err != nil {
		t.Fatal(err)
	}
	resp, err := cm.Assemble(context.Background(), &AssembleRequest{SessionKey: key})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.History) != 2 || resp.Summary != "" {
		t.Fatalf("assemble = %+v", resp)
	}
	if err := cm.Ingest(context.Background(), &IngestRequest{SessionKey: key, Message: resp.History[0]}); err != nil {
		t.Fatal(err)
	}
	proj, err := store.Project()
	if err != nil || proj.Coverage != 1 || len(proj.Observations) != 1 {
		t.Fatalf("Ingest changed notebook: %+v, %v", proj, err)
	}
	if err := cm.Clear(context.Background(), key); err != nil {
		t.Fatal(err)
	}
	resp, err = cm.Assemble(context.Background(), &AssembleRequest{SessionKey: key})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.History) != 0 || resp.Summary != "" {
		t.Fatalf("assemble after clear = %+v", resp)
	}
	if _, err := os.Stat(store.Path()); !os.IsNotExist(err) {
		t.Fatalf("Clear left notebook sidecar: %v", err)
	}
}

func TestNotebookCompact_CombinedSummaryRefsAndTruncation(t *testing.T) {
	fake := &notebookObserverProvider{reply: `{"observations":[{"content":"user asked to fix login","source_indices":[0,1]}]}`}
	al, cm := newNotebookManagerFixture(t, nil, fake)
	key := "notebook-combined"
	addNotebookMessages(t, al, key,
		providers.Message{Role: "user", Content: "Fix the login bug"},
		providers.Message{Role: "assistant", Content: "I will fix it now"},
	)
	if err := cm.Compact(context.Background(), &CompactRequest{
		SessionKey: key, Reason: ContextCompressReasonProactive,
	}); err != nil {
		t.Fatalf("Compact: %v", err)
	}
	agent := al.registry.GetDefaultAgent()
	resp, err := cm.Assemble(context.Background(), &AssembleRequest{SessionKey: key})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.History) != 0 {
		t.Fatalf("history not truncated: %d", len(resp.History))
	}
	summary := resp.Summary
	if !strings.Contains(summary, "## Session Notebook") {
		t.Fatalf("summary missing notebook section:\n%s", summary)
	}
	wantLine := "[" + sessionnotes.ObservationID(key, "user asked to fix login", []int{0, 1}) + "] #0,#1 user asked to fix login"
	if !strings.Contains(summary, wantLine) {
		t.Fatalf("summary missing observation line %q:\n%s", wantLine, summary)
	}
	if !strings.Contains(summary, sessionnotes.Separator) {
		t.Fatalf("summary missing separator:\n%s", summary)
	}
	_, vccPart, ok := sessionnotes.SplitSummary(summary)
	if !ok || vccPart == "" || strings.Contains(vccPart, "## Session Notebook") {
		t.Fatalf("bad VCC half:\n%s", summary)
	}
	if !strings.Contains(vccPart, "[Session Goal]") {
		t.Fatalf("VCC half missing session goal:\n%s", vccPart)
	}
	if !strings.Contains(vccPart, "(#0)") || !strings.Contains(vccPart, "(#1)") {
		t.Fatalf("VCC half missing source refs:\n%s", vccPart)
	}
	if fake.calls != 1 {
		t.Fatalf("observer calls = %d, want 1", fake.calls)
	}
	raw, err := os.ReadFile(memory.SessionJSONLPath(filepath.Join(agent.Workspace, "sessions"), key))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "Fix the login bug") || !strings.Contains(string(raw), "I will fix it now") {
		t.Fatalf("raw JSONL not preserved:\n%s", raw)
	}
	proj, err := sessionnotes.NewStore(sessionnotesPath(agent.Workspace, key)).Project()
	if err != nil || proj.Coverage != 1 || len(proj.Observations) != 1 {
		t.Fatalf("ledger projection = %+v, %v", proj, err)
	}
}

func TestNotebookCompact_SplitsPreviousCombinedSummary(t *testing.T) {
	fake := &notebookObserverProvider{reply: `{"observations":[{"content":"first note","source_indices":[0,1]}]}`}
	al, cm := newNotebookManagerFixture(t, nil, fake)
	key := "notebook-split"
	addNotebookMessages(t, al, key,
		providers.Message{Role: "user", Content: "first message"},
		providers.Message{Role: "assistant", Content: "first reply"},
	)
	if err := cm.Compact(context.Background(), &CompactRequest{SessionKey: key, Reason: ContextCompressReasonProactive}); err != nil {
		t.Fatal(err)
	}
	first := al.registry.GetDefaultAgent().Sessions.GetSummary(key)
	if !strings.Contains(first, "## Session Notebook") {
		t.Fatalf("first summary missing notebook:\n%s", first)
	}
	fake.reply = `{"observations":[]}`
	addNotebookMessages(t, al, key, providers.Message{Role: "user", Content: "second message"})
	if err := cm.Compact(context.Background(), &CompactRequest{SessionKey: key, Reason: ContextCompressReasonProactive}); err != nil {
		t.Fatal(err)
	}
	second := al.registry.GetDefaultAgent().Sessions.GetSummary(key)
	if got := strings.Count(second, "## Session Notebook"); got != 1 {
		t.Fatalf("notebook preamble count = %d, want 1:\n%s", got, second)
	}
	memPart, vccPart, ok := sessionnotes.SplitSummary(second)
	if !ok || !strings.Contains(memPart, "first note") {
		t.Fatalf("second summary missing earlier notebook observation:\n%s", second)
	}
	if strings.Contains(vccPart, "## Session Notebook") || !strings.Contains(vccPart, "[Session Goal]") {
		t.Fatalf("previous notebook leaked into VCC half:\n%s", vccPart)
	}
}

func TestNotebookCompact_SummaryThresholdSkip(t *testing.T) {
	fake := &notebookObserverProvider{reply: `{"observations":[]}`}
	al, cm := newNotebookManagerFixture(t, nil, fake)
	key := "notebook-skip"
	addNotebookMessages(t, al, key, providers.Message{Role: "user", Content: "small"})
	agent := al.registry.GetDefaultAgent()
	agent.ContextWindow = 100000
	agent.SummarizeMessageThreshold = 10
	agent.SummarizeTokenPercent = 100
	if err := cm.Compact(context.Background(), &CompactRequest{SessionKey: key, Reason: ContextCompressReasonSummarize}); err != nil {
		t.Fatal(err)
	}
	if fake.calls != 0 {
		t.Fatalf("observer called %d times on summarize skip", fake.calls)
	}
	if got := len(agent.Sessions.GetHistory(key)); got != 1 {
		t.Fatalf("history truncated on skip: %d", got)
	}
	if got := agent.Sessions.GetSummary(key); got != "" {
		t.Fatalf("summary set on skip: %q", got)
	}
}

func TestNotebookCompact_CoverageSkipsObservedEntries(t *testing.T) {
	fake := &notebookObserverProvider{reply: `{"observations":[]}`}
	al, cm := newNotebookManagerFixture(t, nil, fake)
	key := "notebook-covered"
	agent := al.registry.GetDefaultAgent()
	store := sessionnotes.NewStore(sessionnotesPath(agent.Workspace, key))
	if err := store.Append(key, sessionnotes.ObserverPass{
		CoveredThrough: 5,
		Observations:   []sessionnotes.Observation{{Content: "preexisting note", SourceIndices: []int{0}}},
	}); err != nil {
		t.Fatal(err)
	}
	addNotebookMessages(t, al, key, providers.Message{Role: "user", Content: "new but already covered"})
	if err := cm.Compact(context.Background(), &CompactRequest{SessionKey: key, Reason: ContextCompressReasonProactive}); err != nil {
		t.Fatal(err)
	}
	if fake.calls != 0 {
		t.Fatalf("observer should be skipped when coverage >= cutEnd, calls=%d", fake.calls)
	}
	summary := agent.Sessions.GetSummary(key)
	if !strings.Contains(summary, "preexisting note") || !strings.Contains(summary, "## Session Notebook") {
		t.Fatalf("summary missing ledger observations:\n%s", summary)
	}
}

func TestNotebookCompact_CatchUpAfterFailedObserver(t *testing.T) {
	fake := &notebookObserverProvider{err: errors.New("observer down")}
	al, cm := newNotebookManagerFixture(t, nil, fake)
	key := "notebook-catchup"
	addNotebookMessages(t, al, key,
		providers.Message{Role: "user", Content: "earlier zero"},
		providers.Message{Role: "assistant", Content: "earlier one"},
	)
	if err := cm.Compact(context.Background(), &CompactRequest{SessionKey: key, Reason: ContextCompressReasonProactive}); err != nil {
		t.Fatalf("Compact with failing observer: %v", err)
	}
	agent := al.registry.GetDefaultAgent()
	first := agent.Sessions.GetSummary(key)
	if first == "" || strings.Contains(first, "## Session Notebook") {
		t.Fatalf("failed observer should yield VCC-only summary:\n%s", first)
	}
	proj, err := sessionnotes.NewStore(sessionnotesPath(agent.Workspace, key)).Project()
	if err != nil || proj.Coverage != -1 || len(proj.Observations) != 0 {
		t.Fatalf("failed observer wrote ledger: %+v, %v", proj, err)
	}

	fake.err = nil
	fake.reply = `{"observations":[{"content":"caught up note","source_indices":[0,2]}]}`
	addNotebookMessages(t, al, key, providers.Message{Role: "user", Content: "new third"})
	if err := cm.Compact(context.Background(), &CompactRequest{SessionKey: key, Reason: ContextCompressReasonProactive}); err != nil {
		t.Fatal(err)
	}
	fake.mu.Lock()
	calls := fake.calls
	secondPrompt := fake.msgs[len(fake.msgs)-1][1].Content
	fake.mu.Unlock()
	if calls != 2 {
		t.Fatalf("provider calls = %d, want 2", calls)
	}
	for _, want := range []string{"[#0] user: earlier zero", "[#1] assistant: earlier one", "[#2] user: new third"} {
		if !strings.Contains(secondPrompt, want) {
			t.Fatalf("catch-up prompt missing %q:\n%s", want, secondPrompt)
		}
	}
	summary := agent.Sessions.GetSummary(key)
	wantLine := "[" + sessionnotes.ObservationID(key, "caught up note", []int{0, 2}) + "] #0,#2 caught up note"
	if !strings.Contains(summary, wantLine) {
		t.Fatalf("summary missing catch-up observation %q:\n%s", wantLine, summary)
	}
	proj, err = sessionnotes.NewStore(sessionnotesPath(agent.Workspace, key)).Project()
	if err != nil || proj.Coverage != 2 || len(proj.Observations) != 1 {
		t.Fatalf("projection after catch-up = %+v, %v", proj, err)
	}
}

func TestNotebookCompact_RetryBudgetCapsAndSkipsTinyNotebook(t *testing.T) {
	fake := &notebookObserverProvider{reply: `{"observations":[{"content":"note","source_indices":[0]}]}`}
	al, cm := newNotebookManagerFixture(t, nil, fake)
	key := "notebook-budget"
	addNotebookMessages(t, al, key,
		providers.Message{Role: "user", Content: strings.Repeat("long input ", 500)},
		providers.Message{Role: "assistant", Content: "assistant answer"},
	)
	if err := cm.Compact(context.Background(), &CompactRequest{
		SessionKey: key, Reason: ContextCompressReasonRetry, Budget: 80,
	}); err != nil {
		t.Fatal(err)
	}
	summary := al.registry.GetDefaultAgent().Sessions.GetSummary(key)
	if summary == "" {
		t.Fatal("expected capped summary")
	}
	if strings.Contains(summary, "## Session Notebook") {
		t.Fatalf("tiny memory budget should omit notebook section:\n%s", summary)
	}
	if got := sessionnotes.EstimateTokens(summary); got > 80 {
		t.Fatalf("summary tokens = %d, want <= 80; summary=%q", got, summary)
	}
}

func TestNotebookCompact_SerializesConcurrentCompactions(t *testing.T) {
	fake := &notebookObserverProvider{reply: `{"observations":[]}`, delay: 100 * time.Millisecond}
	al, cm := newNotebookManagerFixture(t, nil, fake)
	key := "notebook-concurrent"
	addNotebookMessages(t, al, key, providers.Message{Role: "user", Content: "one message"})
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- cm.Compact(context.Background(), &CompactRequest{SessionKey: key, Reason: ContextCompressReasonProactive})
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent Compact: %v", err)
		}
	}
	fake.mu.Lock()
	calls := fake.calls
	fake.mu.Unlock()
	if calls != 1 {
		t.Fatalf("observer calls = %d, want 1 under per-session serialization", calls)
	}
}
