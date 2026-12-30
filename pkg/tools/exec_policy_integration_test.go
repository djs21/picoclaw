package tools

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestExecTool_AskPolicy_CustomAllowWrappedAndRejectsBypass(t *testing.T) {
	ws := t.TempDir()
	tool := &ExecTool{
		workingDir:           ws,
		restrictToWorkspace:  true,
		allowRemote:          true,
		unknownCommandPolicy: "ask",
		approvalTimeout:      time.Second,
		customAllowPatterns: []*regexp.Regexp{
			regexp.MustCompile(`^timeout\s+`),
			regexp.MustCompile(`^herdr\s+`),
		},
	}

	// Non-interactive channel context (no ApprovalRequester attached).
	ctx := WithToolSessionContext(context.Background(), "main", "sess-nonint-1", nil)

	// Wrapped allowed command MUST pass the approval gate (even if `herdr` isn't
	// installed in this test env, it must NOT fail with "Command requires approval").
	wrapped := "cd " + ws + " && herdr --session default agent list"
	res := tool.Execute(ctx, map[string]any{"action": "run", "command": wrapped})
	if strings.Contains(res.ForLLM, "Command requires approval") {
		t.Fatalf("wrapped custom_allow command was blocked by approval gate: %s", res.ForLLM)
	}

	// Chained high-risk command MUST NOT bypass the approval gate via prefix match.
	bypass := "herdr agent list && sudo whoami"
	res2 := tool.Execute(ctx, map[string]any{"action": "run", "command": bypass})
	if !res2.IsError || !strings.Contains(res2.ForLLM, "Command requires approval") {
		t.Fatalf("chained high-risk command bypassed approval gate: isErr=%v out=%q", res2.IsError, res2.ForLLM)
	}
}

func TestExecTool_AskPolicy_AlwaysSessionGrantDoesNotBypassHighRisk(t *testing.T) {
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "keep.txt"), []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(ws, "emptydir"), 0o755); err != nil {
		t.Fatal(err)
	}

	sessionKey := "sess-always-highrisk-guard"
	DefaultApprovalCoordinator.GrantAlways(sessionKey, "echo", "session", time.Minute)
	defer DefaultApprovalCoordinator.GrantAlways(sessionKey, "echo", "session", -time.Second)

	tool := &ExecTool{
		workingDir:           ws,
		restrictToWorkspace:  true,
		allowRemote:          true,
		unknownCommandPolicy: "ask",
		approvalTimeout:      time.Second,
		approvalAlwaysScope:  "session",
		approvalAlwaysTTL:    time.Minute,
	}

	var promptCalls atomic.Int32
	ctx := WithToolSessionContext(context.Background(), "main", sessionKey, nil)
	ctx = WithExecApprovalRequester(ctx, func(_ context.Context, _ ExecApprovalRequest) (bool, error) {
		promptCalls.Add(1)
		return false, nil // deny
	})

	// High-risk deletion commands MUST still prompt even with an active session Always grant.
	for _, cmd := range []string{"rm keep.txt", "rmdir emptydir"} {
		before := promptCalls.Load()
		res := tool.Execute(ctx, map[string]any{"action": "run", "command": cmd})
		if !res.IsError || !strings.Contains(res.ForLLM, "exec approval denied") {
			t.Fatalf("%q: expected approval denial, got isErr=%v out=%q", cmd, res.IsError, res.ForLLM)
		}
		if promptCalls.Load() != before+1 {
			t.Fatalf("%q: expected approval prompt call, before=%d after=%d", cmd, before, promptCalls.Load())
		}
	}

	// File must still exist.
	if _, err := os.Stat(filepath.Join(ws, "keep.txt")); err != nil {
		t.Fatalf("expected keep.txt preserved after denied rm: %v", err)
	}

	// RiskUnknown command in the same session IS covered by the session Always grant.
	before := promptCalls.Load()
	resUnknown := tool.Execute(ctx, map[string]any{"action": "run", "command": "nonexistent-unknown-tool-xyz"})
	if promptCalls.Load() != before {
		t.Fatalf("expected RiskUnknown command covered by session Always grant without prompting, got %s", resUnknown.ForLLM)
	}
}

func TestExecTool_AskPolicy_WrappedCommandReportsOffendingExecutable(t *testing.T) {
	ws := t.TempDir()
	tool := &ExecTool{
		workingDir:           ws,
		restrictToWorkspace:  true,
		allowRemote:          true,
		unknownCommandPolicy: "ask",
		approvalTimeout:      time.Second,
		approvalAlwaysScope:  "command",
		approvalAlwaysTTL:    time.Minute,
	}

	var gotExe string
	ctx := WithToolSessionContext(context.Background(), "main", "sess-wrap-exe", nil)
	ctx = WithExecApprovalRequester(ctx, func(_ context.Context, req ExecApprovalRequest) (bool, error) {
		gotExe = req.Executable
		return false, nil
	})

	_ = tool.Execute(ctx, map[string]any{"action": "run", "command": "cd " + ws + " && sed -n '1,5p' foo.txt"})
	if gotExe != "sed" {
		t.Fatalf("approval request Executable = %q, want %q", gotExe, "sed")
	}
}

func TestExecTool_BlockPolicy_EnforcesASTRiskChecks(t *testing.T) {
	ws := t.TempDir()
	tool := &ExecTool{
		workingDir:           ws,
		restrictToWorkspace:  true,
		allowRemote:          true,
		unknownCommandPolicy: "block",
	}
	ctx := WithToolSessionContext(context.Background(), "main", "sess-block-ast", nil)

	for _, cmd := range []string{"rm old.txt", "rmdir emptydir", "my-unknown-bin --flag"} {
		res := tool.Execute(ctx, map[string]any{"action": "run", "command": cmd})
		if !res.IsError || !strings.Contains(res.ForLLM, "Command blocked by safety guard") {
			t.Fatalf("block policy should reject %q via AST check, got isErr=%v out=%q", cmd, res.IsError, res.ForLLM)
		}
	}

	// Safe command must still run normally under block policy.
	resSafe := tool.Execute(ctx, map[string]any{"action": "run", "command": "echo hello"})
	if resSafe.IsError || !strings.Contains(resSafe.ForLLM, "hello") {
		t.Fatalf("block policy should allow safe command, got isErr=%v out=%q", resSafe.IsError, resSafe.ForLLM)
	}
}
