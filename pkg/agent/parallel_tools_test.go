package agent

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sipeed/picoclaw/pkg/config"
	"github.com/sipeed/picoclaw/pkg/providers"
	"github.com/sipeed/picoclaw/pkg/tools"
)

func TestIsReadOnlyTool(t *testing.T) {
	for _, name := range []string{"read_file", "list_dir", "grep_search", "web_search"} {
		if !isReadOnlyTool(name) {
			t.Fatalf("expected %q to be read-only", name)
		}
	}
	for _, name := range []string{"exec", "edit_file", "memory", "cron", "message"} {
		if isReadOnlyTool(name) {
			t.Fatalf("expected %q NOT to be read-only", name)
		}
	}
}

func TestRunReadOnlyBatch_RunsConcurrentlyAndPreservesOrder(t *testing.T) {
	items := []string{"a", "b", "c"}
	var inFlight atomic.Int32
	var maxInFlight atomic.Int32

	results, err := runReadOnlyBatch(context.Background(), items, func(_ context.Context, item string) (string, error) {
		cur := inFlight.Add(1)
		for {
			prev := maxInFlight.Load()
			if cur <= prev || maxInFlight.CompareAndSwap(prev, cur) {
				break
			}
		}
		time.Sleep(30 * time.Millisecond)
		inFlight.Add(-1)
		return "res:" + item, nil
	})
	if err != nil {
		t.Fatalf("runReadOnlyBatch error: %v", err)
	}
	if maxInFlight.Load() < 2 {
		t.Fatalf("expected concurrent execution (maxInFlight >= 2), got %d", maxInFlight.Load())
	}
	for i, want := range []string{"res:a", "res:b", "res:c"} {
		if results[i] != want {
			t.Fatalf("results[%d] = %q, want %q", i, results[i], want)
		}
	}
}

func TestPrefetchLeadingReadOnlyTools_ParallelAndStopsAtWrite(t *testing.T) {
	calls := []providers.ToolCall{
		{ID: "1", Name: "read_file", Arguments: map[string]any{"path": "a.txt"}},
		{ID: "2", Name: "grep_search", Arguments: map[string]any{"pattern": "foo"}},
		{ID: "3", Name: "edit_file", Arguments: map[string]any{"path": "a.txt"}},
		{ID: "4", Name: "read_file", Arguments: map[string]any{"path": "a.txt"}},
	}
	var inFlight atomic.Int32
	var maxInFlight atomic.Int32

	got := prefetchLeadingReadOnlyTools(
		context.Background(),
		calls,
		func(_ string) bool { return true },
		func(_ context.Context, tc providers.ToolCall) *tools.ToolResult {
			cur := inFlight.Add(1)
			for {
				prev := maxInFlight.Load()
				if cur <= prev || maxInFlight.CompareAndSwap(prev, cur) {
					break
				}
			}
			time.Sleep(30 * time.Millisecond)
			inFlight.Add(-1)
			return tools.SilentResult("ok:" + tc.ID)
		},
	)

	if len(got) != 2 {
		t.Fatalf("expected only 2 leading read-only calls prefetched, got %d", len(got))
	}
	if maxInFlight.Load() < 2 {
		t.Fatalf("expected concurrent prefetch (maxInFlight >= 2), got %d", maxInFlight.Load())
	}
	if got[0].result.ForLLM != "ok:1" || got[1].result.ForLLM != "ok:2" {
		t.Fatalf("unexpected prefetched results: %+v, %+v", got[0].result, got[1].result)
	}
}

func TestNewAgentInstance_PrunesWorkspaceScratch(t *testing.T) {
	ws := t.TempDir()
	tmpDir := filepath.Join(ws, "tmp")
	artDir := filepath.Join(ws, ".artifacts")
	if err := os.MkdirAll(tmpDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(artDir, 0o700); err != nil {
		t.Fatal(err)
	}

	staleTmp := filepath.Join(tmpDir, "stale.tmp")
	freshTmp := filepath.Join(tmpDir, "fresh.tmp")
	staleArt := filepath.Join(artDir, "stale.out")
	for _, p := range []string{staleTmp, freshTmp, staleArt} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	oldTime := time.Now().Add(-10 * 24 * time.Hour)
	if err := os.Chtimes(staleTmp, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(staleArt, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}

	cfg := config.DefaultConfig()
	defaults := &config.AgentDefaults{
		Workspace: ws,
	}
	_ = NewAgentInstance(nil, defaults, cfg, nil)

	if _, err := os.Stat(staleTmp); !os.IsNotExist(err) {
		t.Fatalf("expected stale tmp file pruned, err=%v", err)
	}
	if _, err := os.Stat(staleArt); !os.IsNotExist(err) {
		t.Fatalf("expected stale artifact file pruned, err=%v", err)
	}
	if _, err := os.Stat(freshTmp); err != nil {
		t.Fatalf("expected fresh tmp file kept, err=%v", err)
	}
}
