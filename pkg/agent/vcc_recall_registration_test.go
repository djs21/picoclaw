package agent

import (
	"context"
	"testing"

	"github.com/sipeed/picoclaw/pkg/config"
)

func newTestConfigForVCCRecall(t *testing.T, ctxMgr string, lazy bool, autoIntercept bool) *config.Config {
	t.Helper()
	cfg := config.DefaultConfig()
	cfg.Agents.Defaults.Workspace = t.TempDir()
	cfg.Agents.Defaults.ContextManager = ctxMgr
	cfg.Tools.LazyLoading.Enabled = lazy
	cfg.Tools.LazyLoading.AutoIntercept = autoIntercept
	return cfg
}

func TestVCCRecallRegistration_LegacyExcluded(t *testing.T) {
	cfg := newTestConfigForVCCRecall(t, "legacy", false, false)
	inst := NewAgentInstance(nil, &cfg.Agents.Defaults, cfg, nil)
	if _, ok := inst.Tools.Get("vcc_recall"); ok {
		t.Fatal("vcc_recall must not be registered when context_manager=legacy")
	}
}

func TestVCCRecallRegistration_SeahorseExcluded(t *testing.T) {
	cfg := newTestConfigForVCCRecall(t, "seahorse", false, false)
	inst := NewAgentInstance(nil, &cfg.Agents.Defaults, cfg, nil)
	if _, ok := inst.Tools.Get("vcc_recall"); ok {
		t.Fatal("vcc_recall must not be registered when context_manager=seahorse")
	}
}

func TestVCCRecallRegistration_NotebookCoreWhenLazyOff(t *testing.T) {
	cfg := newTestConfigForVCCRecall(t, "notebook", false, false)
	inst := NewAgentInstance(nil, &cfg.Agents.Defaults, cfg, nil)
	if _, ok := inst.Tools.Get("vcc_recall"); !ok {
		t.Fatal("vcc_recall must be registered as core tool for context_manager=notebook when lazy_loading=false")
	}
}

func TestVCCRecallRegistration_NotebookHiddenInManifestWhenLazyOn(t *testing.T) {
	cfg := newTestConfigForVCCRecall(t, "notebook", true, false)
	inst := NewAgentInstance(nil, &cfg.Agents.Defaults, cfg, nil)
	if _, ok := inst.Tools.Get("vcc_recall"); ok {
		t.Fatal("vcc_recall should be hidden when lazy_loading=true")
	}
	found := false
	for _, doc := range inst.Tools.SnapshotManifest() {
		if doc.Name == "vcc_recall" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("vcc_recall must appear in SnapshotManifest for notebook when hidden")
	}
}

func TestVCCRecallRegistration_VCCCoreWhenLazyOff(t *testing.T) {
	cfg := newTestConfigForVCCRecall(t, "vcc", false, false)
	inst := NewAgentInstance(nil, &cfg.Agents.Defaults, cfg, nil)
	if _, ok := inst.Tools.Get("vcc_recall"); !ok {
		t.Fatal("vcc_recall must be registered as core tool when lazy_loading=false")
	}
}

func TestVCCRecallRegistration_VCCHiddenAndAutoPromoteWhenLazyOn(t *testing.T) {
	cfg := newTestConfigForVCCRecall(t, "vcc", true, true)
	inst := NewAgentInstance(nil, &cfg.Agents.Defaults, cfg, nil)

	// Hidden: not in core Get, but present in SnapshotManifest.
	if _, ok := inst.Tools.Get("vcc_recall"); ok {
		t.Fatal("vcc_recall should be hidden (not in core Get) when lazy_loading=true")
	}

	foundInManifest := false
	for _, doc := range inst.Tools.SnapshotManifest() {
		if doc.Name == "vcc_recall" {
			foundInManifest = true
			break
		}
	}
	if !foundInManifest {
		t.Fatal("vcc_recall must appear in SnapshotManifest when hidden")
	}

	// AutoPromote when called directly with auto_intercept=true.
	res := inst.Tools.ExecuteWithContext(context.Background(), "vcc_recall", map[string]any{"range": []int{0, 1}}, "", "", nil)
	if res == nil {
		t.Fatal("expected non-nil ToolResult")
	}
	if _, ok := inst.Tools.Get("vcc_recall"); !ok {
		t.Fatal("vcc_recall should be promoted to active tools after direct call with auto_intercept=true")
	}
}
