package tools

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/sipeed/picoclaw/pkg/memory"
	"github.com/sipeed/picoclaw/pkg/sessionnotes"
	"github.com/sipeed/picoclaw/pkg/vcc"
)

// VCCRecallTool retrieves earlier messages from the current session's JSONL
// transcript, including messages dropped from active context by compaction.
type VCCRecallTool struct {
	sessionsDir string
}

// NewVCCRecallTool creates a vcc_recall tool bound to sessionsDir.
func NewVCCRecallTool(sessionsDir string) *VCCRecallTool {
	return &VCCRecallTool{sessionsDir: sessionsDir}
}

func (t *VCCRecallTool) Name() string {
	return "vcc_recall"
}

func (t *VCCRecallTool) Description() string {
	return "Recall earlier parts of the current session transcript, including messages dropped by compaction. " +
		"Always use this before saying prior context is missing. " +
		"Supports five transcript modes: (1) range [start, end] to inspect a slice, (2) expand [indices...] to view full context around #N refs, " +
		"(3) query with mode=hybrid (keyword+recency search), (4) query with mode=touched (files/tools touched), and (5) page (paginated results). " +
		"Also accepts a Session Notebook observation id (12 lowercase hex) to return that observation and its exact #N source entries. " +
		"#N refers to the 0-based JSONL line index shown in summary refs."
}

func (t *VCCRecallTool) Parameters() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"id": map[string]any{
				"type":        "string",
				"description": "Session Notebook observation id (12 lowercase hex); resolves the observation and its exact #N source entries.",
			},
			"query": map[string]any{
				"type":        "string",
				"description": "Search query for hybrid or touched recall.",
			},
			"range": map[string]any{
				"type":        "array",
				"description": "Two-element [start, end] 0-based JSONL line range.",
				"items":       map[string]any{"type": "integer"},
				"minItems":    2,
				"maxItems":    2,
			},
			"expand": map[string]any{
				"type":        "array",
				"description": "List of #N 0-based JSONL line indices to expand.",
				"items":       map[string]any{"type": "integer"},
			},
			"mode": map[string]any{
				"type":        "string",
				"description": "Search mode: hybrid or touched.",
				"enum":        []string{"hybrid", "touched"},
			},
			"page": map[string]any{
				"type":        "integer",
				"description": "1-based page number for paginated results.",
			},
		},
	}
}

func (t *VCCRecallTool) Execute(ctx context.Context, args map[string]any) *ToolResult {
	key := ToolSessionKey(ctx)
	if key == "" {
		return ErrorResult("vcc_recall requires an active session key")
	}
	if id := stringArg(args, "id"); id != "" {
		out, found, err := sessionnotes.RecallObservation(
			memory.SessionNotebookPath(t.sessionsDir, key),
			memory.SessionJSONLPath(t.sessionsDir, key),
			id,
		)
		if err != nil {
			return ErrorResult(fmt.Sprintf("vcc_recall invalid id: %v", err))
		}
		if !found {
			return &ToolResult{
				ForLLM: fmt.Sprintf("no observation with id %s in this session's notebook", id),
				Silent: true,
			}
		}
		return &ToolResult{ForLLM: out, Silent: true}
	}

	req := vcc.RecallRequest{
		Query:  stringArg(args, "query"),
		Range:  intSliceArg(args, "range"),
		Expand: intSliceArg(args, "expand"),
		Mode:   stringArg(args, "mode"),
		Page:   intArg(args, "page"),
	}

	path := memory.SessionJSONLPath(t.sessionsDir, key)
	text, err := vcc.Recall(path, req)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &ToolResult{
				ForLLM: "belum ada transkrip",
				Silent: true,
			}
		}
		return ErrorResult(fmt.Sprintf("vcc_recall failed: %v", err))
	}

	return &ToolResult{
		ForLLM: text,
		Silent: true,
	}
}

func stringArg(args map[string]any, key string) string {
	v, ok := args[key]
	if !ok || v == nil {
		return ""
	}
	s, _ := v.(string)
	return s
}

func intArg(args map[string]any, key string) int {
	v, ok := args[key]
	if !ok || v == nil {
		return 0
	}
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	default:
		return 0
	}
}

func intSliceArg(args map[string]any, key string) []int {
	v, ok := args[key]
	if !ok || v == nil {
		return nil
	}
	switch s := v.(type) {
	case []int:
		return s
	case []any:
		out := make([]int, 0, len(s))
		for _, item := range s {
			switch n := item.(type) {
			case int:
				out = append(out, n)
			case int64:
				out = append(out, int(n))
			case float64:
				out = append(out, int(n))
			}
		}
		return out
	default:
		return nil
	}
}
