package agent

import (
	"context"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/sipeed/picoclaw/pkg/providers"
	"github.com/sipeed/picoclaw/pkg/tools"
)

type prefetchedToolResult struct {
	result   *tools.ToolResult
	duration time.Duration
}

// prefetchLeadingReadOnlyTools executes the leading contiguous run of allowed
// read-only tool calls concurrently when at least two qualify, stopping at the
// first non-read-only or disallowed call to avoid read-after-write hazards.
func prefetchLeadingReadOnlyTools(
	ctx context.Context,
	calls []providers.ToolCall,
	allowed func(toolName string) bool,
	execFn func(context.Context, providers.ToolCall) *tools.ToolResult,
) map[int]prefetchedToolResult {
	count := 0
	for _, tc := range calls {
		if !isReadOnlyTool(tc.Name) || (allowed != nil && !allowed(tc.Name)) {
			break
		}
		count++
	}
	if count < 2 {
		return nil
	}

	results, err := runReadOnlyBatch(ctx, calls[:count], func(bctx context.Context, tc providers.ToolCall) (prefetchedToolResult, error) {
		start := time.Now()
		res := execFn(bctx, tc)
		return prefetchedToolResult{
			result:   res,
			duration: time.Since(start),
		}, nil
	})
	if err != nil {
		return nil
	}

	out := make(map[int]prefetchedToolResult, count)
	for i, r := range results {
		out[i] = r
	}
	return out
}

var readOnlyBuiltinTools = map[string]struct{}{
	"read_file":   {},
	"list_dir":    {},
	"grep_search": {},
	"web_search":  {},
}

func isReadOnlyTool(name string) bool {
	_, ok := readOnlyBuiltinTools[name]
	return ok
}

// runReadOnlyBatch executes items concurrently using errgroup while preserving
// input order in the returned slice.
func runReadOnlyBatch[T any, R any](
	ctx context.Context,
	items []T,
	fn func(context.Context, T) (R, error),
) ([]R, error) {
	results := make([]R, len(items))
	if len(items) == 0 {
		return results, nil
	}
	if len(items) == 1 {
		res, err := fn(ctx, items[0])
		if err != nil {
			return nil, err
		}
		results[0] = res
		return results, nil
	}

	g, gctx := errgroup.WithContext(ctx)
	for i, item := range items {
		i, item := i, item
		g.Go(func() error {
			res, err := fn(gctx, item)
			if err != nil {
				return err
			}
			results[i] = res
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	return results, nil
}
