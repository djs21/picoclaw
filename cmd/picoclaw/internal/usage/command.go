package usagecmd

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"time"

	"github.com/spf13/cobra"

	"github.com/sipeed/picoclaw/pkg/config"
	"github.com/sipeed/picoclaw/pkg/usage"
)

// NewUsageCommand creates the `picoclaw usage` Cobra subcommand.
func NewUsageCommand() *cobra.Command {
	var days int
	var asJSON bool

	cmd := &cobra.Command{
		Use:   "usage",
		Short: "Show token and estimated cost usage from the ledger",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if days <= 0 {
				days = 7
			}
			since := time.Now().UTC().Add(-time.Duration(days) * 24 * time.Hour)
			sum, err := usage.SummarizeWindow(usage.DefaultLedgerPath(config.GetHome()), since)
			if err != nil {
				return err
			}
			return writeUsageReport(cmd.OutOrStdout(), sum, days, asJSON)
		},
	}

	cmd.Flags().IntVar(&days, "days", 7, "Number of trailing days to aggregate")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output usage summary as JSON")
	return cmd
}

func writeUsageReport(w io.Writer, sum usage.Summary, days int, asJSON bool) error {
	if asJSON {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(sum)
	}

	if sum.Turns == 0 {
		_, err := fmt.Fprintf(w, "No usage recorded in the last %d days.\n", days)
		return err
	}

	if _, err := fmt.Fprintf(
		w,
		"Usage summary (last %d days): %d turns | in=%d (cache=%d) | out=%d (reasoning=%d)",
		days, sum.Turns, sum.PromptTokens, sum.CachedInputTokens, sum.OutputTokens, sum.ReasoningTokens,
	); err != nil {
		return err
	}
	if sum.EstimatedCostUSD > 0 {
		if _, err := fmt.Fprintf(w, " | est=$%.4f", sum.EstimatedCostUSD); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintln(w); err != nil {
		return err
	}

	models := make([]string, 0, len(sum.ByModel))
	for m := range sum.ByModel {
		models = append(models, m)
	}
	sort.Strings(models)
	for _, m := range models {
		mt := sum.ByModel[m]
		line := fmt.Sprintf("  %-28s turns=%-4d in=%-8d cache=%-7d out=%-8d", m, mt.Turns, mt.PromptTokens, mt.CachedInputTokens, mt.OutputTokens)
		if mt.EstimatedCostUSD > 0 {
			line += fmt.Sprintf(" est=$%.4f", mt.EstimatedCostUSD)
		}
		if _, err := fmt.Fprintln(w, line); err != nil {
			return err
		}
	}
	return nil
}
