package sessionnotes

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sipeed/picoclaw/pkg/vcc"
)

const (
	maxRecallBytes   = 50 * 1024
	sourceClipRunes  = 400
	recallClipHeader = "[WARNING: output clipped to 50 KB limit]\n"
)

// RecallObservation resolves a notebook observation id in the given sidecar and
// renders the observation plus its exact source transcript entries. Invalid
// ids return an error; unknown ids return found=false.
func RecallObservation(notebookPath, transcriptPath, id string) (string, bool, error) {
	if !ValidObservationID(id) {
		return "", false, fmt.Errorf("invalid observation id %q: expected 12 lowercase hex characters", id)
	}
	obs, found, err := NewStore(notebookPath).Lookup(id)
	if err != nil {
		return "", false, err
	}
	if !found {
		return "", false, nil
	}
	entries, _, loadErr := vcc.LoadEntries(transcriptPath)
	byIndex := make(map[int]vcc.Entry, len(entries))
	if loadErr == nil {
		for _, entry := range entries {
			byIndex[entry.Index] = entry
		}
	}
	indices := append([]int(nil), obs.SourceIndices...)
	sort.Ints(indices)

	var b strings.Builder
	b.WriteString(FormatObservationLine(obs))
	b.WriteString("\n\nSources:\n")
	for _, idx := range indices {
		entry, ok := byIndex[idx]
		if !ok {
			b.WriteString(fmt.Sprintf("[#%d] unavailable (source entry missing or unparsable)\n", idx))
			continue
		}
		body := strings.TrimSpace(entry.Text)
		if runes := []rune(body); len(runes) > sourceClipRunes {
			body = string(runes[:sourceClipRunes]) + "..."
		}
		line := fmt.Sprintf("[#%d] %s", idx, entry.Role)
		if body != "" {
			line += ": " + body
		}
		b.WriteString(line)
		b.WriteString("\n")
	}
	return clipRecallOutput(strings.TrimRight(b.String(), "\n")), true, nil
}

func clipRecallOutput(s string) string {
	if len(s) <= maxRecallBytes {
		return s
	}
	budget := maxRecallBytes - len(recallClipHeader)
	if budget < 0 {
		budget = 0
	}
	clipped := s[:budget]
	for len(clipped) > 0 && (clipped[len(clipped)-1]&0xC0) == 0x80 {
		clipped = clipped[:len(clipped)-1]
	}
	return recallClipHeader + clipped
}
