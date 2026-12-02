package vcc

import (
	"fmt"
	"sort"
	"strings"
)

const (
	// PAGE_SIZE is the number of entries per page for keyword/regex search.
	PAGE_SIZE = 5
	// RANGE_PAGE_SIZE is the number of entries per page for range queries.
	RANGE_PAGE_SIZE = 20
	// RECENT_COUNT is the number of recent entries returned when no selector is given.
	RECENT_COUNT = 25

	maxRecallBytes = 50 * 1024
	bodyClipRunes  = 400
)

var touchedPathKeys = []string{
	"path",
	"file_path",
	"target_file",
	"TargetFile",
	"AbsolutePath",
	"file",
	"dir",
	"directory",
}

func renderEntrySummary(e Entry) string {
	header := fmt.Sprintf("[#%d] %s", e.Index, e.Role)
	if len(e.Tools) > 0 {
		header += fmt.Sprintf(" [tools: %s]", strings.Join(e.Tools, ", "))
	}
	body := strings.TrimSpace(e.Text)
	if len([]rune(body)) > bodyClipRunes {
		body = clip(body, bodyClipRunes) + "..."
	}
	if body == "" {
		return header
	}
	return header + "\n" + body
}

func unusedArgsNote(mode string, req RecallRequest) string {
	var unused []string
	if mode != "query" && strings.TrimSpace(req.Query) != "" {
		unused = append(unused, "query")
	}
	if mode != "range" && len(req.Range) > 0 {
		unused = append(unused, "range")
	}
	if mode != "expand" && len(req.Expand) > 0 {
		unused = append(unused, "expand")
	}
	if mode != "touched" && req.Mode != "" && req.Mode != mode {
		unused = append(unused, "mode")
	}
	if (mode == "expand" || mode == "touched" || mode == "recent") && req.Page > 0 {
		unused = append(unused, "page")
	}
	if len(unused) == 0 {
		return ""
	}
	return fmt.Sprintf("Note: unused arguments for mode %s: %s", mode, strings.Join(unused, ", "))
}

func clipOutput(s string) string {
	if len(s) <= maxRecallBytes {
		return s
	}
	const warning = "[WARNING: output clipped to 50 KB limit]\n"
	budget := maxRecallBytes - len(warning)
	if budget < 0 {
		budget = 0
	}
	// Trim on a valid UTF-8 rune boundary.
	clipped := s[:budget]
	for len(clipped) > 0 && (clipped[len(clipped)-1]&0xC0) == 0x80 {
		clipped = clipped[:len(clipped)-1]
	}
	return warning + clipped
}

func paginate(total, page, pageSize int) (start, end, totalPages int, ok bool) {
	if total == 0 {
		return 0, 0, 0, true
	}
	totalPages = (total + pageSize - 1) / pageSize
	if page <= 0 {
		page = 1
	}
	if page > totalPages {
		return 0, 0, totalPages, false
	}
	start = (page - 1) * pageSize
	end = start + pageSize
	if end > total {
		end = total
	}
	return start, end, totalPages, true
}

func appendNoteAndClip(parts []string, note string) string {
	if note != "" {
		parts = append([]string{note}, parts...)
	}
	return clipOutput(strings.Join(parts, "\n\n"))
}

func renderSearch(entries []Entry, req RecallRequest, _ []int) string {
	note := unusedArgsNote("query", req)
	var matched []Entry
	modeLabel := "regex"

	regexMatches, err := regexSearch(entries, req.Query)
	if err == nil && len(regexMatches) > 0 {
		matched = regexMatches
	} else {
		modeLabel = "keyword"
		scored := bm25Search(entries, req.Query)
		matched = make([]Entry, len(scored))
		for i, s := range scored {
			matched[i] = s.Entry
		}
	}

	if len(matched) == 0 {
		return appendNoteAndClip([]string{fmt.Sprintf("No matches for %q.", req.Query)}, note)
	}

	page := req.Page
	if page <= 0 {
		page = 1
	}
	start, end, totalPages, ok := paginate(len(matched), page, PAGE_SIZE)
	if !ok {
		msg := fmt.Sprintf("Page %d is out of range (valid pages: 1..%d, %d total matches).", page, totalPages, len(matched))
		return appendNoteAndClip([]string{msg}, note)
	}

	var parts []string
	parts = append(parts, fmt.Sprintf("Search (%s) page %d/%d (%d matches):", modeLabel, page, totalPages, len(matched)))
	for _, e := range matched[start:end] {
		parts = append(parts, renderEntrySummary(e))
	}
	return appendNoteAndClip(parts, note)
}

func renderRange(entries []Entry, req RecallRequest, _ []int) string {
	note := unusedArgsNote("range", req)
	startIdx := req.Range[0]
	endIdx := startIdx
	if len(req.Range) > 1 {
		endIdx = req.Range[1]
	}
	if endIdx < startIdx {
		startIdx, endIdx = endIdx, startIdx
	}

	var inRange []Entry
	for _, e := range entries {
		if e.Index >= startIdx && e.Index <= endIdx {
			inRange = append(inRange, e)
		}
	}
	if len(inRange) == 0 {
		return appendNoteAndClip([]string{fmt.Sprintf("No entries in range #%d..#%d.", startIdx, endIdx)}, note)
	}

	page := req.Page
	if page <= 0 {
		page = 1
	}
	start, end, totalPages, ok := paginate(len(inRange), page, RANGE_PAGE_SIZE)
	if !ok {
		msg := fmt.Sprintf("Page %d is out of range (valid pages: 1..%d, %d entries in #%d..#%d).", page, totalPages, len(inRange), startIdx, endIdx)
		return appendNoteAndClip([]string{msg}, note)
	}

	var parts []string
	parts = append(parts, fmt.Sprintf("Range #%d..#%d page %d/%d (%d entries):", startIdx, endIdx, page, totalPages, len(inRange)))
	for _, e := range inRange[start:end] {
		parts = append(parts, renderEntrySummary(e))
	}
	return appendNoteAndClip(parts, note)
}

func renderExpand(entries []Entry, req RecallRequest, _ []int) string {
	note := unusedArgsNote("expand", req)
	byIndex := make(map[int]Entry, len(entries))
	for _, e := range entries {
		byIndex[e.Index] = e
	}

	var parts []string
	for _, idx := range req.Expand {
		e, ok := byIndex[idx]
		if !ok {
			parts = append(parts, fmt.Sprintf("[#%d] not found", idx))
			continue
		}
		header := fmt.Sprintf("[#%d] %s", e.Index, e.Role)
		if len(e.Tools) > 0 {
			header += fmt.Sprintf(" [tools: %s]", strings.Join(e.Tools, ", "))
		}
		if e.Text != "" {
			parts = append(parts, header+"\n"+e.Text)
		} else {
			parts = append(parts, header)
		}
	}
	return appendNoteAndClip(parts, note)
}

func renderRecent(entries []Entry, req RecallRequest, _ []int) string {
	note := unusedArgsNote("recent", req)
	start := 0
	if len(entries) > RECENT_COUNT {
		start = len(entries) - RECENT_COUNT
	}
	recent := entries[start:]
	var parts []string
	parts = append(parts, fmt.Sprintf("Recent %d entries (of %d):", len(recent), len(entries)))
	for _, e := range recent {
		parts = append(parts, renderEntrySummary(e))
	}
	return appendNoteAndClip(parts, note)
}

func renderTouched(entries []Entry, req RecallRequest, _ []int) string {
	note := unusedArgsNote("touched", req)
	byPath := make(map[string]map[int]struct{})

	for _, e := range entries {
		for _, tc := range e.toolCalls {
			for _, key := range touchedPathKeys {
				if val, ok := tc.Args[key].(string); ok && strings.TrimSpace(val) != "" {
					p := strings.TrimSpace(val)
					if byPath[p] == nil {
						byPath[p] = make(map[int]struct{})
					}
					byPath[p][e.Index] = struct{}{}
				}
			}
		}
	}

	if len(byPath) == 0 {
		return appendNoteAndClip([]string{"No touched files recorded in tool calls."}, note)
	}

	paths := make([]string, 0, len(byPath))
	for p := range byPath {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	var lines []string
	lines = append(lines, fmt.Sprintf("Touched files (%d):", len(paths)))
	for _, p := range paths {
		idxSet := byPath[p]
		indices := make([]int, 0, len(idxSet))
		for idx := range idxSet {
			indices = append(indices, idx)
		}
		sort.Ints(indices)
		refs := make([]string, len(indices))
		for i, idx := range indices {
			refs[i] = fmt.Sprintf("#%d", idx)
		}
		lines = append(lines, fmt.Sprintf("- %s (%s)", p, strings.Join(refs, ", ")))
	}
	return appendNoteAndClip([]string{strings.Join(lines, "\n")}, note)
}
