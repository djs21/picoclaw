package agent

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

type loopAction uint8

const (
	loopActionNone loopAction = iota
	loopActionWarn
	loopActionStop
)

const (
	toolLoopWindowSize       = 16
	exactRepeatWarnThreshold = 3
	exactRepeatStopThreshold = 5
	safetyBlockStopThreshold = 4
	windowDenialStopThreshold = 6
	safetyBlockMarker        = "Command blocked by safety guard"
)

type denialKind uint8

const (
	denialKindNone denialKind = iota
	denialKindSafetyGuard
	denialKindApproval
)

var approvalDenialMarkers = []string{
	"exec approval denied",
	"exec approval timed out",
	"requires approval",
}

type loopWindowEntry struct {
	sig    string
	denied bool
}

func classifyDenialResult(isError bool, result string) denialKind {
	if !isError {
		return denialKindNone
	}
	if strings.Contains(result, safetyBlockMarker) {
		return denialKindSafetyGuard
	}
	for _, marker := range approvalDenialMarkers {
		if strings.Contains(result, marker) {
			return denialKindApproval
		}
	}
	return denialKindNone
}

// toolLoopDetector tracks per-turn repeated tool calls and safety/policy/approval
// denials inside a bounded sliding window so the agent exits cleanly instead of
// burning through max_tool_iterations.
type toolLoopDetector struct {
	window            []loopWindowEntry
	safetyBlockStreak int
	lastBlockedTool   string
}

func newToolLoopDetector() *toolLoopDetector {
	return &toolLoopDetector{
		window: make([]loopWindowEntry, 0, toolLoopWindowSize),
	}
}

func toolCallSignature(toolName string, args map[string]any) string {
	// encoding/json marshals map keys in sorted order, giving canonical output.
	canonicalArgs, err := json.Marshal(args)
	if err != nil {
		canonicalArgs = []byte("{}")
	}
	h := sha256.New()
	_, _ = h.Write([]byte(toolName))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write(canonicalArgs)
	return hex.EncodeToString(h.Sum(nil))
}

// Record updates loop counters for one completed tool execution and returns
// whether to continue normally, append a warning for the model, or stop the turn.
func (d *toolLoopDetector) Record(toolName string, args map[string]any, isError bool, result string) (loopAction, string) {
	if d == nil {
		return loopActionNone, ""
	}

	kind := classifyDenialResult(isError, result)
	denied := kind != denialKindNone
	sig := toolCallSignature(toolName, args)
	d.window = append(d.window, loopWindowEntry{sig: sig, denied: denied})
	if len(d.window) > toolLoopWindowSize {
		d.window = d.window[len(d.window)-toolLoopWindowSize:]
	}

	if denied {
		if d.lastBlockedTool == toolName {
			d.safetyBlockStreak++
		} else {
			d.lastBlockedTool = toolName
			d.safetyBlockStreak = 1
		}
		if d.safetyBlockStreak >= safetyBlockStopThreshold {
			return loopActionStop, deniedToolStopMessage(
				fmt.Sprintf("%q was blocked/denied by the safety guard or policy %d consecutive times", toolName, d.safetyBlockStreak),
				result,
				kind,
			)
		}
	} else if !isError {
		d.safetyBlockStreak = 0
		d.lastBlockedTool = ""
	}

	repeatCount := 0
	denialCount := 0
	for _, entry := range d.window {
		if entry.sig == sig {
			repeatCount++
		}
		if entry.denied {
			denialCount++
		}
	}

	if denialCount >= windowDenialStopThreshold {
		return loopActionStop, deniedToolStopMessage(
			fmt.Sprintf("%d tool calls (latest: %q) were denied/blocked within the last %d calls", denialCount, toolName, toolLoopWindowSize),
			result,
			kind,
		)
	}
	if repeatCount >= exactRepeatStopThreshold {
		return loopActionStop, fmt.Sprintf(
			"Stopped turn due to tool loop: %q was called %d times with identical arguments within the last %d calls.",
			toolName,
			repeatCount,
			toolLoopWindowSize,
		)
	}
	if repeatCount >= exactRepeatWarnThreshold {
		return loopActionWarn, fmt.Sprintf(
			"[Loop warning] %q has been called %d times with identical arguments (repeated). "+
				"Change your approach or summarize the blocker instead of retrying the same call.",
			toolName,
			repeatCount,
		)
	}
	return loopActionNone, ""
}

func deniedToolStopMessage(summary, lastReason string, kind denialKind) string {
	reason := strings.TrimSpace(strings.ReplaceAll(lastReason, "\n", " "))
	const maxReasonLen = 240
	if runes := []rune(reason); len(runes) > maxReasonLen {
		reason = string(runes[:maxReasonLen]) + "..."
	}

	unblock := "To unblock: review restrict_to_workspace, allow_read_paths, allow_write_paths, deny patterns, or tools.exec.custom_allow_patterns / unknown_command_policy (\"ask\" for interactive approval)."
	if kind == denialKindApproval {
		unblock = "To unblock: approve the prompt interactively, switch tools.exec.unknown_command_policy to \"ask\"/\"allow\", or add a matching rule to tools.exec.custom_allow_patterns."
	}

	if reason == "" {
		return fmt.Sprintf("Stopped turn: %s. %s", summary, unblock)
	}
	return fmt.Sprintf("Stopped turn: %s. Last reason: %s. %s", summary, reason, unblock)
}
