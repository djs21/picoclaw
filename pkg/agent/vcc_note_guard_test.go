package agent

import (
	"regexp"
	"testing"

	"github.com/sipeed/picoclaw/pkg/config"
	"github.com/sipeed/picoclaw/pkg/vcc"
)

// TestVCCNoteToolsExistInRegistry guards against "ghost tool instructions":
// any tool name referenced in VCC summary notes must be registered in the
// default VCC agent's tool registry.
func TestVCCNoteToolsExistInRegistry(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Agents.Defaults.Workspace = t.TempDir()
	cfg.Agents.Defaults.ContextManager = "vcc"
	inst := NewAgentInstance(nil, &cfg.Agents.Defaults, cfg, nil)

	toolMentionRe := regexp.MustCompile(`\bUse\s+([a-z][a-z0-9_]*)\b`)
	for _, note := range []string{vcc.RECALL_NOTE, vcc.TRANSCRIPT_NOTE} {
		for _, match := range toolMentionRe.FindAllStringSubmatch(note, -1) {
			toolName := match[1]
			if !inst.Tools.HasRegistered(toolName) {
				t.Fatalf("summary note %q references unregistered tool %q", note, toolName)
			}
		}
	}
}
