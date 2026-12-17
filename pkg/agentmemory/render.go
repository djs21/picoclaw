package agentmemory

import (
	"fmt"
	"strings"
)

// RenderSection renders one memory store as a prompt section: usage header,
// entries (clipped when over budget), and an overflow note that points at
// read_file. toolName is the write tool's name; an empty string gates any
// mention of the tool out of the section.
func RenderSection(doc *Document, toolName string) string {
	if doc == nil {
		return ""
	}
	max := doc.MaxChars
	if max <= 0 {
		max = doc.Target.DefaultMaxChars()
	}
	usage := doc.Usage()
	percent := usage * 100 / max

	var sb strings.Builder
	fmt.Fprintf(&sb, "## %s (`%s`) [%d%% — %d/%d chars]\n\n",
		doc.Target.Title(), doc.Target.RelPath(), percent, usage, max)
	if len(doc.Entries) == 0 {
		sb.WriteString("(no entries)\n")
		return sb.String()
	}

	serialized := strings.Join(doc.Entries, "\n"+EntrySeparator+"\n")
	runes := []rune(serialized)
	if len(runes) <= max {
		sb.WriteString(serialized)
		sb.WriteString("\n")
		return sb.String()
	}

	omitted := len(runes) - max
	sb.WriteString(strings.TrimSpace(string(runes[:max])))
	sb.WriteString("\n\n")
	if toolName != "" {
		fmt.Fprintf(&sb,
			"[over budget by %d characters over the %d-character budget; %d characters omitted from this view. Consolidate the entries with the `%s` tool to fit the budget; use read_file for the full file.]\n",
			omitted, max, omitted, toolName)
	} else {
		fmt.Fprintf(&sb,
			"[over budget by %d characters over the %d-character budget; %d characters omitted from this view. Consolidate the file to fit the budget; use read_file for the full file.]\n",
			omitted, max, omitted)
	}
	return sb.String()
}

// RenderGuidance renders the curation guidance block. When toolName is empty
// the guidance does not mention any write tool.
func RenderGuidance(toolName string) string {
	var sb strings.Builder
	sb.WriteString("## Memory guidance\n\n")
	if toolName != "" {
		fmt.Fprintf(&sb,
			"Use the `%s` tool (`target` = `memory` for agent notes, `user` for the user profile) to add, patch, remove, or restore entries; do not edit these files with edit_file.\n\n",
			toolName)
	}
	sb.WriteString("Save: durable user preferences, environment facts, project conventions, corrections, and decisions that apply beyond this conversation.\n")
	sb.WriteString("Skip: small talk, raw data dumps, temporary or ephemeral context, and facts that can easily be re-read or searched again.\n\n")
	sb.WriteString("Consolidate entries (merge duplicates, shorten or remove stale ones) before usage reaches 80%.\n")
	return sb.String()
}
