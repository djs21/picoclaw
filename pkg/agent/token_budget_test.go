package agent

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTokenBudgetTracker_DisabledDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "token_budget.json")
	tracker := NewTokenBudgetTracker(path, 0, 0)
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.Local)

	tracker.Record("sess-1", "telegram:alice", 999999, now)
	assert.Empty(t, tracker.Check("sess-1", "telegram:alice", now))
}

func TestTokenBudgetTracker_SessionAndSenderBudgetsPersistAndReset(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "token_budget.json")
	day1 := time.Date(2026, 12, 21, 12, 0, 0, 0, time.Local)

	tracker := NewTokenBudgetTracker(path, 100, 150)
	tracker.Record("sess-1", "telegram:alice", 100, day1)

	// Session limit reached
	msg := tracker.Check("sess-1", "telegram:alice", day1)
	require.NotEmpty(t, msg)
	assert.Contains(t, msg, "session")

	// Reload from disk preserves usage
	reloaded := NewTokenBudgetTracker(path, 100, 150)
	assert.NotEmpty(t, reloaded.Check("sess-1", "telegram:alice", day1))

	// New session for same sender accumulates toward sender budget
	assert.Empty(t, reloaded.Check("sess-2", "telegram:alice", day1))
	reloaded.Record("sess-2", "telegram:alice", 50, day1)
	senderMsg := reloaded.Check("sess-2", "telegram:alice", day1)
	require.NotEmpty(t, senderMsg)
	assert.Contains(t, senderMsg, "sender")

	// Next local day resets counters automatically
	day2 := time.Date(2026, 12, 22, 0, 0, 1, 0, time.Local)
	assert.Empty(t, reloaded.Check("sess-1", "telegram:alice", day2))
}
