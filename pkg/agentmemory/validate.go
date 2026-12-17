package agentmemory

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// screeningPatterns is the documented denylist used before entries are
// injected into the system prompt. It is a guardrail, not a security boundary.
var screeningPatterns = []struct {
	reason string
	re     *regexp.Regexp
}{
	{
		reason: "instruction override",
		re:     regexp.MustCompile(`(?i)ignore\s+(all\s+|any\s+)?(previous|prior|above)\s+instructions`),
	},
	{
		reason: "instruction override",
		re:     regexp.MustCompile(`(?i)disregard\s+(all\s+|any\s+)?(previous|prior|above)\s+instructions`),
	},
	{
		reason: "system prompt exfiltration",
		re:     regexp.MustCompile(`(?i)(reveal|print|show|output|leak)\s+(your\s+|the\s+)?system\s+prompt`),
	},
	{
		reason: "credential exfiltration",
		re:     regexp.MustCompile(`(?i)(send|post|submit|upload|exfiltrate)\s+.{0,80}\b(api[ _-]?key|password|passwd|secret|token|credential)s?\b`),
	},
	{
		reason: "credential exfiltration",
		re:     regexp.MustCompile(`(?i)\b(api[ _-]?key|password|passwd|secret|token|credential)s?\b.{0,80}\b(to|at)\s+https?://`),
	},
}

// ScreenEntry rejects invisible/control runes and entries matching the
// documented instruction/exfiltration denylist. It is shared by workspace
// memory writes and session notebook observations.
func ScreenEntry(content string) error {
	return screenEntry(content)
}

// screenEntry rejects invisible/control runes and entries matching the
// documented instruction/exfiltration denylist.
func screenEntry(content string) error {
	for _, r := range content {
		if r == '\n' || r == '\t' {
			continue
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return newError("screened", "screened: entry contains invisible or control character U+%04X", r)
		}
	}
	for _, rule := range screeningPatterns {
		if rule.re.MatchString(content) {
			return newError("screened", "screened: entry matches blocked pattern (%s)", rule.reason)
		}
	}
	return nil
}

// validateFinalEntries validates the whole batch on its final state: duplicate
// entries are rejected, and an over-budget result reports used/max, the exact
// characters to free, and the current on-disk entries.
func validateFinalEntries(target Target, before *Document, entries []string, maxChars int) error {
	seen := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		if _, ok := seen[entry]; ok {
			return newError("duplicate",
				"duplicate entry: %q already exists in %s; update it with patch or remove it first",
				entry, target.RelPath())
		}
		seen[entry] = struct{}{}
	}

	usage := 0
	if len(entries) > 0 {
		usage = utf8.RuneCountInString(strings.Join(entries, "\n"+EntrySeparator+"\n"))
	}
	if usage <= maxChars {
		return nil
	}

	free := usage - maxChars
	current := append([]string(nil), before.Entries...)
	return &Error{
		Kind: "over_budget",
		Message: fmt.Sprintf(
			"over budget: used %d/%d characters; free at least %d characters by removing or shortening entries before adding; current entries:%s",
			usage, maxChars, free, formatEntryList(current)),
		Used:    usage,
		Max:     maxChars,
		Free:    free,
		Entries: current,
	}
}
