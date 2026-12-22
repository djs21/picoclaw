package agent

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/sipeed/picoclaw/pkg/config"
	"github.com/sipeed/picoclaw/pkg/usage"
)

const tokenBudgetDayFormat = "2006-01-02"

type tokenBudgetState struct {
	Day      string         `json:"day"`
	Sessions map[string]int `json:"sessions,omitempty"`
	Senders  map[string]int `json:"senders,omitempty"`
}

// TokenBudgetTracker persists daily provider-reported token usage per session
// and per sender (scoped across a channel). Counters reset at local midnight.
type TokenBudgetTracker struct {
	path          string
	sessionBudget int
	senderBudget  int
	mu            sync.Mutex
	state         tokenBudgetState
}

// NewTokenBudgetTracker creates a tracker backed by path. Zero or negative
// budgets disable the corresponding check.
func NewTokenBudgetTracker(path string, sessionBudget, senderBudget int) *TokenBudgetTracker {
	t := &TokenBudgetTracker{
		path:          path,
		sessionBudget: sessionBudget,
		senderBudget:  senderBudget,
		state: tokenBudgetState{
			Sessions: make(map[string]int),
			Senders:  make(map[string]int),
		},
	}
	t.load()
	return t
}

func (t *TokenBudgetTracker) enabled() bool {
	return t != nil && (t.sessionBudget > 0 || t.senderBudget > 0)
}

func (t *TokenBudgetTracker) ensureDayLocked(now time.Time) {
	day := now.In(time.Local).Format(tokenBudgetDayFormat)
	if t.state.Day != day {
		t.state.Day = day
		t.state.Sessions = make(map[string]int)
		t.state.Senders = make(map[string]int)
	}
	if t.state.Sessions == nil {
		t.state.Sessions = make(map[string]int)
	}
	if t.state.Senders == nil {
		t.state.Senders = make(map[string]int)
	}
}

// Check returns a non-empty user-facing notice when sessionKey or senderKey
// has exhausted its daily token budget.
func (t *TokenBudgetTracker) Check(sessionKey, senderKey string, now time.Time) string {
	if !t.enabled() {
		return ""
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.ensureDayLocked(now)

	if t.sessionBudget > 0 && sessionKey != "" && t.state.Sessions[sessionKey] >= t.sessionBudget {
		return fmt.Sprintf(
			"Daily session token budget reached (%d/%d tokens). Please try again tomorrow.",
			t.state.Sessions[sessionKey], t.sessionBudget,
		)
	}
	if t.senderBudget > 0 && senderKey != "" && t.state.Senders[senderKey] >= t.senderBudget {
		return fmt.Sprintf(
			"Daily sender token budget reached (%d/%d tokens). Please try again tomorrow.",
			t.state.Senders[senderKey], t.senderBudget,
		)
	}
	return ""
}

// Record adds tokens to sessionKey and senderKey for the current local day and
// persists state to disk.
func (t *TokenBudgetTracker) Record(sessionKey, senderKey string, tokens int, now time.Time) {
	if !t.enabled() || tokens <= 0 {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.ensureDayLocked(now)

	if sessionKey != "" {
		t.state.Sessions[sessionKey] += tokens
	}
	if senderKey != "" {
		t.state.Senders[senderKey] += tokens
	}
	t.saveLocked()
}

func (t *TokenBudgetTracker) load() {
	if t.path == "" {
		return
	}
	data, err := os.ReadFile(t.path)
	if err != nil {
		return
	}
	var st tokenBudgetState
	if err := json.Unmarshal(data, &st); err != nil {
		return
	}
	if st.Sessions == nil {
		st.Sessions = make(map[string]int)
	}
	if st.Senders == nil {
		st.Senders = make(map[string]int)
	}
	t.state = st
}

func (t *TokenBudgetTracker) saveLocked() {
	if t.path == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(t.path), 0o755); err != nil {
		return
	}
	data, err := json.MarshalIndent(t.state, "", "  ")
	if err != nil {
		return
	}
	tmp := t.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, t.path)
}

func budgetSenderKey(channel, senderID string) string {
	ch := strings.TrimSpace(channel)
	sid := strings.TrimSpace(senderID)
	if sid == "" {
		return ""
	}
	if ch == "" {
		return sid
	}
	return ch + ":" + sid
}

func (al *AgentLoop) getTokenBudget() *TokenBudgetTracker {
	if al == nil || al.cfg == nil {
		return nil
	}
	sessLimit := al.cfg.Agents.Defaults.DailySessionTokenBudget
	senderLimit := al.cfg.Agents.Defaults.DailySenderTokenBudget
	if sessLimit <= 0 && senderLimit <= 0 {
		return nil
	}
	al.tokenBudgetMu.Lock()
	defer al.tokenBudgetMu.Unlock()
	if al.tokenBudget == nil {
		statePath := filepath.Join(config.GetHome(), "state", "token_budget.json")
		al.tokenBudget = NewTokenBudgetTracker(statePath, sessLimit, senderLimit)
	}
	return al.tokenBudget
}

func (al *AgentLoop) checkTokenBudget(sessionKey, senderKey string) string {
	tracker := al.getTokenBudget()
	if tracker == nil {
		return ""
	}
	return tracker.Check(sessionKey, senderKey, time.Now())
}

func (al *AgentLoop) recordTokenBudget(sessionKey, senderKey string, tokens int) {
	tracker := al.getTokenBudget()
	if tracker == nil {
		return
	}
	tracker.Record(sessionKey, senderKey, tokens, time.Now())
}

func (al *AgentLoop) getUsageLedger() *usage.Ledger {
	if al == nil {
		return nil
	}
	al.usageLedgerMu.Lock()
	defer al.usageLedgerMu.Unlock()
	if al.usageLedger == nil {
		al.usageLedger = usage.NewLedger(usage.DefaultLedgerPath(config.GetHome()))
	}
	return al.usageLedger
}

func (al *AgentLoop) recordUsage(rec usage.Record) {
	ledger := al.getUsageLedger()
	if ledger == nil {
		return
	}
	_ = ledger.Append(rec)
}
