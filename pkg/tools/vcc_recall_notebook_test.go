package tools

import (
	"context"
	"strings"
	"testing"

	"github.com/sipeed/picoclaw/pkg/memory"
	"github.com/sipeed/picoclaw/pkg/providers"
	"github.com/sipeed/picoclaw/pkg/sessionnotes"
)

func TestVCCRecallTool_ObservationIDResolvesSources(t *testing.T) {
	dir := t.TempDir()
	store, err := memory.NewJSONLStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	const key = "telegram:100/200"
	ctx := context.Background()
	if err := store.AddFullMessage(ctx, key, providers.Message{Role: "user", Content: "first question"}); err != nil {
		t.Fatal(err)
	}
	if err := store.AddFullMessage(ctx, key, providers.Message{Role: "assistant", Content: "first answer"}); err != nil {
		t.Fatal(err)
	}
	notebookPath := memory.SessionNotebookPath(dir, key)
	obs := sessionnotes.Observation{Content: "notebook fact", SourceIndices: []int{0, 1}}
	if err := sessionnotes.NewStore(notebookPath).Append(key, sessionnotes.ObserverPass{
		CoveredThrough: 1, Observations: []sessionnotes.Observation{obs},
	}); err != nil {
		t.Fatal(err)
	}
	proj, err := sessionnotes.NewStore(notebookPath).Project()
	if err != nil {
		t.Fatal(err)
	}
	id := proj.Observations[0].ID

	tool := NewVCCRecallTool(dir)
	turnCtx := WithToolSessionContext(ctx, "agent-1", key, nil)
	res := tool.Execute(turnCtx, map[string]any{"id": id, "range": []int{99, 100}})
	if res.IsError || !res.Silent {
		t.Fatalf("Execute = %+v", res)
	}
	for _, want := range []string{id, "notebook fact", "#0,#1", "[#0] user: first question", "[#1] assistant: first answer"} {
		if !strings.Contains(res.ForLLM, want) {
			t.Fatalf("output missing %q:\n%s", want, res.ForLLM)
		}
	}

	invalid := tool.Execute(turnCtx, map[string]any{"id": "NOT-HEX"})
	if !invalid.IsError || !strings.Contains(invalid.ForLLM, "12 lowercase hex") {
		t.Fatalf("invalid id result = %+v", invalid)
	}
	unknown := tool.Execute(turnCtx, map[string]any{"id": "000000000000"})
	if unknown.IsError || !strings.Contains(unknown.ForLLM, "no observation with id") {
		t.Fatalf("unknown id result = %+v", unknown)
	}
}

func TestVCCRecallTool_ObservationIDIsSessionIsolated(t *testing.T) {
	dir := t.TempDir()
	const key = "session:one"
	notebookPath := memory.SessionNotebookPath(dir, key)
	if err := sessionnotes.NewStore(notebookPath).Append(key, sessionnotes.ObserverPass{
		CoveredThrough: 0,
		Observations:   []sessionnotes.Observation{{Content: "secret other session", SourceIndices: []int{0}}},
	}); err != nil {
		t.Fatal(err)
	}
	proj, err := sessionnotes.NewStore(notebookPath).Project()
	if err != nil {
		t.Fatal(err)
	}
	id := proj.Observations[0].ID

	tool := NewVCCRecallTool(dir)
	otherCtx := WithToolSessionContext(context.Background(), "agent-1", "session:other", nil)
	res := tool.Execute(otherCtx, map[string]any{"id": id})
	if res.IsError || !strings.Contains(res.ForLLM, "no observation with id") {
		t.Fatalf("cross-session recall = %+v", res)
	}
}

func TestVCCRecallTool_ParametersIncludeID(t *testing.T) {
	props := NewVCCRecallTool(t.TempDir()).Parameters()["properties"].(map[string]any)
	idProp, ok := props["id"].(map[string]any)
	if !ok || idProp["type"] != "string" {
		t.Fatalf("id parameter missing/wrong: %+v", props["id"])
	}
}
