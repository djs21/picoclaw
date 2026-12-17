package agent

// MemoryPromptConfig configures bounded workspace memory rendering in the
// system prompt. When Enabled is false (the zero value) the legacy free-form
// MEMORY.md + USER.md + recent daily notes rendering is preserved unchanged.
type MemoryPromptConfig struct {
	Enabled      bool
	ToolEnabled  bool
	MaxChars     int
	UserMaxChars int
}

// WithMemoryConfig enables bounded memory rendering and sets the budgets.
func (cb *ContextBuilder) WithMemoryConfig(cfg MemoryPromptConfig) *ContextBuilder {
	cb.memoryConfig = cfg
	return cb
}

// renderMemoryContext returns the prompt memory section. Disabled mode is the
// legacy path; enabled mode renders both bounded stores through pkg/agentmemory
// and omits recent daily notes from automatic injection.
func (cb *ContextBuilder) renderMemoryContext() string {
	if !cb.memoryConfig.Enabled {
		return cb.memory.GetMemoryContext()
	}
	toolName := ""
	if cb.memoryConfig.ToolEnabled {
		toolName = "memory"
	}
	return cb.memory.GetBoundedMemoryContext(toolName, cb.memoryConfig.MaxChars, cb.memoryConfig.UserMaxChars)
}
