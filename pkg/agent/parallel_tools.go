package agent

import (
	"context"

	"golang.org/x/sync/errgroup"
)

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
