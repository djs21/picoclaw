package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/creack/pty"

	"github.com/sipeed/picoclaw/pkg/config"
	"github.com/sipeed/picoclaw/pkg/constants"
	"github.com/sipeed/picoclaw/pkg/isolation"
	"github.com/sipeed/picoclaw/pkg/logger"
)

var (
	globalSessionManager = NewSessionManager()
	sessionManagerMu     sync.RWMutex
)

func getSessionManager() *SessionManager {
	sessionManagerMu.RLock()
	defer sessionManagerMu.RUnlock()
	return globalSessionManager
}

type ExecTool struct {
	workingDir           string
	timeout              time.Duration
	maxTimeoutSeconds    int64
	denyPatterns         []*regexp.Regexp
	customDenyPatterns   []*regexp.Regexp
	allowPatterns        []*regexp.Regexp
	customAllowPatterns  []*regexp.Regexp
	allowedPathPatterns  []*regexp.Regexp
	restrictToWorkspace  bool
	allowRemote            bool
	maxOutputChars         int
	unknownCommandPolicy   string
	approvalTimeout        time.Duration
	approvalAlwaysScope    string
	approvalAlwaysTTL      time.Duration
	sandbox                string
	sandboxROBinds         []string
	sandboxRWBinds         []string
	sandboxProbeErr        error
	fileToolsHint          string
	sessionManager         *SessionManager
	sessionCwdMu           sync.RWMutex
	sessionCwds            map[string]string
}

var (
	// hardlineDenyPatterns cannot be disabled by enable_deny_patterns=false or custom_allow_patterns.
	hardlineDenyPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(^|[^-\w])\b(format|mkfs|diskpart)\b\s`),
		regexp.MustCompile(`\bdd\s+if=`),
		regexp.MustCompile(
			`>\s*/dev/(sd[a-z]|hd[a-z]|vd[a-z]|xvd[a-z]|nvme\d|mmcblk\d|loop\d|dm-\d|md\d|sr\d|nbd\d)`,
		),
		regexp.MustCompile(`\b(shutdown|reboot|poweroff)\b`),
		regexp.MustCompile(`:\(\)\s*\{.*\};\s*:`),
		regexp.MustCompile(`\brm\s+((-[rRf]+|--recursive|--force)\s+)+/($|\*|\s|etc\b|usr\b|var\b|bin\b|sbin\b|lib\b|boot\b|dev\b|proc\b|sys\b|home\s*$)`),
		regexp.MustCompile(`\bkill\s+-9\s+1\b`),
		regexp.MustCompile(`\bkill\s+-1\b`),
		regexp.MustCompile(`\.picoclaw-trash`),
	}

	// selfProtectionHardlinePatterns protect the PicoClaw runtime, state dir, and service.
	selfProtectionHardlinePatterns = []*regexp.Regexp{
		regexp.MustCompile(`\b(rm|rmdir|mv|chmod|chown|shred|unlink)\b.*(~|\$\{?home\}?|/home/[^/\s]+|/root)/\.picoclaw(/|\s|$)`),
		regexp.MustCompile(`>\s*(~|\$\{?home\}?|/home/[^/\s]+|/root)/\.picoclaw(/|\s|$)`),
		regexp.MustCompile(`\b(pkill|killall)\b.*\bpicoclaw\b`),
		regexp.MustCompile(`\bsystemctl\s+(stop|disable|mask)\s+picoclaw`),
	}

	// opaqueFallbackPatterns only run when AST parsing fails or on Windows.
	opaqueFallbackPatterns = []*regexp.Regexp{
		regexp.MustCompile(`\$\([^)]+\)`),
		regexp.MustCompile(`\$\{[^}]+\}`),
		regexp.MustCompile("`[^`]+`"),
		regexp.MustCompile(`<<\s*EOF`),
		regexp.MustCompile(`\$\(\s*cat\s+`),
		regexp.MustCompile(`\$\(\s*curl\s+`),
		regexp.MustCompile(`\$\(\s*wget\s+`),
		regexp.MustCompile(`\$\(\s*which\s+`),
		regexp.MustCompile(`\beval\b`),
	}

	defaultDenyPatterns = []*regexp.Regexp{
		regexp.MustCompile(`\brm\s+-[rf]{1,2}\b`),
		regexp.MustCompile(`\bdel\s+/[fq]\b`),
		regexp.MustCompile(`\brmdir\s+/s\b`),
		regexp.MustCompile(`;\s*rm\s+-[rf]`),
		regexp.MustCompile(`&&\s*rm\s+-[rf]`),
		regexp.MustCompile(`\|\|\s*rm\s+-[rf]`),
		regexp.MustCompile(`\|\s*sh\b`),
		regexp.MustCompile(`\|\s*bash\b`),
		regexp.MustCompile(`\bcurl\b.*\|\s*(sh|bash)`),
		regexp.MustCompile(`\bwget\b.*\|\s*(sh|bash)`),
		regexp.MustCompile(`\bsudo\b`),
		regexp.MustCompile(`\bchmod\s+[0-7]{3,4}\b`),
		regexp.MustCompile(`\bchown\b`),
		regexp.MustCompile(`\bpkill\b`),
		regexp.MustCompile(`\bkillall\b`),
		regexp.MustCompile(`\bkill\b`),
		regexp.MustCompile(`\bnpm\s+install\s+-g\b`),
		regexp.MustCompile(`\bpip\s+install\s+--user\b`),
		regexp.MustCompile(`\bapt\s+(install|remove|purge)\b`),
		regexp.MustCompile(`\byum\s+(install|remove)\b`),
		regexp.MustCompile(`\bdnf\s+(install|remove)\b`),
		regexp.MustCompile(`\bdocker\s+run\b`),
		regexp.MustCompile(`\bdocker\s+exec\b`),
		regexp.MustCompile(`\bgit\s+push\b`),
		regexp.MustCompile(`\bgit\s+force\b`),
		regexp.MustCompile(`\bssh\b.*@`),
		regexp.MustCompile(`\bsource\s+.*\.sh\b`),
	}

	// windowsDenyPatterns contains PowerShell-specific deny patterns that only
	// apply on Windows, where commands are executed via powershell -Command.
	windowsDenyPatterns = []*regexp.Regexp{
		// [Text.Encoding] used to construct command strings at runtime.
		// Matches [Text.Encoding] and [System.Text.Encoding] variants.
		regexp.MustCompile(`\[(?:\w+\.)?text\.encoding\]`),
		// PowerShell -EncodedCommand flag (base64-encoded command) and all short forms.
		// Matches: -e, -ec, -enc, -en, -EncodedCommand (all with space prefix)
		regexp.MustCompile(` -e(?:$|\s)| -ec(?:$|\s)| -enc(?:$|\s)| -en(?:$|\s)| -encodedcommand\b`),
		// .GetString called on byte array to decode commands.
		regexp.MustCompile(`\.getstring\s*\(\s*\[byte\[\]`),
		// FromBase64String used in command construction chain.
		regexp.MustCompile(`frombase64string\(`),
		// PowerShell variable holding byte array used in GetString.
		regexp.MustCompile(`\$[a-zA-Z_]\w*\s*=\s*\[byte\[\]`),
		// Unicode escape sequences that could be used to construct commands.
		// Matches \uXXXX format used to represent characters like i = "i"
		regexp.MustCompile(`\\u[0-9a-fA-F]{4}`),
	}

	// absolutePathPattern matches absolute file paths in commands (Unix and Windows).
	absolutePathPattern = regexp.MustCompile(`[A-Za-z]:\\[^\\\"']+|/[^\s\"']+`)

	// safePaths are kernel pseudo-devices that are always safe to reference in
	// commands, regardless of workspace restriction. They contain no user data
	// and cannot cause destructive writes.
	safePaths = map[string]bool{
		"/dev/null":    true,
		"/dev/zero":    true,
		"/dev/random":  true,
		"/dev/urandom": true,
		"/dev/stdin":   true,
		"/dev/stdout":  true,
		"/dev/stderr":  true,
	}
)

func NewExecTool(workingDir string, restrict bool, allowPaths ...[]*regexp.Regexp) (*ExecTool, error) {
	return NewExecToolWithConfig(workingDir, restrict, nil, allowPaths...)
}

func NewExecToolWithConfig(
	workingDir string,
	restrict bool,
	cfg *config.Config,
	allowPaths ...[]*regexp.Regexp,
) (*ExecTool, error) {
	denyPatterns := make([]*regexp.Regexp, 0)
	customDenyPatterns := make([]*regexp.Regexp, 0)
	customAllowPatterns := make([]*regexp.Regexp, 0)
	var allowedPathPatterns []*regexp.Regexp
	allowRemote := true
	if len(allowPaths) > 0 {
		allowedPathPatterns = allowPaths[0]
	}

	if cfg != nil {
		execConfig := cfg.Tools.Exec
		enableDenyPatterns := execConfig.EnableDenyPatterns
		allowRemote = execConfig.AllowRemote
		if enableDenyPatterns {
			denyPatterns = append(denyPatterns, defaultDenyPatterns...)
			if runtime.GOOS == "windows" {
				denyPatterns = append(denyPatterns, windowsDenyPatterns...)
			}
			if len(execConfig.CustomDenyPatterns) > 0 {
				logger.InfoCF("tools", "using custom deny patterns", map[string]any{
					"patterns": execConfig.CustomDenyPatterns,
				})
				for _, pattern := range execConfig.CustomDenyPatterns {
					re, err := regexp.Compile(pattern)
					if err != nil {
						return nil, fmt.Errorf("invalid custom deny pattern %q: %w", pattern, err)
					}
					customDenyPatterns = append(customDenyPatterns, re)
				}
			}
		} else {
			// If deny patterns are disabled, we won't add any patterns, allowing all commands.
			logger.WarnCF("tools", "deny patterns are disabled, all commands will be allowed", nil)
		}
		for _, pattern := range execConfig.CustomAllowPatterns {
			re, err := regexp.Compile(pattern)
			if err != nil {
				return nil, fmt.Errorf("invalid custom allow pattern %q: %w", pattern, err)
			}
			customAllowPatterns = append(customAllowPatterns, re)
		}
	} else {
		denyPatterns = append(denyPatterns, defaultDenyPatterns...)
		if runtime.GOOS == "windows" {
			denyPatterns = append(denyPatterns, windowsDenyPatterns...)
		}
	}

	var timeout time.Duration
	var maxTimeoutSeconds int64
	var maxOutputChars int
	unknownPolicy := ""
	approvalTimeout := 60 * time.Second
	approvalAlwaysScope := "command"
	approvalAlwaysTTL := 60 * time.Minute
	sandboxMode := "none"
	var sandboxROBinds []string
	var sandboxRWBinds []string
	var sandboxProbeErr error
	var enabledFileTools []string
	if cfg != nil && cfg.Tools.Exec.TimeoutSeconds > 0 {
		timeout = time.Duration(cfg.Tools.Exec.TimeoutSeconds) * time.Second
	}
	if cfg != nil && cfg.Tools.Exec.MaxOutputChars > 0 {
		maxOutputChars = cfg.Tools.Exec.MaxOutputChars
	}
	if cfg != nil {
		unknownPolicy = cfg.Tools.Exec.EffectiveUnknownCommandPolicy()
		maxTimeoutSeconds = cfg.Tools.Exec.EffectiveMaxTimeoutSeconds()
		approvalTimeout = time.Duration(cfg.Tools.Exec.EffectiveApprovalTimeoutSeconds()) * time.Second
		approvalAlwaysScope = cfg.Tools.Exec.EffectiveApprovalAlwaysScope()
		approvalAlwaysTTL = time.Duration(cfg.Tools.Exec.EffectiveApprovalAlwaysTTLMinutes()) * time.Minute
		sandboxMode = cfg.Tools.Exec.EffectiveSandbox()
		if sandboxMode == "bwrap" {
			var roPats, rwPats []*regexp.Regexp
			sandboxROBinds, roPats = resolveExtraBindsWithPatterns(cfg.Tools.Exec.SandboxROBinds)
			sandboxRWBinds, rwPats = resolveExtraBindsWithPatterns(cfg.Tools.Exec.SandboxRWBinds)
			allowedPathPatterns = append(allowedPathPatterns, roPats...)
			allowedPathPatterns = append(allowedPathPatterns, rwPats...)
			if runtime.GOOS != "windows" {
				if probeErr := ProbeBwrapSandbox(workingDir); probeErr != nil {
					sandboxProbeErr = probeErr
					logger.WarnCF("tools", "bwrap startup canary probe failed (fail-closed)", map[string]any{
						"error": probeErr.Error(),
					})
				}
			}
		}
		if cfg.Tools.IsToolEnabled("read_file") {
			enabledFileTools = append(enabledFileTools, "read_file")
		}
		if cfg.Tools.IsToolEnabled("edit_file") {
			enabledFileTools = append(enabledFileTools, "edit_file")
		}
		if cfg.Tools.IsToolEnabled("list_dir") {
			enabledFileTools = append(enabledFileTools, "grep_search")
		}
	}
	fileToolsHint := ""
	if len(enabledFileTools) > 0 {
		fileToolsHint = "\nPrefer dedicated file tools over shell commands when available (" + strings.Join(enabledFileTools, ", ") + ")."
	}

	return &ExecTool{
		workingDir:           workingDir,
		timeout:              timeout,
		maxTimeoutSeconds:    maxTimeoutSeconds,
		denyPatterns:         denyPatterns,
		customDenyPatterns:   customDenyPatterns,
		allowPatterns:        nil,
		customAllowPatterns:  customAllowPatterns,
		allowedPathPatterns:  allowedPathPatterns,
		restrictToWorkspace:  restrict,
		allowRemote:          allowRemote,
		maxOutputChars:       maxOutputChars,
		unknownCommandPolicy: unknownPolicy,
		approvalTimeout:      approvalTimeout,
		approvalAlwaysScope:  approvalAlwaysScope,
		approvalAlwaysTTL:    approvalAlwaysTTL,
		sandbox:              sandboxMode,
		sandboxROBinds:       sandboxROBinds,
		sandboxRWBinds:       sandboxRWBinds,
		sandboxProbeErr:      sandboxProbeErr,
		fileToolsHint:        fileToolsHint,
		sessionManager:       getSessionManager(),
	}, nil
}

func (t *ExecTool) Name() string {
	return "exec"
}

func (t *ExecTool) Description() string {
	return `Execute shell commands. Use background=true for long-running commands (returns sessionId). Use pty=true for interactive commands (can combine with background=true). Use poll/read/write/send-keys/kill with sessionId to manage background sessions. Sessions auto-cleanup 30 minutes after process exits; use kill to terminate early. Output buffer limit: 1MB.` + t.fileToolsHint
}

//nolint:dupl // Tool parameter schemas intentionally use similar JSON-schema map literals.
func (t *ExecTool) Parameters() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"action": map[string]any{
				"type":        "string",
				"enum":        []string{"run", "list", "poll", "read", "write", "kill", "send-keys"},
				"description": "Action: run (execute command), list (show sessions), poll (check status), read (get output), write (send input), kill (terminate), send-keys (send keys to PTY)",
			},
			"command": map[string]any{
				"type":        "string",
				"description": "Shell command to execute (required for run)",
			},
			"sessionId": map[string]any{
				"type":        "string",
				"description": "Session ID (required for poll/read/write/kill/send-keys)",
			},
			"keys": map[string]any{
				"type":        "string",
				"description": "Key names for send-keys: up, down, left, right, enter, tab, escape, backspace, ctrl-c, ctrl-d, home, end, pageup, pagedown, f1-f12",
			},
			"data": map[string]any{
				"type":        "string",
				"description": "Data to write to stdin (required for write)",
			},
			"background": map[string]any{
				"type":        "string",
				"description": "Run in background immediately",
			},
			"pty": map[string]any{
				"type":        "string",
				"description": "Run in a pseudo-terminal (PTY) when available",
			},
			"cwd": map[string]any{
				"type":        "string",
				"description": "Working directory for the command",
			},
			"timeout": map[string]any{
				"type":        "integer",
				"description": "Optional foreground timeout in positive whole seconds, bounded by tools.exec.max_timeout_seconds. Omit to use the configured default. Do not use with background=true.",
				"minimum":     1,
			},
		},
		"required": []string{"action"},
	}
}

func (t *ExecTool) Execute(ctx context.Context, args map[string]any) *ToolResult {
	action, _ := args["action"].(string)
	if action == "" {
		return ErrorResult("action is required")
	}

	switch action {
	case "run":
		return t.executeRun(ctx, args)
	case "list":
		return t.executeList()
	case "poll":
		return t.executePoll(args)
	case "read":
		return t.executeRead(args)
	case "write":
		return t.executeWrite(args)
	case "kill":
		return t.executeKill(args)
	case "send-keys":
		return t.executeSendKeys(args)
	default:
		return ErrorResult(fmt.Sprintf("unknown action: %s", action))
	}
}

func (t *ExecTool) executeRun(ctx context.Context, args map[string]any) *ToolResult {
	command, ok := args["command"].(string)
	if !ok {
		return ErrorResult("command is required")
	}

	// GHSA-pv8c-p6jf-3fpp: block exec from remote channels (e.g. Telegram webhooks)
	// unless explicitly opted-in via config. Fail-closed: empty channel = blocked.
	if !t.allowRemote {
		channel := ToolChannel(ctx)
		if channel == "" {
			channel, _ = args["__channel"].(string)
		}
		channel = strings.TrimSpace(channel)
		if channel == "" || !constants.IsInternalChannel(channel) {
			return ErrorResult("exec is restricted to internal channels")
		}
	}

	getBoolArg := func(key string) bool {
		switch v := args[key].(type) {
		case bool:
			return v
		case string:
			return v == "true"
		}
		return false
	}
	isPty := getBoolArg("pty")
	isBackground := getBoolArg("background")
	timeout := t.timeout
	if raw, ok := args["timeout"]; ok {
		if isBackground {
			return ErrorResult("timeout is only supported for foreground commands")
		}
		var seconds float64
		switch v := raw.(type) {
		case float64:
			seconds = v
		case int:
			seconds = float64(v)
		case int64:
			seconds = float64(v)
		}
		if !(seconds >= 1) || seconds != math.Trunc(seconds) || math.IsInf(seconds, 0) {
			return ErrorResult("timeout must be a positive integer number of seconds")
		}
		if t.maxTimeoutSeconds == 0 {
			return ErrorResult("timeout overrides are disabled: no valid exec timeout ceiling is configured")
		}
		if seconds > float64(t.maxTimeoutSeconds) {
			return ErrorResult(fmt.Sprintf("timeout must be at most %d seconds", t.maxTimeoutSeconds))
		}
		timeout = time.Duration(seconds) * time.Second
	}

	if isPty {
		if runtime.GOOS == "windows" {
			return ErrorResult("PTY is not supported on Windows. Use background=true without pty.")
		}
	}

	cwd := t.workingDir
	explicitCwd := false
	if wd, ok := args["cwd"].(string); ok && wd != "" {
		explicitCwd = true
		if t.restrictToWorkspace && t.workingDir != "" {
			resolvedWD, err := validatePathWithAllowPaths(wd, t.workingDir, true, t.allowedPathPatterns)
			if err != nil {
				return ErrorResult("Command blocked by safety guard (" + err.Error() + ")")
			}
			cwd = resolvedWD
		} else {
			cwd = wd
		}
	} else if !isBackground && runtime.GOOS != "windows" {
		if saved := t.getSessionCwd(ToolSessionKey(ctx)); saved != "" {
			cwd = saved
		}
	}

	if cwd == "" {
		wd, err := os.Getwd()
		if err == nil {
			cwd = wd
		}
	}

	if guardError := t.guardCommand(command, cwd); guardError != "" {
		return ErrorResult(guardError)
	}

	// Evaluate AST risk classification in both "ask" and "block" modes.
	if t.unknownCommandPolicy == "ask" || t.unknownCommandPolicy == "block" {
		astRes := ClassifyShellCommandAST(command)
		switch astRes.Risk {
		case RiskBlocked:
			return ErrorResult(fmt.Sprintf("Command blocked by safety guard (%s)", astRes.Reason))
		case RiskUnknown, RiskHighRisk:
			exeName := astRes.Executable
			if exeName == "" {
				exeName = leadingCommandName(command)
			}
			sessionKey := ToolSessionKey(ctx)
			if t.matchesCustomAllow(command) {
				break
			}
			if t.unknownCommandPolicy == "block" {
				return ErrorResult(fmt.Sprintf("Command blocked by safety guard (%s: %s)", astRes.Risk, astRes.Reason))
			}
			// In-memory Always (TTL) grants apply strictly to RiskUnknown only.
			if astRes.Risk == RiskUnknown && DefaultApprovalCoordinator.HasAlwaysGrant(sessionKey, exeName, t.approvalAlwaysScope) {
				break
			}
			requester := ExecApprovalRequesterFromContext(ctx)
			if requester == nil {
				return ErrorResult(fmt.Sprintf("Command requires approval (%s: %s), but no interactive channel is available", astRes.Risk, astRes.Reason))
			}
			approved, err := requester(ctx, ExecApprovalRequest{
				SessionKey:  sessionKey,
				ChatID:      ToolChatID(ctx),
				Workspace:   t.workingDir,
				Executable:  exeName,
				Command:     command,
				Risk:        astRes.Risk.String(),
				Reason:      astRes.Reason,
				Timeout:     t.approvalTimeout,
				AlwaysScope: t.approvalAlwaysScope,
				AlwaysTTL:   t.approvalAlwaysTTL,
			})
			if err != nil {
				if errors.Is(err, ErrApprovalTimedOut) {
					return ErrorResult("exec approval timed out")
				}
				return ErrorResult(fmt.Sprintf("exec approval denied: %v", err))
			}
			if !approved {
				return ErrorResult("exec approval denied by user")
			}
		}
	}

	// Re-resolve symlinks immediately before execution to shrink the TOCTOU window
	// between validation and cmd.Dir assignment.
	if t.restrictToWorkspace && t.workingDir != "" && cwd != t.workingDir {
		resolved, err := filepath.EvalSymlinks(cwd)
		if err != nil {
			return ErrorResult(fmt.Sprintf("Command blocked by safety guard (path resolution failed: %v)", err))
		}
		if isAllowedPath(resolved, t.allowedPathPatterns) {
			cwd = resolved
		} else {
			absWorkspace, _ := filepath.Abs(t.workingDir)
			wsResolved, _ := filepath.EvalSymlinks(absWorkspace)
			if wsResolved == "" {
				wsResolved = absWorkspace
			}
			rel, err := filepath.Rel(wsResolved, resolved)
			if err != nil || !filepath.IsLocal(rel) {
				return ErrorResult("Command blocked by safety guard (working directory escaped workspace)")
			}
			cwd = resolved
		}
	}

	if t.sandbox == "bwrap" && runtime.GOOS != "windows" {
		if t.sandboxProbeErr != nil {
			return ErrorResult(fmt.Sprintf("exec sandbox=bwrap failed canary probe: %v", t.sandboxProbeErr))
		}
		if isBackground && isPty {
			return ErrorResult("exec sandbox=bwrap does not support pty=true background sessions")
		}
	}

	if isBackground {
		return t.runBackground(ctx, command, cwd, isPty)
	}

	return t.runSync(ctx, command, cwd, !explicitCwd, timeout)
}

func (t *ExecTool) buildBwrapCmd(ctx context.Context, cwd, command string) (*exec.Cmd, error) {
	if t.sandboxProbeErr != nil {
		return nil, fmt.Errorf("exec sandbox=bwrap failed canary probe: %w", t.sandboxProbeErr)
	}
	bwrapBin, lookErr := exec.LookPath("bwrap")
	if lookErr != nil {
		return nil, errors.New("exec sandbox=bwrap requested, but bwrap was not found in PATH")
	}
	homeDir, _ := os.UserHomeDir()
	bwrapArgs := BuildBwrapArgsWithBinds(t.workingDir, cwd, homeDir, command, t.sandboxROBinds, t.sandboxRWBinds)
	if ctx != nil {
		return exec.CommandContext(ctx, bwrapBin, bwrapArgs...), nil
	}
	return exec.Command(bwrapBin, bwrapArgs...), nil
}

func (t *ExecTool) matchesCustomAllow(command string) bool {
	return allNonSafeCallsMatchCustomAllow(command, t.customAllowPatterns)
}

func (t *ExecTool) getSessionCwd(sessionKey string) string {
	if sessionKey == "" {
		return ""
	}
	t.sessionCwdMu.RLock()
	defer t.sessionCwdMu.RUnlock()
	return t.sessionCwds[sessionKey]
}

func (t *ExecTool) setSessionCwd(sessionKey, dir string) {
	if sessionKey == "" || dir == "" {
		return
	}
	t.sessionCwdMu.Lock()
	defer t.sessionCwdMu.Unlock()
	if t.sessionCwds == nil {
		t.sessionCwds = make(map[string]string)
	}
	t.sessionCwds[sessionKey] = dir
}

func (t *ExecTool) runSync(ctx context.Context, command, cwd string, trackCwd bool, timeout time.Duration) *ToolResult {
	// A non-positive configured timeout leaves any caller deadline in effect.
	var cmdCtx context.Context
	var cancel context.CancelFunc
	if timeout > 0 {
		cmdCtx, cancel = context.WithTimeout(ctx, timeout)
	} else {
		cmdCtx, cancel = context.WithCancel(ctx)
	}
	defer cancel()

	var cmd *exec.Cmd
	cwdMarker := ""
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(cmdCtx, "powershell", "-NoProfile", "-NonInteractive", "-Command", command)
	} else {
		execCommand := command
		if trackCwd && ToolSessionKey(ctx) != "" && strings.TrimSpace(command) != "" {
			cwdMarker = makeCwdMarker()
			execCommand = wrapCommandWithCwdMarker(command, cwdMarker)
		}
		if t.sandbox == "bwrap" {
			var bwrapErr error
			cmd, bwrapErr = t.buildBwrapCmd(cmdCtx, cwd, execCommand)
			if bwrapErr != nil {
				return ErrorResult(bwrapErr.Error())
			}
		} else {
			cmd = exec.CommandContext(cmdCtx, "sh", "-c", execCommand)
		}
	}
	if cwd != "" {
		cmd.Dir = cwd
	}
	cmd.Env = sanitizedExecEnv(os.Environ(), cwd)

	prepareCommandForTermination(cmd)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	// Route shell execution through the shared isolation entry point so exec tool
	// subprocesses receive the same isolation policy as other integrations.
	if err := isolation.Start(cmd); err != nil {
		return ErrorResult(fmt.Sprintf("failed to start command: %v", err))
	}

	done := make(chan error, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				logger.ErrorCF("shell", "cmd.Wait goroutine panic recovered",
					map[string]any{
						"panic": fmt.Sprintf("%v", r),
						"stack": string(debug.Stack()),
					})
				done <- fmt.Errorf("panic in cmd.Wait: %v", r)
			}
		}()
		done <- cmd.Wait()
	}()

	var err error
	select {
	case err = <-done:
	case <-cmdCtx.Done():
		_ = terminateProcessTree(cmd)
		select {
		case err = <-done:
		case <-time.After(2 * time.Second):
			if cmd.Process != nil {
				_ = cmd.Process.Kill()
			}
			err = <-done
		}
	}

	rawStdout := stdout.String()
	if cwdMarker != "" {
		var reportedCwd string
		rawStdout, reportedCwd = stripCwdMarker(rawStdout, cwdMarker)
		if reportedCwd != "" && reportedCwd != cwd {
			if t.restrictToWorkspace && t.workingDir != "" {
				resolved, resolveErr := filepath.EvalSymlinks(reportedCwd)
				if resolveErr == nil {
					if isAllowedPath(resolved, t.allowedPathPatterns) {
						t.setSessionCwd(ToolSessionKey(ctx), resolved)
					} else {
						absWS, _ := filepath.Abs(t.workingDir)
						wsResolved, _ := filepath.EvalSymlinks(absWS)
						if wsResolved == "" {
							wsResolved = absWS
						}
						if rel, relErr := filepath.Rel(wsResolved, resolved); relErr == nil && filepath.IsLocal(rel) {
							t.setSessionCwd(ToolSessionKey(ctx), resolved)
						} else {
							logger.WarnCF("shell", "Ignoring persistent cwd outside workspace", map[string]any{
								"reported_cwd": reportedCwd,
								"workspace":    t.workingDir,
							})
						}
					}
				}
			} else {
				t.setSessionCwd(ToolSessionKey(ctx), reportedCwd)
			}
		}
	}

	output := stripANSI(rawStdout)
	if stderr.Len() > 0 {
		output += "\nSTDERR:\n" + stripANSI(stderr.String())
	}

	if err != nil {
		if errors.Is(cmdCtx.Err(), context.DeadlineExceeded) {
			msg := fmt.Sprintf("Command timed out after %v", timeout)
			if deadline, ok := ctx.Deadline(); ok {
				if effective, _ := cmdCtx.Deadline(); effective.Equal(deadline) {
					msg = "Command timed out: caller deadline exceeded"
				}
			}
			if output != "" {
				msg += "\n\nPartial output before timeout:\n" + output
			}
			return &ToolResult{
				ForLLM:  msg,
				ForUser: msg,
				IsError: true,
				Err:     fmt.Errorf("command timeout: %w", err),
			}
		}

		// Extract detailed exit information
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			exitCode := exitErr.ExitCode()
			output += fmt.Sprintf("\n\n[Command exited with code %d]", exitCode)

			// Add signal information if killed by signal (Unix)
			if exitCode == -1 {
				output += " (killed by signal)"
			}
			if note := exitNoteForCommand(command, exitCode); note != "" {
				output += "\n" + note
			}
		} else {
			output += fmt.Sprintf("\n\n[Command failed: %v]", err)
		}
	}

	if output == "" {
		output = "(no output)"
	}

	output = ApplyResultBudget(ctx, t.workingDir, output, t.maxOutputChars)

	if err != nil {
		return &ToolResult{
			ForLLM:  output,
			ForUser: output,
			IsError: true,
		}
	}

	return &ToolResult{
		ForLLM:  output,
		ForUser: output,
		IsError: false,
	}
}

func (t *ExecTool) runBackground(ctx context.Context, command, cwd string, ptyEnabled bool) *ToolResult {
	sessionID := generateSessionID()
	session := &ProcessSession{
		ID:         sessionID,
		Command:    command,
		PTY:        ptyEnabled,
		Background: true,
		StartTime:  time.Now().Unix(),
		Status:     "running",
		ptyKeyMode: PtyKeyModeCSI,
	}

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", command)
	} else if t.sandbox == "bwrap" {
		if ptyEnabled {
			return ErrorResult("exec sandbox=bwrap does not support pty=true background sessions")
		}
		var bwrapErr error
		cmd, bwrapErr = t.buildBwrapCmd(nil, cwd, command)
		if bwrapErr != nil {
			return ErrorResult(bwrapErr.Error())
		}
		cmd.Env = sanitizedExecEnv(os.Environ(), cwd)
	} else {
		cmd = exec.Command("sh", "-c", command)
	}
	if cwd != "" {
		cmd.Dir = cwd
	}

	prepareCommandForTermination(cmd)

	var stdoutReader io.ReadCloser
	var stderrReader io.ReadCloser
	var stdinWriter io.WriteCloser

	if ptyEnabled {
		ptmx, tty, err := pty.Open()
		if err != nil {
			return ErrorResult(fmt.Sprintf("failed to create PTY: %v", err))
		}

		cmd.Stdin = tty
		cmd.Stdout = tty
		cmd.Stderr = tty

		// For PTY, we need Setsid to create a new session.
		// Note: Setsid and Setpgid conflict, so we must replace SysProcAttr entirely.
		setSysProcAttrForPty(cmd)

		session.ptyMaster = ptmx
	} else {
		var err error
		stdoutReader, err = cmd.StdoutPipe()
		if err != nil {
			return ErrorResult(fmt.Sprintf("failed to create stdout pipe: %v", err))
		}
		stderrReader, err = cmd.StderrPipe()
		if err != nil {
			return ErrorResult(fmt.Sprintf("failed to create stderr pipe: %v", err))
		}
		stdinWriter, err = cmd.StdinPipe()
		if err != nil {
			return ErrorResult(fmt.Sprintf("failed to create stdin pipe: %v", err))
		}
		session.stdoutPipe = io.MultiReader(stdoutReader, stderrReader)
		session.stdinWriter = stdinWriter
	}

	// Background sessions use the same startup path so isolation stays consistent
	// with synchronous exec runs.
	if err := isolation.Start(cmd); err != nil {
		if session.ptyMaster != nil {
			_ = session.ptyMaster.Close()
		}
		return ErrorResult(fmt.Sprintf("failed to start command: %v", err))
	}

	session.PID = cmd.Process.Pid
	t.sessionManager.Add(session)

	session.outputBuffer = &bytes.Buffer{}

	// PTY mode: read from ptyMaster and wait for process
	// Note: On Linux, closing ptyMaster doesn't interrupt blocking Read() calls,
	// so we need cmd.Wait() in a separate goroutine to detect process exit.
	if session.PTY && session.ptyMaster != nil {
		go func() {
			defer func() {
				if r := recover(); r != nil {
					logger.ErrorCF("shell", "PTY cmd.Wait goroutine panic recovered",
						map[string]any{
							"panic": fmt.Sprintf("%v", r),
							"stack": string(debug.Stack()),
						})
					session.mu.Lock()
					session.Status = "error"
					session.mu.Unlock()
				}
			}()
			cmd.Wait() // Wait for process to exit
			session.mu.Lock()
			if cmd.ProcessState != nil {
				session.ExitCode = cmd.ProcessState.ExitCode()
			}
			session.Status = "done"
			session.mu.Unlock()
		}()

		go func() {
			defer func() {
				if r := recover(); r != nil {
					logger.ErrorCF("shell", "PTY read goroutine panic recovered",
						map[string]any{
							"panic": fmt.Sprintf("%v", r),
							"stack": string(debug.Stack()),
						})
				}
			}()
			buf := make([]byte, 4096)
			for {
				n, err := session.ptyMaster.Read(buf)
				if n > 0 {
					raw := string(buf[:n])
					if mode := detectPtyKeyMode(raw); mode != PtyKeyModeNotFound && mode != session.GetPtyKeyMode() {
						session.SetPtyKeyMode(mode)
					}

					session.mu.Lock()
					if session.outputBuffer.Len() >= maxOutputBufferSize {
						if !session.outputTruncated {
							session.outputBuffer.WriteString(outputTruncateMarker)
							session.outputTruncated = true
						}
					} else {
						session.outputBuffer.Write(buf[:n])
					}
					session.mu.Unlock()
				}
				if err != nil {
					break
				}
			}
		}()
	} else {
		// Non-PTY mode: single goroutine reads pipes.
		// When Read() returns EOF (pipe closed), we break.
		// When process exits, OS closes pipe write end → Read() returns EOF → we exit.
		go func() {
			defer func() {
				if r := recover(); r != nil {
					logger.ErrorCF("shell", "pipe read goroutine panic recovered",
						map[string]any{
							"panic": fmt.Sprintf("%v", r),
							"stack": string(debug.Stack()),
						})
				}
			}()
			buf := make([]byte, 4096)

			// Read stdout
			for {
				n, err := stdoutReader.Read(buf)
				if n > 0 {
					session.mu.Lock()
					if session.outputBuffer.Len() >= maxOutputBufferSize {
						if !session.outputTruncated {
							session.outputBuffer.WriteString(outputTruncateMarker)
							session.outputTruncated = true
						}
					} else {
						session.outputBuffer.Write(buf[:n])
					}
					session.mu.Unlock()
				}
				if err != nil {
					break
				}
			}

			// Read stderr
			for {
				n, err := stderrReader.Read(buf)
				if n > 0 {
					session.mu.Lock()
					if session.outputBuffer.Len() >= maxOutputBufferSize {
						if !session.outputTruncated {
							session.outputBuffer.WriteString(outputTruncateMarker)
							session.outputTruncated = true
						}
					} else {
						session.outputBuffer.Write(buf[:n])
					}
					session.mu.Unlock()
				}
				if err != nil {
					break
				}
			}

			// All pipes closed, get exit status
			if stdinWriter != nil {
				_ = stdinWriter.Close()
			}
			cmd.Wait()

			session.mu.Lock()
			if cmd.ProcessState != nil {
				session.ExitCode = cmd.ProcessState.ExitCode()
			}
			session.Status = "done"
			session.mu.Unlock()
		}()
	}

	resp := ExecResponse{
		SessionID: sessionID,
		Status:    "running",
	}
	data, err := json.Marshal(resp)
	if err != nil {
		return ErrorResult(err.Error())
	}
	return &ToolResult{
		ForLLM:  string(data),
		ForUser: fmt.Sprintf("Session %s started", sessionID),
		IsError: false,
	}
}

func (t *ExecTool) executeList() *ToolResult {
	sessions := t.sessionManager.List()
	resp := ExecResponse{
		Sessions: sessions,
	}
	data, err := json.Marshal(resp)
	if err != nil {
		return ErrorResult(err.Error())
	}
	return &ToolResult{
		ForLLM:  string(data),
		ForUser: fmt.Sprintf("%d active sessions", len(sessions)),
		IsError: false,
	}
}

func (t *ExecTool) executePoll(args map[string]any) *ToolResult {
	sessionID, ok := args["sessionId"].(string)
	if !ok {
		return ErrorResult("sessionId is required")
	}

	session, err := t.sessionManager.Get(sessionID)
	if err != nil {
		if errors.Is(err, ErrSessionNotFound) {
			return ErrorResult(fmt.Sprintf("session not found: %s", sessionID))
		}
		return ErrorResult(err.Error())
	}

	resp := ExecResponse{
		SessionID: sessionID,
		Status:    session.GetStatus(),
		ExitCode:  session.GetExitCode(),
	}
	data, err := json.Marshal(resp)
	if err != nil {
		return ErrorResult(err.Error())
	}
	return &ToolResult{
		ForLLM:  string(data),
		IsError: false,
	}
}

func (t *ExecTool) executeRead(args map[string]any) *ToolResult {
	sessionID, ok := args["sessionId"].(string)
	if !ok {
		return ErrorResult("sessionId is required")
	}

	session, err := t.sessionManager.Get(sessionID)
	if err != nil {
		if errors.Is(err, ErrSessionNotFound) {
			return ErrorResult(fmt.Sprintf("session not found: %s", sessionID))
		}
		return ErrorResult(err.Error())
	}

	output := session.Read()

	resp := ExecResponse{
		SessionID: sessionID,
		Output:    output,
		Status:    session.GetStatus(),
	}
	data, err := json.Marshal(resp)
	if err != nil {
		return ErrorResult(err.Error())
	}
	return &ToolResult{
		ForLLM:  string(data),
		IsError: false,
	}
}

func (t *ExecTool) guardSessionInput(input string) *ToolResult {
	command := strings.TrimSpace(input)
	if command == "" {
		return nil
	}
	cwd := t.workingDir
	if cwd == "" {
		if wd, err := os.Getwd(); err == nil {
			cwd = wd
		}
	}
	if guardErr := t.guardCommand(command, cwd); guardErr != "" {
		return ErrorResult(guardErr)
	}
	return nil
}

func (t *ExecTool) executeWrite(args map[string]any) *ToolResult {
	sessionID, ok := args["sessionId"].(string)
	if !ok {
		return ErrorResult("sessionId is required")
	}

	data, ok := args["data"].(string)
	if !ok {
		return ErrorResult("data is required")
	}

	session, err := t.sessionManager.Get(sessionID)
	if err != nil {
		if errors.Is(err, ErrSessionNotFound) {
			return ErrorResult(fmt.Sprintf("session not found: %s", sessionID))
		}
		return ErrorResult(err.Error())
	}

	if session.IsDone() {
		return ErrorResult(fmt.Sprintf("process already exited with code %d", session.GetExitCode()))
	}

	if guardResult := t.guardSessionInput(data); guardResult != nil {
		return guardResult
	}

	if err = session.Write(data); err != nil {
		if errors.Is(err, ErrSessionDone) {
			return ErrorResult(fmt.Sprintf("process already exited with code %d", session.GetExitCode()))
		}
		return ErrorResult(fmt.Sprintf("failed to write to session: %v", err))
	}

	resp := ExecResponse{
		SessionID: sessionID,
		Status:    session.GetStatus(),
	}
	respData, err := json.Marshal(resp)
	if err != nil {
		return ErrorResult(err.Error())
	}
	return &ToolResult{
		ForLLM:  string(respData),
		IsError: false,
	}
}

func (t *ExecTool) executeKill(args map[string]any) *ToolResult {
	sessionID, ok := args["sessionId"].(string)
	if !ok {
		return ErrorResult("sessionId is required")
	}

	session, err := t.sessionManager.Get(sessionID)
	if err != nil {
		if errors.Is(err, ErrSessionNotFound) {
			return ErrorResult(fmt.Sprintf("session not found: %s", sessionID))
		}
		return ErrorResult(err.Error())
	}

	if session.IsDone() {
		return ErrorResult(fmt.Sprintf("process already exited with code %d", session.GetExitCode()))
	}

	if err = session.Kill(); err != nil {
		return ErrorResult(fmt.Sprintf("failed to kill session: %v", err))
	}

	t.sessionManager.Remove(sessionID)

	resp := ExecResponse{
		SessionID: sessionID,
		Status:    "done",
	}
	data, err := json.Marshal(resp)
	if err != nil {
		return ErrorResult(err.Error())
	}
	return &ToolResult{
		ForLLM:  string(data),
		ForUser: fmt.Sprintf("Session %s killed", sessionID),
		IsError: false,
	}
}

// keyMap maps key names to their escape sequences.
var keyMap = map[string]string{
	"enter":     "\r",
	"return":    "\r",
	"tab":       "\t",
	"escape":    "\x1b",
	"esc":       "\x1b",
	"space":     " ",
	"backspace": "\x7f",
	"bspace":    "\x7f",
	"up":        "\x1b[A",
	"down":      "\x1b[B",
	"right":     "\x1b[C",
	"left":      "\x1b[D",
	"home":      "\x1b[1~",
	"end":       "\x1b[4~",
	"pageup":    "\x1b[5~",
	"pagedown":  "\x1b[6~",
	"pgup":      "\x1b[5~",
	"pgdn":      "\x1b[6~",
	"insert":    "\x1b[2~",
	"ic":        "\x1b[2~",
	"delete":    "\x1b[3~",
	"del":       "\x1b[3~",
	"dc":        "\x1b[3~",
	"btab":      "\x1b[Z",
	"f1":        "\x1bOP",
	"f2":        "\x1bOQ",
	"f3":        "\x1bOR",
	"f4":        "\x1bOS",
	"f5":        "\x1b[15~",
	"f6":        "\x1b[17~",
	"f7":        "\x1b[18~",
	"f8":        "\x1b[19~",
	"f9":        "\x1b[20~",
	"f10":       "\x1b[21~",
	"f11":       "\x1b[23~",
	"f12":       "\x1b[24~",
}

// ss3KeysMap maps key names to SS3 escape sequences
var ss3KeysMap = map[string]string{
	"up":    "\x1bOA",
	"down":  "\x1bOB",
	"right": "\x1bOC",
	"left":  "\x1bOD",
	"home":  "\x1bOH",
	"end":   "\x1bOF",
}

func detectPtyKeyMode(raw string) PtyKeyMode {
	const SMKX = "\x1b[?1h"
	const RMKX = "\x1b[?1l"

	lastSmkx := strings.LastIndex(raw, SMKX)
	lastRmkx := strings.LastIndex(raw, RMKX)

	if lastSmkx == -1 && lastRmkx == -1 {
		return PtyKeyModeNotFound
	}

	if lastSmkx > lastRmkx {
		return PtyKeyModeSS3
	}
	return PtyKeyModeCSI
}

// encodeKeyToken encodes a single key token into its escape sequence.
// Supports:
//   - Named keys: "enter", "tab", "up", "ctrl-c", "alt-x", etc.
//   - Ctrl modifier: "ctrl-c" or "c-c" (sends Ctrl+char)
//   - Alt modifier: "alt-x" or "m-x" (sends ESC+char)
func encodeKeyToken(token string, ptyKeyMode PtyKeyMode) (string, error) {
	token = strings.ToLower(strings.TrimSpace(token))
	if token == "" {
		return "", nil
	}

	// Handle ctrl-X format (c-x)
	if strings.HasPrefix(token, "c-") {
		if len(token) == 3 {
			char := token[2]
			if char >= 'a' && char <= 'z' {
				return string(rune(char) & 0x1f), nil // ctrl-a through ctrl-z
			}
		}
		return "", fmt.Errorf("invalid ctrl key: %s", token)
	}

	// Handle ctrl-X format (ctrl-x)
	if strings.HasPrefix(token, "ctrl-") {
		if len(token) == 6 {
			char := token[5]
			if char >= 'a' && char <= 'z' {
				return string(rune(char) & 0x1f), nil
			}
		}
		return "", fmt.Errorf("invalid ctrl key: %s", token)
	}

	// Handle alt-X format (m-x or alt-x)
	if strings.HasPrefix(token, "m-") || strings.HasPrefix(token, "alt-") {
		var char string
		if strings.HasPrefix(token, "m-") {
			char = token[2:]
		} else {
			char = token[4:]
		}
		if len(char) == 1 {
			return "\x1b" + char, nil
		}
		return "", fmt.Errorf("invalid alt key: %s", token)
	}

	// Handle shift modifier for special keys (shift-up, shift-down, etc.)
	if strings.HasPrefix(token, "s-") || strings.HasPrefix(token, "shift-") {
		var key string
		if strings.HasPrefix(token, "s-") {
			key = token[2:]
		} else {
			key = token[6:]
		}
		// Apply shift modifier: for single-char keys, return uppercase
		if seq, ok := keyMap[key]; ok {
			// For escape sequences, we can't easily add shift
			// For single-char keys (letters), return uppercase
			if len(seq) == 1 {
				return strings.ToUpper(seq), nil
			}
			return seq, nil
		}
		return "", fmt.Errorf("unknown key with shift: %s", key)
	}

	if ptyKeyMode == PtyKeyModeSS3 {
		if seq, ok := ss3KeysMap[token]; ok {
			return seq, nil
		}
	}

	if seq, ok := keyMap[token]; ok {
		return seq, nil
	}

	return "", fmt.Errorf("unknown key: %s (use write action for text input)", token)
}

// encodeKeySequence encodes a slice of key tokens into a single string.
func encodeKeySequence(tokens []string, ptyKeyMode PtyKeyMode) (string, error) {
	var result string
	for _, token := range tokens {
		seq, err := encodeKeyToken(token, ptyKeyMode)
		if err != nil {
			return "", err
		}
		result += seq
	}
	return result, nil
}

func (t *ExecTool) executeSendKeys(args map[string]any) *ToolResult {
	sessionID, ok := args["sessionId"].(string)
	if !ok {
		return ErrorResult("sessionId is required")
	}

	keysStr, ok := args["keys"].(string)
	if !ok {
		return ErrorResult("keys must be a string")
	}

	if keysStr == "" {
		return ErrorResult("keys cannot be empty")
	}

	// Parse comma-separated key names
	keyNames := strings.Split(keysStr, ",")
	var keys []string
	for _, k := range keyNames {
		k = strings.TrimSpace(k)
		if k != "" {
			keys = append(keys, k)
		}
	}

	if len(keys) == 0 {
		return ErrorResult("keys cannot be empty")
	}

	session, err := t.sessionManager.Get(sessionID)
	if err != nil {
		if errors.Is(err, ErrSessionNotFound) {
			return ErrorResult(fmt.Sprintf("session not found: %s", sessionID))
		}
		return ErrorResult(err.Error())
	}

	ptyKeyMode := session.GetPtyKeyMode()

	data, err := encodeKeySequence(keys, ptyKeyMode)
	if err != nil {
		return ErrorResult(fmt.Sprintf("invalid key: %v", err))
	}

	if session.IsDone() {
		return ErrorResult(fmt.Sprintf("process already exited with code %d", session.GetExitCode()))
	}

	if guardResult := t.guardSessionInput(data); guardResult != nil {
		return guardResult
	}

	if err = session.Write(data); err != nil {
		if errors.Is(err, ErrSessionDone) {
			return ErrorResult(fmt.Sprintf("process already exited with code %d", session.GetExitCode()))
		}
		return ErrorResult(fmt.Sprintf("failed to send keys: %v", err))
	}

	resp := ExecResponse{
		SessionID: sessionID,
		Status:    "running",
		Output:    fmt.Sprintf("Sent keys: %v", keys),
	}
	respData, err := json.Marshal(resp)
	if err != nil {
		return ErrorResult(err.Error())
	}
	return &ToolResult{
		ForLLM:  string(respData),
		IsError: false,
	}
}

// expandWindowsPaths expands PowerShell ($env:VAR), CMD (%VAR%), and ~
// references to concrete paths before workspace containment checks on Windows.
func expandWindowsPaths(cmd, homeDir string) string {
	cmd = expandPowerShellEnvVars(cmd)
	if homeDir != "" {
		cmd = strings.ReplaceAll(cmd, "~", filepath.FromSlash(homeDir))
	}
	return cmd
}

// expandPowerShellEnvVars expands environment variable syntax used by both
// PowerShell ($env:VAR) and CMD (%VAR%) to their actual values.
func expandPowerShellEnvVars(cmd string) string {
	// Handle PowerShell style: $env:VAR and ${env:VAR}
	rePs := regexp.MustCompile(`\$\{?env:(\w+)\}?`)
	cmd = rePs.ReplaceAllStringFunc(cmd, func(match string) string {
		varName := rePs.FindStringSubmatch(match)[1]
		if val := os.Getenv(varName); val != "" {
			return val
		}
		return match
	})

	// Handle CMD style: %VAR%
	reCmd := regexp.MustCompile(`%([^%]+)%`)
	return reCmd.ReplaceAllStringFunc(cmd, func(match string) string {
		varName := reCmd.FindStringSubmatch(match)[1]
		if val := os.Getenv(varName); val != "" {
			return val
		}
		return match
	})
}

func (t *ExecTool) commandMatchesAllowPattern(lower string) bool {
	for _, pattern := range t.allowPatterns {
		if pattern.MatchString(lower) {
			return true
		}
	}
	for _, pattern := range t.customAllowPatterns {
		if pattern.MatchString(lower) {
			return true
		}
	}
	return false
}

func (t *ExecTool) guardCommand(command, cwd string) string {
	cmd := strings.TrimSpace(command)
	lower := strings.ToLower(cmd)

	// Hardline and self-protection deny patterns always apply, even when
	// enable_deny_patterns=false or custom_allow_patterns is permissive.
	for _, pattern := range hardlineDenyPatterns {
		if pattern.MatchString(lower) {
			return "Command blocked by safety guard (hardline dangerous pattern detected)"
		}
	}
	for _, pattern := range selfProtectionHardlinePatterns {
		if pattern.MatchString(lower) {
			return "Command blocked by safety guard (self-protection rule triggered)"
		}
	}

	// Custom deny patterns always run on the raw command string so secret-safety
	// rules (e.g. jq $ENV checks, #3079) cannot be bypassed by heredoc masking.
	for _, pattern := range t.customDenyPatterns {
		if pattern.MatchString(lower) {
			return "Command blocked by safety guard (dangerous pattern detected)"
		}
	}

	rawProg, parseOK := parseBashAST(cmd)
	maskedCmd := cmd
	maskedProg := rawProg
	maskedParseOK := parseOK
	if parseOK && rawProg != nil {
		maskedCmd = maskSafeQuotedHeredocsAST(cmd, rawProg)
		if maskedCmd != cmd {
			maskedProg, maskedParseOK = parseBashAST(maskedCmd)
		}
	}
	maskedLower := strings.ToLower(maskedCmd)

	// Default deny patterns run on the conservatively-masked command string.
	for _, pattern := range t.denyPatterns {
		if pattern.MatchString(maskedLower) {
			return "Command blocked by safety guard (dangerous pattern detected)"
		}
	}

	// On AST parse success (Unix), enforce eval invocations and shell pipe sinks
	// structurally so prose (echo "eval ...") stays allowed while real eval and
	// pipe-to-shell commands stay blocked even for write/send-keys or allow mode.
	if len(t.denyPatterns) > 0 && maskedParseOK && maskedProg != nil && runtime.GOOS != "windows" {
		if astHasEvalOrShellSink(maskedProg) {
			return "Command blocked by safety guard (dangerous pattern detected)"
		}
	}

	// Opaque fallback patterns only run when AST parsing failed or on Windows
	// (when deny patterns are enabled).
	if len(t.denyPatterns) > 0 && (!parseOK || runtime.GOOS == "windows") {
		for _, pattern := range opaqueFallbackPatterns {
			if pattern.MatchString(maskedLower) {
				return "Command blocked by safety guard (dangerous pattern detected)"
			}
		}
	}

	if len(t.allowPatterns) > 0 {
		if !t.commandMatchesAllowPattern(lower) {
			return "Command blocked by safety guard (not in allowlist)"
		}
	}

	if t.restrictToWorkspace {
		// Block path traversal patterns including .../.../ variants
		if regexp.MustCompile(`\.\.(?:[\\/]\.\.)*[\\/]`).MatchString(cmd) {
			return "Command blocked by safety guard (path traversal detected)"
		}

		cwdPath, err := filepath.Abs(cwd)
		if err != nil {
			return ""
		}
		if resolvedCwd, err := filepath.EvalSymlinks(cwdPath); err == nil {
			cwdPath = resolvedCwd
		}

		// Validate path containment against the workspace root (t.workingDir)
		// rather than the persistent cwd subdirectory, while still resolving
		// relative paths against cwdPath.
		workspaceRoot := cwdPath
		if t.workingDir != "" {
			if absWS, wsErr := filepath.Abs(t.workingDir); wsErr == nil {
				if resolvedWS, symErr := filepath.EvalSymlinks(absWS); symErr == nil {
					workspaceRoot = resolvedWS
				} else {
					workspaceRoot = absWS
				}
			}
		}

		// Web URL schemes whose path components (starting with //) should be exempt
		// from workspace sandbox checks. file: is intentionally excluded so that
		// file:// URIs are still validated against the workspace boundary.
		webSchemes := []string{"http:", "https:", "ftp:", "ftps:", "sftp:", "ssh:", "git:"}

		// On Windows, expand ~ and PowerShell/CMD environment variables before regex path checking.
		if runtime.GOOS == "windows" {
			home, _ := os.UserHomeDir()
			cmd = expandWindowsPaths(cmd, home)
			maskedCmd = expandWindowsPaths(maskedCmd, home)
		}

		if runtime.GOOS != "windows" && maskedParseOK && maskedProg != nil {
			candidates := extractASTPathCandidatesFromAST(maskedCmd, maskedProg, 0)
			for _, cand := range candidates {
				if isWebURLWord(cand.rawPath, webSchemes) || isSchemelessDomainPath(cand.rawPath, cwd) {
					continue
				}
				if msg := checkWorkspacePathCandidate(
					cand.rawPath,
					cwdPath,
					workspaceRoot,
					cand.isRedirect,
					t.allowedPathPatterns,
				); msg != "" {
					return msg
				}
			}
			return ""
		}

		matchIndices := absolutePathPattern.FindAllStringIndex(maskedCmd, -1)

		for _, loc := range matchIndices {
			raw := maskedCmd[loc[0]:loc[1]]

			// Skip URL path components that look like they're from web URLs.
			if strings.HasPrefix(raw, "//") && loc[0] > 0 {
				before := maskedCmd[:loc[0]]
				isWebURL := false

				for _, scheme := range webSchemes {
					if strings.HasSuffix(before, scheme) {
						isWebURL = true
						break
					}
				}

				if isWebURL {
					continue
				}
			}

			// Skip scheme-less URL paths like "wttr.in/Beijing".
			if loc[0] > 0 && raw[0] == '/' {
				j := loc[0] - 1
				for j >= 0 && !isShellTokenBoundary(maskedCmd[j]) {
					j--
				}
				token := maskedCmd[j+1 : loc[0]]
				if looksLikeDomain(token) && !localPathExists(cwd, token) {
					continue
				}
			}

			rawPath := strings.TrimRight(commandPathTextFromMatch(maskedCmd, loc[0], loc[1]), ";,)]}|&<>")
			if rawPath == "" {
				continue
			}
			if msg := checkWorkspacePathCandidate(
				rawPath,
				cwdPath,
				workspaceRoot,
				isPrecededByRedirect(maskedCmd, loc[0]),
				t.allowedPathPatterns,
			); msg != "" {
				return msg
			}
		}
	}

	return ""
}

func isWebURLWord(word string, webSchemes []string) bool {
	for _, scheme := range webSchemes {
		if strings.HasPrefix(word, scheme+"//") {
			return true
		}
	}
	return false
}

func isSchemelessDomainPath(word, cwd string) bool {
	slashIdx := strings.IndexByte(word, '/')
	if slashIdx <= 0 {
		return false
	}
	host := word[:slashIdx]
	return looksLikeDomain(host) && !localPathExists(cwd, host)
}

func checkWorkspacePathCandidate(
	rawPath string,
	cwdPath string,
	workspaceRoot string,
	isRedirect bool,
	allowedPathPatterns []*regexp.Regexp,
) string {
	rawPath = strings.TrimRight(rawPath, ";,)]}|&<>")
	if rawPath == "" {
		return ""
	}
	if strings.HasPrefix(rawPath, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			rawPath = filepath.Join(home, rawPath[2:])
		}
	}
	p, err := commandPathAbs(rawPath, cwdPath)
	if err != nil {
		return ""
	}

	if runtime.GOOS == "windows" {
		p = strings.TrimPrefix(p, `\\?\`)
		if idx := strings.Index(p, ":"); idx > 1 {
			p = p[:idx]
		}
	}

	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		p = resolved
	}

	if IsSecretPath(p) {
		return fmt.Sprintf("Command blocked by safety guard (protected secret path: %s)", p)
	}
	if safePaths[p] || isAllowedPath(p, allowedPathPatterns) {
		return ""
	}

	rel, err := filepath.Rel(workspaceRoot, p)
	if err != nil {
		return ""
	}
	if strings.HasPrefix(rel, "..") {
		if isNonLocalPathLiteralAST(rawPath, p, isRedirect) {
			return ""
		}
		return fmt.Sprintf(
			"Command blocked by safety guard (path outside working dir: %s; cwd is already %s)",
			p,
			cwdPath,
		)
	}
	return ""
}

// isNonLocalPathLiteralAST returns true for slash-prefixed literals that clearly
// represent printf URL templates (e.g. "/tabs/%s/evaluate"), regex character
// classes (e.g. "/[0-9]*"), or nonexistent single-segment root literals
// (e.g. "/evaluate") that are not redirection targets.
func isNonLocalPathLiteralAST(rawPath, absPath string, isRedirect bool) bool {
	if !strings.HasPrefix(rawPath, "/") {
		return false
	}
	if _, err := os.Lstat(absPath); err == nil {
		return false
	}
	if strings.ContainsAny(rawPath, "[]") ||
		strings.Contains(rawPath, "%s") ||
		strings.Contains(rawPath, "%d") ||
		strings.Contains(rawPath, "%v") ||
		strings.Contains(rawPath, "%q") {
		return true
	}
	if filepath.Dir(absPath) == "/" && absPath != "/" && !isRedirect {
		return true
	}
	return false
}

func isPrecededByRedirect(cmd string, start int) bool {
	j := start - 1
	for j >= 0 && (cmd[j] == ' ' || cmd[j] == '\t' || cmd[j] == '"' || cmd[j] == '\'') {
		j--
	}
	return j >= 0 && (cmd[j] == '>' || cmd[j] == '<')
}

func commandPathAbs(pathText, cwdPath string) (string, error) {
	if filepath.IsAbs(pathText) {
		return filepath.Abs(pathText)
	}
	return filepath.Abs(filepath.Join(cwdPath, pathText))
}

func commandPathTextFromMatch(cmd string, start, end int) string {
	raw := cmd[start:end]
	if !strings.HasPrefix(raw, "/") || isUnixAbsolutePathMatchStart(cmd, start) {
		return raw
	}

	tokenStart, tokenEnd := shellTokenBounds(cmd, start)
	prefix := cmd[tokenStart:start]
	// For --flag=rel/path, validate the value. For ambiguous attached option
	// forms like -isystem/path, keep the slash-starting path conservative.
	if eq := strings.IndexByte(prefix, '='); eq >= 0 {
		return cmd[tokenStart+eq+1 : tokenEnd]
	}
	if strings.HasPrefix(prefix, "-") {
		return raw
	}
	return cmd[tokenStart:tokenEnd]
}

func shellTokenBounds(cmd string, idx int) (int, int) {
	start := idx
	for start > 0 && !isShellTokenBoundary(cmd[start-1]) {
		start--
	}
	end := idx
	for end < len(cmd) && !isShellTokenBoundary(cmd[end]) {
		end++
	}
	return start, end
}

// isUnixAbsolutePathMatchStart returns true when a regex match beginning with
// "/" is actually an absolute path token, not the separator inside a relative
// path such as "skills/foo.py".
func isUnixAbsolutePathMatchStart(cmd string, idx int) bool {
	if idx <= 0 {
		return true
	}

	prev := cmd[idx-1]
	if isShellTokenBoundary(prev) || prev == '=' || prev == ',' || prev == '(' || prev == '[' || prev == '{' {
		return true
	}

	j := idx - 1
	for j >= 0 && !isShellTokenBoundary(cmd[j]) {
		j--
	}
	prefix := cmd[j+1 : idx]

	return strings.HasPrefix(prefix, "-") && !strings.Contains(prefix, "=")
}

// isShellTokenBoundary returns true when b is a byte that separates
// tokens in a shell command (space, tab, colon, semicolon, pipe, etc.).
func isShellTokenBoundary(b byte) bool {
	switch b {
	case ' ', '\t', ':', ';', '|', '&', '<', '>', '\'', '"', '`', '\n', '\r':
		return true
	}
	return false
}

// looksLikeDomain returns true when s looks like a DNS domain name:
// it contains at least one dot, starts with an alphanumeric character,
// and does not end with a common file extension.
func looksLikeDomain(s string) bool {
	if len(s) < 3 || !strings.ContainsRune(s, '.') {
		return false
	}
	first := s[0]
	if !((first >= 'a' && first <= 'z') || (first >= 'A' && first <= 'Z') || (first >= '0' && first <= '9')) {
		return false
	}
	// Exclude tokens ending with common file/programming extensions,
	// e.g. "script.py", "main.go", "app.exe".
	if idx := strings.LastIndexByte(s, '.'); idx >= 0 {
		ext := strings.ToLower(s[idx+1:])
		if commonFileExtension(ext) {
			return false
		}
	}
	return true
}

// commonFileExtension returns true when ext is a file extension that
// strongly indicates a local file rather than a domain TLD.
func commonFileExtension(ext string) bool {
	switch ext {
	case "py", "js", "ts", "tsx", "jsx", "go", "rs", "rb", "php",
		"java", "c", "cpp", "h", "hpp", "cs", "swift", "kt", "scala",
		"sh", "bash", "zsh", "fish", "ps1", "bat", "cmd",
		"txt", "md", "rst", "log", "json", "yaml", "yml", "toml",
		"xml", "html", "css", "scss", "ini", "cfg", "conf", "env",
		"exe", "dll", "so", "dylib", "lib", "a", "o", "obj",
		"zip", "tar", "gz", "bz2", "xz", "7z", "rar",
		"png", "jpg", "jpeg", "gif", "svg", "ico", "bmp", "webp",
		"mp3", "mp4", "wav", "avi", "mov", "mkv", "flac",
		"pdf", "doc", "docx", "xls", "xlsx", "ppt", "pptx",
		"pub", "pem", "key", "crt", "cer", "p12", "pfx",
		"bak", "tmp", "swp", "lock",
		"ttf", "otf", "woff", "woff2", "eot",
		"deb", "rpm", "apk", "msi", "dmg",
		"sql", "sqlite", "db":
		return true
	}
	return false
}

// localPathExists returns true when the given token resolves to an
// existing filesystem entry relative to cwd.
func localPathExists(cwd, token string) bool {
	info, err := os.Lstat(filepath.Join(cwd, token))
	return err == nil && info != nil
}

func (t *ExecTool) SetTimeout(timeout time.Duration) {
	t.timeout = timeout
}

func (t *ExecTool) SetRestrictToWorkspace(restrict bool) {
	t.restrictToWorkspace = restrict
}

func (t *ExecTool) SetAllowPatterns(patterns []string) error {
	t.allowPatterns = make([]*regexp.Regexp, 0, len(patterns))
	for _, p := range patterns {
		re, err := regexp.Compile(p)
		if err != nil {
			return fmt.Errorf("invalid allow pattern %q: %w", p, err)
		}
		t.allowPatterns = append(t.allowPatterns, re)
	}
	return nil
}
