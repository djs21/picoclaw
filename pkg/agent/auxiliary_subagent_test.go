package agent

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/sipeed/picoclaw/pkg/config"
)

func TestApplyAuxiliarySubagentModel(t *testing.T) {
	newCfg := func(subagentSlot string) *config.Config {
		cfg := config.DefaultConfig()
		cfg.Agents.Defaults.Auxiliary.Subagent = subagentSlot
		cfg.ModelList = []*config.ModelConfig{
			{
				ModelName:     "cheap-subagent",
				Model:         "openai/gpt-4o-mini",
				APIKeys:       config.SimpleSecureStrings("sk-test-subagent"),
				ThinkingLevel: "low",
			},
		}
		return cfg
	}

	t.Run("unset keeps base agent model", func(t *testing.T) {
		cfg := newCfg("")
		base := &AgentInstance{ID: "main", Model: "primary-model", ThinkingLevel: ThinkingOff}
		child := *base

		applyAuxiliarySubagentModel(cfg, &child)
		assert.Equal(t, "primary-model", child.Model)
		assert.Equal(t, ThinkingOff, child.ThinkingLevel)
	})

	t.Run("unknown slot falls back gracefully to base agent model", func(t *testing.T) {
		cfg := newCfg("does-not-exist")
		base := &AgentInstance{ID: "main", Model: "primary-model", ThinkingLevel: ThinkingOff}
		child := *base

		applyAuxiliarySubagentModel(cfg, &child)
		assert.Equal(t, "primary-model", child.Model)
		assert.Equal(t, ThinkingOff, child.ThinkingLevel)
	})

	t.Run("valid slot overrides child model and leaves parent unchanged", func(t *testing.T) {
		cfg := newCfg("cheap-subagent")
		base := &AgentInstance{ID: "main", Model: "primary-model", ThinkingLevel: ThinkingOff}
		child := *base

		applyAuxiliarySubagentModel(cfg, &child)
		assert.Equal(t, "cheap-subagent", child.Model)
		assert.Equal(t, ThinkingLow, child.ThinkingLevel)
		assert.True(t, child.ThinkingLevelConfigured)
		assert.NotEmpty(t, child.Candidates)
		// Parent remains untouched
		assert.Equal(t, "primary-model", base.Model)
		assert.Equal(t, ThinkingOff, base.ThinkingLevel)
	})
}
