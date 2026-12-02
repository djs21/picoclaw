package tools

import (
	"context"
	"strings"
	"testing"

	"github.com/sipeed/picoclaw/pkg/memory"
	"github.com/sipeed/picoclaw/pkg/providers"
)

func TestVCCRecallTool_MissingTranscript(t *testing.T) {
	dir := t.TempDir()
	tool := NewVCCRecallTool(dir)

	ctx := WithToolSessionContext(context.Background(), "agent-1", "sess:missing", nil)
	res := tool.Execute(ctx, map[string]any{"range": []int{0, 5}})
	if res.IsError {
		t.Fatalf("expected IsError=false for missing transcript, got error: %s", res.ForLLM)
	}
	if !res.Silent {
		t.Fatal("expected Silent=true")
	}
	if !strings.Contains(res.ForLLM, "no session transcript yet") {
		t.Fatalf("expected friendly missing message, got: %q", res.ForLLM)
	}
}

func TestVCCRecallTool_ResolvesSessionKeyAndRecalls(t *testing.T) {
	dir := t.TempDir()
	store, err := memory.NewJSONLStore(dir)
	if err != nil {
		t.Fatalf("NewJSONLStore: %v", err)
	}
	defer store.Close()

	const key = "telegram:100/200"
	ctx := context.Background()
	if err := store.AddFullMessage(ctx, key, providers.Message{
		Role:    "user",
		Content: "Check alpha_token_marker in main.go",
	}); err != nil {
		t.Fatalf("AddFullMessage: %v", err)
	}

	tool := NewVCCRecallTool(dir)
	turnCtx := WithToolSessionContext(ctx, "agent-1", key, nil)
	res := tool.Execute(turnCtx, map[string]any{"query": "alpha_token_marker"})
	if res.IsError {
		t.Fatalf("Execute failed: %s", res.ForLLM)
	}
	if !res.Silent {
		t.Fatal("expected Silent=true")
	}
	if !strings.Contains(res.ForLLM, "alpha_token_marker") {
		t.Fatalf("expected recall output to contain marker, got:\n%s", res.ForLLM)
	}
}
