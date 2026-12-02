package vcc

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
)

// Entry represents a single persisted message line from a session JSONL file.
type Entry struct {
	Index     int
	Role      string
	Text      string
	Tools     []string
	toolCalls []recallToolCall
}

type recallToolCall struct {
	Name string
	Args map[string]any
}

// RecallRequest configures a retrieval call over a session JSONL file.
// Picoclaw's session history is linear, so no scope field is present.
type RecallRequest struct {
	Query  string
	Range  []int
	Expand []int
	Mode   string
	Page   int
}

// LoadEntries streams a session JSONL file line-by-line, preserving 0-based
// line positions as Entry.Index so #N references remain stable even when empty
// or corrupt lines are skipped. It returns the parsed entries and the 0-based
// line numbers that were skipped.
func LoadEntries(path string) ([]Entry, []int, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()

	reader := bufio.NewReaderSize(f, 64*1024)
	var entries []Entry
	var skipped []int

	for idx := 0; ; idx++ {
		line, err := reader.ReadBytes('\n')
		if len(line) == 0 && errors.Is(err, io.EOF) {
			break
		}

		trimmed := bytes.TrimSpace(line)
		if len(trimmed) == 0 {
			skipped = append(skipped, idx)
			if errors.Is(err, io.EOF) {
				break
			}
			continue
		}

		entry, ok := parseJSONLEntry(idx, trimmed)
		if !ok {
			skipped = append(skipped, idx)
		} else {
			entries = append(entries, entry)
		}

		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, nil, err
		}
	}

	return entries, skipped, nil
}

func parseJSONLEntry(idx int, raw []byte) (Entry, bool) {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return Entry{}, false
	}

	role, _ := m["role"].(string)
	if role == "" {
		return Entry{}, false
	}

	text := sanitize(textOf(m["content"]))
	tools, tcs := extractToolsAndCalls(m)

	return Entry{
		Index:     idx,
		Role:      role,
		Text:      text,
		Tools:     tools,
		toolCalls: tcs,
	}, true
}

func extractToolsAndCalls(m map[string]any) ([]string, []recallToolCall) {
	var tools []string
	var tcs []recallToolCall

	if rawTCs, ok := m["tool_calls"].([]any); ok {
		for _, item := range rawTCs {
			tcMap, ok := item.(map[string]any)
			if !ok {
				continue
			}
			name := ""
			var args map[string]any
			if fn, ok := tcMap["function"].(map[string]any); ok {
				name, _ = fn["name"].(string)
				args = parseArgsMap(fn["arguments"])
			}
			if name == "" {
				name, _ = tcMap["name"].(string)
			}
			if args == nil {
				args = parseArgsMap(tcMap["arguments"])
			}
			if name != "" {
				tools = append(tools, name)
				tcs = append(tcs, recallToolCall{Name: name, Args: args})
			}
		}
	}

	if len(tools) == 0 {
		if name, ok := m["name"].(string); ok && name != "" {
			tools = append(tools, name)
		}
	}

	return tools, tcs
}

func parseArgsMap(v any) map[string]any {
	switch a := v.(type) {
	case map[string]any:
		return a
	case string:
		a = strings.TrimSpace(a)
		if a == "" {
			return nil
		}
		var out map[string]any
		if err := json.Unmarshal([]byte(a), &out); err == nil {
			return out
		}
	}
	return nil
}

// Recall retrieves and formats entries from the session JSONL file at path
// according to req. It dispatches across five modes: touched, expand, range,
// query (regex with BM25 keyword fallback), and recent window.
func Recall(path string, req RecallRequest) (string, error) {
	entries, skipped, err := LoadEntries(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "no session transcript yet.", nil
		}
		return "", err
	}
	if len(entries) == 0 {
		return "no session transcript yet.", nil
	}

	switch {
	case req.Mode == "touched":
		return renderTouched(entries, req, skipped), nil
	case len(req.Expand) > 0:
		return renderExpand(entries, req, skipped), nil
	case len(req.Range) > 0:
		return renderRange(entries, req, skipped), nil
	case strings.TrimSpace(req.Query) != "":
		return renderSearch(entries, req, skipped), nil
	default:
		return renderRecent(entries, req, skipped), nil
	}
}
