package agent

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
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
