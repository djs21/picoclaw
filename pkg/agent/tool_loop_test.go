package agent

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
)

func TestToolLoopDetector_DiverseCallsDoNotTrip(t *testing.T) {
	d := newToolLoopDetector()
	for i := 0; i < 10; i++ {
		action, msg := d.Record("exec", map[string]any{"command": "echo " + string(rune('a'+i))}, false, "ok")
		assert.Equal(t, loopActionNone, action)
		assert.Empty(t, msg)
	}
}

func TestToolLoopDetector_ExactRepeatWarnThenStop(t *testing.T) {
	d := newToolLoopDetector()
	args := map[string]any{"command": "ls"}

	action, _ := d.Record("exec", args, false, "file1")
	assert.Equal(t, loopActionNone, action)
	action, _ = d.Record("exec", args, false, "file1")
	assert.Equal(t, loopActionNone, action)

	// 3rd identical call warns
	action, msg := d.Record("exec", args, false, "file1")
	assert.Equal(t, loopActionWarn, action)
	assert.Contains(t, msg, "repeated")

	// 4th still warns
	action, _ = d.Record("exec", args, false, "file1")
	assert.Equal(t, loopActionWarn, action)

	// 5th hard stops
	action, msg = d.Record("exec", args, false, "file1")
	assert.Equal(t, loopActionStop, action)
	assert.Contains(t, msg, "loop")
}

func TestToolLoopDetector_SafetyBlockStreakStopsAndResetsOnSuccess(t *testing.T) {
	d := newToolLoopDetector()
	blockedMsg := "Command blocked by safety guard (path outside working dir: /foo)"

	for i := 1; i <= 2; i++ {
		action, _ := d.Record("exec", map[string]any{"command": "cmd-" + string(rune('0'+i))}, true, blockedMsg)
		assert.Equal(t, loopActionNone, action)
	}

	// Success resets the consecutive streak
	action, _ := d.Record("read_file", map[string]any{"path": "a.txt"}, false, "content")
	assert.Equal(t, loopActionNone, action)

	for i := 1; i <= 3; i++ {
		action, _ := d.Record("exec", map[string]any{"command": "retry-" + string(rune('0'+i))}, true, blockedMsg)
		assert.Equal(t, loopActionNone, action)
	}

	// 4th consecutive safety block stops
	action, msg := d.Record("exec", map[string]any{"command": "retry-4"}, true, blockedMsg)
	assert.Equal(t, loopActionStop, action)
	assert.Contains(t, msg, "safety guard")
	assert.Contains(t, msg, "restrict_to_workspace")
}

func TestToolLoopDetector_SlidingWindowDenialsAndExpiry(t *testing.T) {
	// 6 denials interleaved with successful calls within 16-call window must stop.
	d := newToolLoopDetector()
	for i := 1; i <= 5; i++ {
		action, _ := d.Record("exec", map[string]any{"command": "denied-" + string(rune('a'+i))}, true, "exec approval denied by user")
		assert.NotEqual(t, loopActionStop, action)
		action, _ = d.Record("read_file", map[string]any{"path": "ok-" + string(rune('a'+i))}, false, "ok")
		assert.Equal(t, loopActionNone, action)
	}
	action, msg := d.Record("exec", map[string]any{"command": "denied-final"}, true, "exec approval timed out")
	assert.Equal(t, loopActionStop, action)
	assert.Contains(t, msg, "denied")

	// Calls aged out past the 16-call sliding window must NOT accumulate.
	d2 := newToolLoopDetector()
	args := map[string]any{"command": "old-cmd"}
	_, _ = d2.Record("exec", args, false, "ok")
	_, _ = d2.Record("exec", args, false, "ok")
	for i := 0; i < 16; i++ {
		action, _ := d2.Record("read_file", map[string]any{"path": "filler-" + string(rune('a'+i))}, false, "ok")
		assert.Equal(t, loopActionNone, action)
	}
	action, _ = d2.Record("exec", args, false, "ok")
	assert.Equal(t, loopActionNone, action)
}

func TestToolLoopDetector_DeniedStopIncludesReasonAndUnblockHint(t *testing.T) {
	d := newToolLoopDetector()
	reason := "Command blocked by safety guard (path outside working dir: /etc/hosts)"
	var stopMsg string
	for i := 1; i <= safetyBlockStopThreshold; i++ {
		action, msg := d.Record("exec", map[string]any{"command": "cat /etc/hosts", "i": i}, true, reason)
		if i == safetyBlockStopThreshold {
			assert.Equal(t, loopActionStop, action)
			stopMsg = msg
		}
	}
	assert.Contains(t, stopMsg, "exec")
	assert.Contains(t, stopMsg, "/etc/hosts")
	assert.Contains(t, stopMsg, "To unblock:")
	assert.Contains(t, stopMsg, "custom_allow_patterns")

	// Window denial stop must also include tool name, last reason, and unblock hint.
	dWin := newToolLoopDetector()
	for i := 1; i < windowDenialStopThreshold; i++ {
		_, _ = dWin.Record("exec", map[string]any{"command": "sudo ls", "i": i}, true, "exec approval denied by user")
		_, _ = dWin.Record("read_file", map[string]any{"path": "ok.txt", "i": i}, false, "ok")
	}
	action, winMsg := dWin.Record("exec", map[string]any{"command": "sudo id"}, true, "exec approval timed out after 60s")
	assert.Equal(t, loopActionStop, action)
	assert.Contains(t, winMsg, "exec")
	assert.Contains(t, winMsg, "timed out after 60s")
	assert.Contains(t, winMsg, "To unblock:")
}

func TestToolLoopDetector_ApprovalInPathUsesSafetyHintAndUTF8Truncation(t *testing.T) {
	// A safety-guard rejection whose path happens to contain "approval" must emit
	// the safety-guard hint (including "deny patterns"), not the approval-only hint.
	d := newToolLoopDetector()
	reason := "Command blocked by safety guard (path outside working dir: /tmp/approval_notes.txt)"
	var stopMsg string
	for i := 1; i <= safetyBlockStopThreshold; i++ {
		_, msg := d.Record("exec", map[string]any{"command": "cat /tmp/approval_notes.txt", "i": i}, true, reason)
		stopMsg = msg
	}
	assert.Contains(t, stopMsg, "restrict_to_workspace")
	assert.Contains(t, stopMsg, "allow_read_paths")
	assert.Contains(t, stopMsg, "allow_write_paths")
	assert.Contains(t, stopMsg, "deny patterns")
	assert.NotContains(t, stopMsg, "approve the prompt interactively")

	// Long multi-byte UTF-8 reason must truncate cleanly on rune boundaries.
	dUTF8 := newToolLoopDetector()
	longReason := "Command blocked by safety guard (" + strings.Repeat("é", 300) + ")"
	var utf8Msg string
	for i := 1; i <= safetyBlockStopThreshold; i++ {
		_, msg := dUTF8.Record("exec", map[string]any{"i": i}, true, longReason)
		utf8Msg = msg
	}
	assert.True(t, utf8.ValidString(utf8Msg), "stop message must remain valid UTF-8")
	assert.Contains(t, utf8Msg, "...")
}
