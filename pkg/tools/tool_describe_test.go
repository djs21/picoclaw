package tools

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestToolDescribeTool_DeferredDirectNotFoundAndCap(t *testing.T) {
	reg := NewToolRegistry()
	reg.Register(&mockTestTool{name: "read_file", desc: "Read a file"})
	reg.RegisterHidden(&mockTestTool{name: "web_search", desc: "Search the web"})
	for i := 0; i < 10; i++ {
		reg.RegisterHidden(&mockTestTool{
			name: "deferred_" + string(rune('a'+i)),
			desc: "Deferred tool",
		})
	}

	tool := NewToolDescribeTool(reg)
	assert.Equal(t, ToolDescribeName, tool.Name())

	res := tool.Execute(context.Background(), map[string]any{
		"names": []any{"web_search", "read_file", "missing_tool"},
	})
	require.False(t, res.IsError, res.ForLLM)

	var resp toolDescribeResponse
	require.NoError(t, json.Unmarshal([]byte(res.ForLLM), &resp))
	assert.Contains(t, resp.Tools, "web_search")
	assert.Equal(t, "Search the web", resp.Tools["web_search"].Description)
	assert.Contains(t, resp.Errors, "read_file")
	assert.Contains(t, resp.NotFound, "missing_tool")

	// Single string convenience
	single := tool.Execute(context.Background(), map[string]any{"names": "web_search"})
	require.False(t, single.IsError, single.ForLLM)
	var singleResp toolDescribeResponse
	require.NoError(t, json.Unmarshal([]byte(single.ForLLM), &singleResp))
	assert.Contains(t, singleResp.Tools, "web_search")

	// Max 8 names cap
	tooMany := tool.Execute(context.Background(), map[string]any{
		"names": []any{
			"deferred_a", "deferred_b", "deferred_c", "deferred_d",
			"deferred_e", "deferred_f", "deferred_g", "deferred_h", "deferred_i",
		},
	})
	assert.True(t, tooMany.IsError)
	assert.Contains(t, tooMany.ForLLM, "8")
}

func TestToolDescribeTool_NilRegistry(t *testing.T) {
	tool := NewToolDescribeTool(nil)
	res := tool.Execute(context.Background(), map[string]any{"names": []any{"web_search"}})
	assert.True(t, res.IsError)
	assert.Contains(t, res.ForLLM, "no tool registry")
}

func TestValidateToolArgs_ListsAcceptedProperties(t *testing.T) {
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"query": map[string]any{"type": "string"},
			"limit": map[string]any{"type": "integer"},
		},
		"required": []string{"query"},
	}

	err := validateToolArgs(schema, map[string]any{"bogus": "x"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "query")

	err = validateToolArgs(schema, map[string]any{"query": "ok", "bogus": "x"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "limit")
	assert.Contains(t, err.Error(), "query")
	assert.Contains(t, err.Error(), ToolDescribeName)
}
