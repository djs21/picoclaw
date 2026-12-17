package tools

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/sipeed/picoclaw/pkg/agentmemory"
)

// MemoryTool is the single controlled write door for workspace long-term
// memory: bounded entry lists in memory/MEMORY.md and USER.md.
type MemoryTool struct {
	workspace    string
	maxChars     int
	userMaxChars int
}

// NewMemoryTool creates a memory tool bound to a workspace and its budgets.
func NewMemoryTool(workspace string, maxChars, userMaxChars int) *MemoryTool {
	if maxChars <= 0 {
		maxChars = agentmemory.DefaultMaxChars
	}
	if userMaxChars <= 0 {
		userMaxChars = agentmemory.DefaultUserMaxChars
	}
	return &MemoryTool{
		workspace:    workspace,
		maxChars:     maxChars,
		userMaxChars: userMaxChars,
	}
}

// Name returns the tool name.
func (t *MemoryTool) Name() string { return "memory" }

// Description explains the tool contract and curation rules to the model.
func (t *MemoryTool) Description() string {
	return fmt.Sprintf(
		"Curate persistent workspace memory as a small bounded list of entries. "+
			"target=memory is the agent's long-term notes (memory/MEMORY.md, budget %d chars); "+
			"target=user is the user profile (USER.md, budget %d chars). "+
			"Send one batch of operations: add{content}, patch{old_text, content} (replaces a unique substring span inside one entry), "+
			"remove{old_text} (deletes the entry matching a unique substring), or restore{} (restores the previous version; must be the only operation). "+
			"The batch is validated on its final state: duplicates and unsafe content are rejected, and an over-budget result reports how many characters to free plus the current entries so you can consolidate and retry in one batch. "+
			"Save durable preferences, environment facts, conventions, and corrections; skip trivia, raw data, and ephemeral context. Consolidate before usage reaches 80%%.",
		t.maxChars, t.userMaxChars)
}

// Parameters returns the JSON schema for the memory tool.
func (t *MemoryTool) Parameters() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"target": map[string]any{
				"type":        "string",
				"enum":        []string{string(agentmemory.TargetMemory), string(agentmemory.TargetUser)},
				"description": "Which store to update: memory (agent notes) or user (user profile).",
			},
			"operations": map[string]any{
				"type":        "array",
				"description": "Ordered operations applied as one batch and validated on the final state.",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"action": map[string]any{
							"type":        "string",
							"enum":        []string{"add", "patch", "remove", "restore"},
							"description": "Operation kind.",
						},
						"content": map[string]any{
							"type":        "string",
							"description": "Entry text for add, or replacement text for patch.",
						},
						"old_text": map[string]any{
							"type":        "string",
							"description": "Unique substring identifying the entry/span for patch or remove.",
						},
					},
					"required": []string{"action"},
				},
			},
		},
		"required": []string{"target", "operations"},
	}
}

// Execute applies a memory write batch.
func (t *MemoryTool) Execute(_ context.Context, args map[string]any) *ToolResult {
	target := agentmemory.Target(strings.TrimSpace(stringArg(args, "target")))
	if !target.Valid() {
		return ErrorResult(fmt.Sprintf("memory: target must be %q or %q", agentmemory.TargetMemory, agentmemory.TargetUser))
	}
	ops, err := parseMemoryOps(args["operations"])
	if err != nil {
		return ErrorResult("memory: " + err.Error())
	}
	maxChars := t.maxChars
	if target == agentmemory.TargetUser {
		maxChars = t.userMaxChars
	}
	store := agentmemory.NewStore(t.workspace)
	res, err := store.Apply(target, maxChars, ops)
	if err != nil {
		return ErrorResult("memory: " + err.Error())
	}
	return &ToolResult{
		ForLLM: formatMemoryResult(res),
		Silent: true,
	}
}

func parseMemoryOps(raw any) ([]agentmemory.Op, error) {
	if raw == nil {
		return nil, fmt.Errorf("operations must not be empty")
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("operations must be an array")
	}
	if len(list) == 0 {
		return nil, fmt.Errorf("operations must not be empty")
	}
	ops := make([]agentmemory.Op, 0, len(list))
	for i, item := range list {
		obj, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("operation %d: must be an object", i+1)
		}
		op := agentmemory.Op{
			Action:  strings.TrimSpace(stringArg(obj, "action")),
			Content: stringArg(obj, "content"),
			OldText: stringArg(obj, "old_text"),
		}
		switch op.Action {
		case "add", "patch", "remove", "restore":
		default:
			return nil, fmt.Errorf("operation %d: unknown action %q (want add, patch, remove, restore)", i+1, op.Action)
		}
		ops = append(ops, op)
	}
	return ops, nil
}

func formatMemoryResult(res *agentmemory.Result) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "memory updated (target=%s", res.Doc.Target)
	if len(res.Counts) > 0 {
		keys := make([]string, 0, len(res.Counts))
		for k := range res.Counts {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			parts = append(parts, fmt.Sprintf("%s:%d", k, res.Counts[k]))
		}
		fmt.Fprintf(&sb, ", ops=%s", strings.Join(parts, ","))
	}
	sb.WriteString(")\n\n")
	sb.WriteString(agentmemory.RenderSection(res.Doc, "memory"))
	return sb.String()
}
