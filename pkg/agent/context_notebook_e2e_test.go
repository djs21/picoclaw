package agent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sipeed/picoclaw/pkg/memory"
	"github.com/sipeed/picoclaw/pkg/providers"
	"github.com/sipeed/picoclaw/pkg/sessionnotes"
	"github.com/sipeed/picoclaw/pkg/tools"
)

func TestNotebookEndToEndScenario(t *testing.T) {
	const key = "notebook:e2e"
	fake := &notebookObserverProvider{
		reply: `{"observations":[{"content":"user wants login fix with tests first","source_indices":[0,1,2,3]}]}`,
	}
	al, cm := newNotebookManagerFixture(t, nil, fake)
	agent := al.registry.GetDefaultAgent()
	addNotebookMessages(t, al, key,
		providers.Message{Role: "user", Content: "Fix login bug"},
		providers.Message{Role: "assistant", Content: "I will patch auth.go"},
		providers.Message{Role: "user", Content: "Run tests first"},
		providers.Message{Role: "assistant", Content: "Tests pass"},
	)
	if err := cm.Compact(context.Background(), &CompactRequest{
		SessionKey: key, Reason: ContextCompressReasonProactive,
	}); err != nil {
		t.Fatalf("Compact: %v", err)
	}

	summary := agent.Sessions.GetSummary(key)
	memPart, vccPart, ok := sessionnotes.SplitSummary(summary)
	if !ok {
		t.Fatalf("summary is not combined:\n%s", summary)
	}
	wantID := sessionnotes.ObservationID(key, "user wants login fix with tests first", []int{0, 1, 2, 3})
	wantObsLine := "[" + wantID + "] #0,#1,#2,#3 user wants login fix with tests first"
	if !strings.Contains(memPart, wantObsLine) {
		t.Fatalf("notebook section missing %q:\n%s", wantObsLine, memPart)
	}
	if !strings.Contains(vccPart, "[Session Goal]") || !strings.Contains(vccPart, "Use vcc_recall") {
		t.Fatalf("VCC half missing expected content:\n%s", vccPart)
	}
	if fake.calls != 1 {
		t.Fatalf("observer calls = %d, want 1", fake.calls)
	}

	// Raw JSONL transcript is intact and #N refs remain resolvable.
	jsonlPath := memory.SessionJSONLPath(filepath.Join(agent.Workspace, "sessions"), key)
	raw, err := os.ReadFile(jsonlPath)
	if err != nil {
		t.Fatalf("read transcript: %v", err)
	}
	if got := strings.Count(strings.TrimSpace(string(raw)), "\n") + 1; got != 4 {
		t.Fatalf("raw transcript line count = %d, want 4:\n%s", got, raw)
	}

	// Observation id resolves to exact source entries through vcc_recall.
	recallCtx := tools.WithToolSessionContext(context.Background(), agent.ID, key, nil)
	res := agent.Tools.ExecuteWithContext(recallCtx, "vcc_recall", map[string]any{"id": wantID}, "", "", nil)
	if res == nil || res.IsError {
		t.Fatalf("vcc_recall id failed: %+v", res)
	}
	for _, want := range []string{
		wantObsLine,
		"[#0] user: Fix login bug",
		"[#1] assistant: I will patch auth.go",
		"[#2] user: Run tests first",
		"[#3] assistant: Tests pass",
	} {
		if !strings.Contains(res.ForLLM, want) {
			t.Fatalf("recall output missing %q:\n%s", want, res.ForLLM)
		}
	}

	// Second compaction with no new entries reuses coverage and makes no observer call.
	if err := cm.Compact(context.Background(), &CompactRequest{
		SessionKey: key, Reason: ContextCompressReasonProactive,
	}); err != nil {
		t.Fatalf("second Compact: %v", err)
	}
	if fake.calls != 1 {
		t.Fatalf("observer calls after unchanged transcript = %d, want 1", fake.calls)
	}

	// A new entry is observed with only the uncovered #N in the prompt.
	fake.reply = `{"observations":[{"content":"second pass note","source_indices":[4]}]}`
	addNotebookMessages(t, al, key, providers.Message{Role: "user", Content: "Next request"})
	if err := cm.Compact(context.Background(), &CompactRequest{
		SessionKey: key, Reason: ContextCompressReasonProactive,
	}); err != nil {
		t.Fatalf("third Compact: %v", err)
	}
	fake.mu.Lock()
	thirdPrompt := fake.msgs[len(fake.msgs)-1][1].Content
	calls := fake.calls
	fake.mu.Unlock()
	if calls != 2 {
		t.Fatalf("observer calls = %d, want 2", calls)
	}
	if !strings.Contains(thirdPrompt, "[#4] user: Next request") || strings.Contains(thirdPrompt, "[#0] user: Fix login bug") {
		t.Fatalf("third observer prompt did not reuse coverage:\n%s", thirdPrompt)
	}
	summary = agent.Sessions.GetSummary(key)
	if !strings.Contains(summary, "user wants login fix with tests first") || !strings.Contains(summary, "second pass note") {
		t.Fatalf("summary missing notebook observations:\n%s", summary)
	}
	proj, err := sessionnotes.NewStore(sessionnotesPath(agent.Workspace, key)).Project()
	if err != nil || proj.Coverage != 4 || len(proj.Observations) != 2 {
		t.Fatalf("projection = %+v, %v", proj, err)
	}

	if err := cm.Clear(context.Background(), key); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if _, err := os.Stat(sessionnotesPath(agent.Workspace, key)); !os.IsNotExist(err) {
		t.Fatalf("Clear left notebook sidecar: %v", err)
	}
}

func TestNotebookEndToEndTimeoutAndCatchUp(t *testing.T) {
	const key = "notebook:e2e-timeout"
	fake := &notebookObserverProvider{
		reply: `{"observations":[]}`,
		delay: 2 * time.Second,
	}
	al, cm := newNotebookManagerFixture(t, json.RawMessage(`{"observerTimeoutSeconds":1}`), fake)
	agent := al.registry.GetDefaultAgent()
	addNotebookMessages(t, al, key,
		providers.Message{Role: "user", Content: "first uncovered"},
		providers.Message{Role: "assistant", Content: "second uncovered"},
	)
	start := time.Now()
	if err := cm.Compact(context.Background(), &CompactRequest{
		SessionKey: key, Reason: ContextCompressReasonProactive,
	}); err != nil {
		t.Fatalf("Compact with timeout: %v", err)
	}
	if time.Since(start) < 500*time.Millisecond {
		t.Fatalf("observer timeout not applied: %v", time.Since(start))
	}
	firstSummary := agent.Sessions.GetSummary(key)
	if firstSummary == "" || strings.Contains(firstSummary, "## Session Notebook") {
		t.Fatalf("timeout should still persist VCC-only summary:\n%s", firstSummary)
	}
	proj, err := sessionnotes.NewStore(sessionnotesPath(agent.Workspace, key)).Project()
	if err != nil || proj.Coverage != -1 || len(proj.Observations) != 0 {
		t.Fatalf("timeout wrote ledger: %+v, %v", proj, err)
	}

	fake.delay = 0
	fake.err = nil
	fake.reply = `{"observations":[{"content":"caught up after timeout","source_indices":[0,2]}]}`
	addNotebookMessages(t, al, key, providers.Message{Role: "user", Content: "third uncovered"})
	if err := cm.Compact(context.Background(), &CompactRequest{
		SessionKey: key, Reason: ContextCompressReasonProactive,
	}); err != nil {
		t.Fatalf("catch-up Compact: %v", err)
	}
	fake.mu.Lock()
	prompt := fake.msgs[len(fake.msgs)-1][1].Content
	fake.mu.Unlock()
	for _, want := range []string{"[#0] user: first uncovered", "[#1] assistant: second uncovered", "[#2] user: third uncovered"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("catch-up prompt missing %q:\n%s", want, prompt)
		}
	}
	summary := agent.Sessions.GetSummary(key)
	if !strings.Contains(summary, "caught up after timeout") {
		t.Fatalf("summary missing catch-up observation:\n%s", summary)
	}
	proj, err = sessionnotes.NewStore(sessionnotesPath(agent.Workspace, key)).Project()
	if err != nil || proj.Coverage != 2 || len(proj.Observations) != 1 {
		t.Fatalf("projection after catch-up = %+v, %v", proj, err)
	}
}

func TestNotebookEndToEndOtherManagersUnchanged(t *testing.T) {
	cleanup := resetCMRegistry()
	defer cleanup()
	if err := RegisterContextManager("vcc", newVCCContextManager); err != nil {
		t.Fatal(err)
	}
	fake := &notebookObserverProvider{reply: `{"observations":[]}`}
	cfg := testConfig(t)
	cfg.Agents.Defaults.ContextManager = "vcc"
	al := newCMTestAgentLoop(cfg)
	if _, ok := al.contextManager.(*vccContextManager); !ok {
		t.Fatalf("expected vcc manager, got %T", al.contextManager)
	}
	agent := al.registry.GetDefaultAgent()
	agent.Provider = fake
	agent.Model = "session-model"
	const key = "notebook:e2e-vcc"
	addNotebookMessages(t, al, key,
		providers.Message{Role: "user", Content: "vcc transcript"},
		providers.Message{Role: "assistant", Content: "vcc reply"},
	)
	if err := al.contextManager.Compact(context.Background(), &CompactRequest{
		SessionKey: key, Reason: ContextCompressReasonProactive,
	}); err != nil {
		t.Fatalf("vcc Compact: %v", err)
	}
	summary := agent.Sessions.GetSummary(key)
	if summary == "" || strings.Contains(summary, "## Session Notebook") {
		t.Fatalf("vcc summary changed by notebook feature:\n%s", summary)
	}
	if _, err := os.Stat(sessionnotesPath(agent.Workspace, key)); !os.IsNotExist(err) {
		t.Fatalf("vcc compaction created notebook sidecar: %v", err)
	}
	if fake.calls != 0 {
		t.Fatalf("vcc manager called provider %d times, want 0", fake.calls)
	}

	cfgLegacy := testConfig(t)
	cfgLegacy.Agents.Defaults.ContextManager = "legacy"
	alLegacy := newCMTestAgentLoop(cfgLegacy)
	if _, ok := alLegacy.contextManager.(*legacyContextManager); !ok {
		t.Fatalf("expected legacy manager, got %T", alLegacy.contextManager)
	}
}
