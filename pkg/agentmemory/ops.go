package agentmemory

import "strings"

// Op is one memory write operation inside a batch.
type Op struct {
	Action  string `json:"action"`
	Content string `json:"content,omitempty"`
	OldText string `json:"old_text,omitempty"`
}

// Result reports the outcome of a committed batch.
type Result struct {
	Doc    *Document
	Before *Document
	Counts map[string]int
}

// Apply executes a batch of operations against a target under the store lock,
// then writes the canonical file atomically. No file is modified when any
// operation or validation fails.
func (s *Store) Apply(target Target, maxChars int, ops []Op) (*Result, error) {
	if !target.Valid() {
		return nil, newError("invalid_target", "unknown memory target %q (want %q or %q)", target, TargetMemory, TargetUser)
	}
	if len(ops) == 0 {
		return nil, newError("invalid_ops", "operations must not be empty")
	}
	restoreCall := false
	for _, op := range ops {
		if op.Action == "restore" {
			restoreCall = true
			break
		}
	}
	if restoreCall && len(ops) != 1 {
		return nil, newError("invalid_ops", "restore must be the only operation in a batch")
	}
	maxChars = resolveMaxChars(target, maxChars)

	s.mu.Lock()
	defer s.mu.Unlock()

	doc, err := s.Load(target, maxChars)
	if err != nil {
		return nil, err
	}
	if restoreCall {
		return s.restoreLocked(doc, maxChars)
	}
	before := cloneDocument(doc)
	entries := append([]string(nil), doc.Entries...)
	counts := map[string]int{}

	for i, op := range ops {
		switch op.Action {
		case "add":
			content := strings.TrimSpace(op.Content)
			if content == "" {
				return nil, newError("invalid_ops", "operation %d (add): content is required", i+1)
			}
			if err := screenEntry(content); err != nil {
				return nil, err
			}
			entries = append(entries, content)
			counts["add"]++
		case "patch":
			if op.OldText == "" {
				return nil, newError("invalid_ops", "operation %d (patch): old_text is required", i+1)
			}
			entries, err = applyPatch(entries, op.OldText, op.Content)
			if err != nil {
				return nil, err
			}
			counts["patch"]++
		case "remove":
			if op.OldText == "" {
				return nil, newError("invalid_ops", "operation %d (remove): old_text is required", i+1)
			}
			entries, err = applyRemove(entries, op.OldText)
			if err != nil {
				return nil, err
			}
			counts["remove"]++
		default:
			return nil, newError("invalid_ops",
				"operation %d: unknown action %q (want add, patch, remove, restore)", i+1, op.Action)
		}
	}

	if err := validateFinalEntries(target, before, entries, maxChars); err != nil {
		return nil, err
	}
	doc.Entries = entries
	if err := s.commit(doc, before, counts); err != nil {
		return nil, err
	}
	return &Result{Doc: doc, Before: before, Counts: counts}, nil
}

func applyPatch(entries []string, oldText, content string) ([]string, error) {
	total := 0
	matchIdx := -1
	matchAt := -1
	for i, entry := range entries {
		n := strings.Count(entry, oldText)
		if n == 0 {
			continue
		}
		if total == 0 && n == 1 {
			matchIdx = i
			matchAt = strings.Index(entry, oldText)
		} else {
			matchIdx = -2
		}
		total += n
	}
	switch {
	case total == 0:
		return nil, newError("no_match",
			"patch: old_text %q did not match any entry; current entries:%s",
			oldText, formatEntryList(entries))
	case total > 1:
		return nil, newError("ambiguous_match",
			"patch: old_text %q matched %d occurrences; use a more specific substring; matching entries:%s",
			oldText, total, formatEntryList(matchingEntries(entries, oldText)))
	}

	entry := entries[matchIdx]
	updated := strings.TrimSpace(entry[:matchAt] + content + entry[matchAt+len(oldText):])
	if updated != "" {
		if err := screenEntry(updated); err != nil {
			return nil, err
		}
	}
	out := make([]string, 0, len(entries))
	out = append(out, entries[:matchIdx]...)
	if updated != "" {
		out = append(out, updated)
	}
	out = append(out, entries[matchIdx+1:]...)
	return out, nil
}

func applyRemove(entries []string, oldText string) ([]string, error) {
	indexes := matchingIndexes(entries, oldText)
	switch len(indexes) {
	case 0:
		return nil, newError("no_match",
			"remove: old_text %q did not match any entry; current entries:%s",
			oldText, formatEntryList(entries))
	case 1:
		out := make([]string, 0, len(entries)-1)
		out = append(out, entries[:indexes[0]]...)
		out = append(out, entries[indexes[0]+1:]...)
		return out, nil
	default:
		return nil, newError("ambiguous_match",
			"remove: old_text %q matched %d entries; use a more specific substring; matching entries:%s",
			oldText, len(indexes), formatEntryList(matchingEntries(entries, oldText)))
	}
}

func matchingIndexes(entries []string, needle string) []int {
	var indexes []int
	for i, entry := range entries {
		if strings.Contains(entry, needle) {
			indexes = append(indexes, i)
		}
	}
	return indexes
}

func matchingEntries(entries []string, needle string) []string {
	var matched []string
	for _, entry := range entries {
		if strings.Contains(entry, needle) {
			matched = append(matched, entry)
		}
	}
	return matched
}

func formatEntryList(entries []string) string {
	if len(entries) == 0 {
		return " (none)"
	}
	return "\n- " + strings.Join(entries, "\n- ")
}
