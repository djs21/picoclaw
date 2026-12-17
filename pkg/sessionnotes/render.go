package sessionnotes

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	// Separator joins the notebook section and the VCC summary.
	Separator = "\n\n---\n\n"
	// SeparatorReserveTokens is reserved for the separator when splitting budgets.
	SeparatorReserveTokens = 20
	// MinMemoryBudgetTokens is the minimum notebook budget worth rendering.
	MinMemoryBudgetTokens = 32
)

const notebookPreamble = "## Session Notebook\n\n" +
	"Condensed memories from earlier in this session. Lines show [observation id] " +
	"#source references; the most recent observation wins on conflict. Use vcc_recall " +
	"with an observation id for exact source entries; do not redo completed work.\n"

// FormatObservationLine renders one observation line.
func FormatObservationLine(obs Observation) string {
	refs := make([]string, len(obs.SourceIndices))
	for i, idx := range obs.SourceIndices {
		refs[i] = "#" + strconv.Itoa(idx)
	}
	return fmt.Sprintf("[%s] %s %s", obs.ID, strings.Join(refs, ","), obs.Content)
}

// RenderNotebookSection deterministically selects the newest observations that
// fit budgetTokens and renders them chronologically.
func RenderNotebookSection(observations []Observation, budgetTokens int) string {
	if budgetTokens < MinMemoryBudgetTokens || len(observations) == 0 {
		return ""
	}
	remaining := budgetTokens - EstimateTokens(notebookPreamble)
	if remaining <= 0 {
		return ""
	}
	selected := make([]bool, len(observations))
	used := 0
	selectedCount := 0
	for i := len(observations) - 1; i >= 0; i-- {
		line := FormatObservationLine(observations[i])
		cost := EstimateTokens(line) + 1
		if used+cost > remaining {
			continue
		}
		selected[i] = true
		used += cost
		selectedCount++
	}
	if selectedCount == 0 {
		return ""
	}

	noteFor := func(omitted int) string {
		if omitted <= 0 {
			return ""
		}
		return fmt.Sprintf("(%d older observations omitted to fit the summary budget; they remain in the session notebook.)", omitted)
	}

	omitted := len(observations) - selectedCount
	note := noteFor(omitted)
	noteCost := 0
	if note != "" {
		noteCost = EstimateTokens(note) + 1
	}
	for noteCost > 0 && used+noteCost > remaining && selectedCount > 0 {
		// Drop the oldest selected observation to make room for the omitted note.
		for i := 0; i < len(observations); i++ {
			if !selected[i] {
				continue
			}
			selected[i] = false
			used -= EstimateTokens(FormatObservationLine(observations[i])) + 1
			selectedCount--
			break
		}
		omitted = len(observations) - selectedCount
		note = noteFor(omitted)
		noteCost = EstimateTokens(note) + 1
	}
	if selectedCount == 0 {
		return ""
	}

	lines := make([]string, 0, selectedCount+1)
	for i, obs := range observations {
		if selected[i] {
			lines = append(lines, FormatObservationLine(obs))
		}
	}
	if note != "" {
		lines = append(lines, note)
	}
	return notebookPreamble + strings.Join(lines, "\n")
}

// VCCBudget computes the VCC share of the total summary token budget.
func VCCBudget(total int, ratio float64) int {
	if total <= 0 {
		return 0
	}
	return int(float64(total) * ratio)
}

// MemoryBudget returns the notebook budget after the actual VCC summary and
// separator reserve.
func MemoryBudget(totalTokens, vccTokens int) int {
	return totalTokens - vccTokens - SeparatorReserveTokens
}

// JoinSummary joins a notebook section and VCC summary.
func JoinSummary(memoryPart, vccPart string) string {
	if memoryPart == "" {
		return vccPart
	}
	if vccPart == "" {
		return memoryPart
	}
	return memoryPart + Separator + vccPart
}

// SplitSummary splits a stored combined summary into its notebook and VCC
// halves. VCC summaries contain their own "---" separators, so only a summary
// starting with the notebook preamble is treated as combined.
func SplitSummary(summary string) (memoryPart, vccPart string, ok bool) {
	if !strings.HasPrefix(summary, "## Session Notebook\n") {
		return "", summary, false
	}
	idx := strings.Index(summary, Separator)
	if idx < 0 {
		return summary, "", true
	}
	return summary[:idx], summary[idx+len(Separator):], true
}
