package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ToolDescribeName is the canonical name of the schema-reload discovery tool.
const ToolDescribeName = "tool_describe"

// maxDescribeNames bounds one describe payload so context stays compact.
const maxDescribeNames = 8

// ToolDescribeTool reloads the parameter schema for up to maxDescribeNames
// deferred (non-core) tools by exact name after history compaction or an
// argument validation error.
type ToolDescribeTool struct {
	registry *ToolRegistry
}

// NewToolDescribeTool constructs a ToolDescribeTool bound to registry.
func NewToolDescribeTool(registry *ToolRegistry) *ToolDescribeTool {
	return &ToolDescribeTool{registry: registry}
}

func (*ToolDescribeTool) Name() string { return ToolDescribeName }

func (*ToolDescribeTool) Description() string {
	return fmt.Sprintf(
		"Reload the JSON parameter schema for one or more deferred tools by exact name (up to %d). Use this when a previously loaded schema was compacted away or a tool call failed argument validation.",
		maxDescribeNames,
	)
}

func (*ToolDescribeTool) PromptMetadata() PromptMetadata {
	return PromptMetadata{
		Layer:  ToolPromptLayerCapability,
		Slot:   ToolPromptSlotTooling,
		Source: ToolPromptSourceDiscovery,
	}
}

func (*ToolDescribeTool) Parameters() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"names": map[string]any{
				"type":  "array",
				"items": map[string]any{"type": "string"},
				"description": fmt.Sprintf(
					"Exact deferred tool names to inspect (1-%d).",
					maxDescribeNames,
				),
			},
		},
		"required": []string{"names"},
	}
}

type toolDescribeEntry struct {
	Description string         `json:"description,omitempty"`
	Parameters  map[string]any `json:"parameters"`
}

type toolDescribeResponse struct {
	Tools    map[string]toolDescribeEntry `json:"tools,omitempty"`
	NotFound []string                     `json:"not_found,omitempty"`
	Errors   map[string]string            `json:"errors,omitempty"`
	Hint     string                       `json:"hint,omitempty"`
}

func (t *ToolDescribeTool) Execute(_ context.Context, args map[string]any) *ToolResult {
	names, err := describeToolNames(args)
	if err != nil {
		return ErrorResult(err.Error())
	}
	if t.registry == nil {
		return ErrorResult(ToolDescribeName + " is unavailable: no tool registry")
	}

	resp := toolDescribeResponse{}
	for _, name := range names {
		entry, ok := t.registry.GetEntry(name)
		if !ok {
			resp.NotFound = append(resp.NotFound, name)
			continue
		}
		if entry.IsCore {
			if resp.Errors == nil {
				resp.Errors = make(map[string]string, 1)
			}
			resp.Errors[name] = fmt.Sprintf(
				"%q is already a core tool; its schema is directly in context",
				name,
			)
			continue
		}
		if resp.Tools == nil {
			resp.Tools = make(map[string]toolDescribeEntry, len(names))
		}
		resp.Tools[name] = toolDescribeEntry{
			Description: entry.Tool.Description(),
			Parameters:  entry.Tool.Parameters(),
		}
	}

	if len(resp.NotFound) > 0 {
		resp.Hint = fmt.Sprintf(
			"Unknown tool name(s). Use %s or %s to find exact deferred tool names.",
			RegexSearchToolName,
			LoadToolName,
		)
	}

	payload, err := json.Marshal(resp)
	if err != nil {
		return ErrorResult(fmt.Sprintf("failed to encode %s response: %v", ToolDescribeName, err))
	}
	return &ToolResult{
		ForLLM:  string(payload),
		IsError: false,
	}
}

func describeToolNames(args map[string]any) ([]string, error) {
	raw, ok := args["names"]
	if !ok || raw == nil {
		return nil, errors.New("missing required parameter: 'names'")
	}

	var names []string
	seen := make(map[string]struct{})
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" {
			return
		}
		if _, dup := seen[s]; dup {
			return
		}
		seen[s] = struct{}{}
		names = append(names, s)
	}

	switch v := raw.(type) {
	case string:
		add(v)
	case []string:
		for _, s := range v {
			add(s)
		}
	case []any:
		for _, item := range v {
			s, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("names entries must be strings, got %T", item)
			}
			add(s)
		}
	default:
		return nil, fmt.Errorf("names must be a string or array of strings, got %T", raw)
	}

	if len(names) == 0 {
		return nil, errors.New("names must contain at least one non-empty tool name")
	}
	if len(names) > maxDescribeNames {
		return nil, fmt.Errorf("names accepts at most %d tools per call (got %d)", maxDescribeNames, len(names))
	}
	return names, nil
}
