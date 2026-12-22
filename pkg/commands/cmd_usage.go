package commands

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/sipeed/picoclaw/pkg/usage"
)

func usageCommand() Definition {
	return Definition{
		Name:        "usage",
		Aliases:     []string{"cost"},
		Description: "Show token and estimated cost usage for this session",
		Usage:       "/usage",
		Handler: func(_ context.Context, req Request, rt *Runtime) error {
			if rt == nil || rt.GetUsageSummary == nil {
				return req.Reply(unavailableMsg)
			}
			sum, err := rt.GetUsageSummary()
			if err != nil {
				return req.Reply(fmt.Sprintf("Failed to load usage summary: %v", err))
			}
			if sum.Turns == 0 {
				return req.Reply("No usage recorded for this session yet.")
			}
			return req.Reply(formatUsageSummary(sum))
		},
	}
}

func formatUsageSummary(sum usage.Summary) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Session usage (%d turns)\n", sum.Turns)
	fmt.Fprintf(&sb, "Prompt: %d tokens", sum.PromptTokens)
	if sum.CachedInputTokens > 0 {
		fmt.Fprintf(&sb, " (%d cached)", sum.CachedInputTokens)
	}
	sb.WriteByte('\n')
	fmt.Fprintf(&sb, "Output: %d tokens", sum.OutputTokens)
	if sum.ReasoningTokens > 0 {
		fmt.Fprintf(&sb, " (includes %d reasoning)", sum.ReasoningTokens)
	}
	sb.WriteByte('\n')
	if sum.EstimatedCostUSD > 0 {
		fmt.Fprintf(&sb, "Estimated cost: $%.4f\n", sum.EstimatedCostUSD)
	}

	if len(sum.ByModel) > 0 {
		models := make([]string, 0, len(sum.ByModel))
		for m := range sum.ByModel {
			models = append(models, m)
		}
		sort.Strings(models)
		sb.WriteString("By model:\n")
		for _, m := range models {
			mt := sum.ByModel[m]
			line := fmt.Sprintf("- %s: in=%d", m, mt.PromptTokens)
			if mt.CachedInputTokens > 0 {
				line += fmt.Sprintf(" (cache=%d)", mt.CachedInputTokens)
			}
			line += fmt.Sprintf(" out=%d turns=%d", mt.OutputTokens, mt.Turns)
			if mt.EstimatedCostUSD > 0 {
				line += fmt.Sprintf(" ($%.4f)", mt.EstimatedCostUSD)
			}
			sb.WriteString(line + "\n")
		}
	}
	return strings.TrimRight(sb.String(), "\n")
}
