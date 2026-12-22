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
	exactRepeatWarnThreshold = 3
	exactRepeatStopThreshold = 5
	safetyBlockStopThreshold = 4
	safetyBlockMarker        = "Command blocked by safety guard"
)

// toolLoopDetector tracks per-turn repeated tool calls and consecutive
// safety-guard blocks so the agent exits cleanly instead of burning through
// max_tool_iterations.
type toolLoopDetector struct {
	repeatCounts      map[string]int
	safetyBlockStreak int
	lastBlockedTool   string
}

func newToolLoopDetector() *toolLoopDetector {
	return &toolLoopDetector{
		repeatCounts: make(map[string]int),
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
	if d.repeatCounts == nil {
		d.repeatCounts = make(map[string]int)
	}

	if isError && strings.Contains(result, safetyBlockMarker) {
		if d.lastBlockedTool == toolName {
			d.safetyBlockStreak++
		} else {
			d.lastBlockedTool = toolName
			d.safetyBlockStreak = 1
		}
		if d.safetyBlockStreak >= safetyBlockStopThreshold {
			return loopActionStop, fmt.Sprintf(
				"Stopped turn: %q was blocked by the safety guard %d consecutive times. "+
					"Check the offending path/command against restrict_to_workspace, allow_read_paths, "+
					"allow_write_paths, or deny patterns before retrying.",
				toolName,
				d.safetyBlockStreak,
			)
		}
	} else if !isError {
		d.safetyBlockStreak = 0
		d.lastBlockedTool = ""
	}

	sig := toolCallSignature(toolName, args)
	d.repeatCounts[sig]++
	count := d.repeatCounts[sig]

	if count >= exactRepeatStopThreshold {
		return loopActionStop, fmt.Sprintf(
			"Stopped turn due to tool loop: %q was called %d times with identical arguments without completing.",
			toolName,
			count,
		)
	}
	if count >= exactRepeatWarnThreshold {
		return loopActionWarn, fmt.Sprintf(
			"[Loop warning] %q has been called %d times with identical arguments (repeated). "+
				"Change your approach or summarize the blocker instead of retrying the same call.",
			toolName,
			count,
		)
	}
	return loopActionNone, ""
}
