package commands

import (
	"context"
	"strings"
	"testing"

	"github.com/sipeed/picoclaw/pkg/usage"
)

func TestUsageCommand_AndCostAlias(t *testing.T) {
	var reply string
	req := Request{
		Text: "/usage",
		Reply: func(text string) error {
			reply = text
			return nil
		},
	}

	// Empty summary case.
	rtEmpty := &Runtime{
		GetUsageSummary: func() (usage.Summary, error) {
			return usage.Summary{ByModel: map[string]*usage.ModelTotals{}}, nil
		},
	}
	cmd := usageCommand()
	if cmd.Name != "usage" || len(cmd.Aliases) == 0 || cmd.Aliases[0] != "cost" {
		t.Fatalf("unexpected usage command metadata: name=%q aliases=%v", cmd.Name, cmd.Aliases)
	}
	if err := cmd.Handler(context.Background(), req, rtEmpty); err != nil {
		t.Fatalf("empty handler error: %v", err)
	}
	if !strings.Contains(strings.ToLower(reply), "no usage") {
		t.Fatalf("expected no usage message, got: %q", reply)
	}

	// Populated summary case.
	rtPopulated := &Runtime{
		GetUsageSummary: func() (usage.Summary, error) {
			return usage.Summary{
				Turns:             3,
				PromptTokens:      2000,
				CompletionTokens:  400,
				ReasoningTokens:   100,
				OutputTokens:      500,
				CachedInputTokens: 600,
				EstimatedCostUSD:  0.0042,
				ByModel: map[string]*usage.ModelTotals{
					"gpt-4o-mini": {
						Turns:             3,
						PromptTokens:      2000,
						OutputTokens:      500,
						CachedInputTokens: 600,
						EstimatedCostUSD:  0.0042,
					},
				},
			}, nil
		},
	}
	if err := cmd.Handler(context.Background(), req, rtPopulated); err != nil {
		t.Fatalf("populated handler error: %v", err)
	}
	for _, want := range []string{"2000", "500", "600", "gpt-4o-mini", "$0.0042"} {
		if !strings.Contains(reply, want) {
			t.Fatalf("reply missing %q: %q", want, reply)
		}
	}
}
