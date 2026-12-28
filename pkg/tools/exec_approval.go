package tools

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// ErrApprovalTimedOut is returned when an interactive exec approval expires.
var ErrApprovalTimedOut = errors.New("exec approval timed out")

// ApprovalDecision represents the user's decision on an approval prompt.
type ApprovalDecision uint8

const (
	DecisionDenied ApprovalDecision = iota
	DecisionApproved
	DecisionAlways
)

// ExecApprovalRequest describes an exec command requiring interactive user approval.
type ExecApprovalRequest struct {
	ID          string
	SessionKey  string
	ChatID      string
	SenderID    string
	Workspace   string
	Executable  string
	Command     string
	Risk        string
	Reason      string
	Timeout     time.Duration
	AlwaysScope string
	AlwaysTTL   time.Duration
}

// PendingApproval represents a registered approval request awaiting resolution.
type PendingApproval struct {
	ID        string
	Request   ExecApprovalRequest
	ExpiresAt time.Time
	decision  chan ApprovalDecision
}

// ApprovalRequester asks the active interactive channel for approval of req.
type ApprovalRequester func(ctx context.Context, req ExecApprovalRequest) (bool, error)

type ctxKeyExecApprovalRequester struct{}

// WithExecApprovalRequester attaches an interactive approval callback to ctx.
func WithExecApprovalRequester(ctx context.Context, fn ApprovalRequester) context.Context {
	if ctx == nil || fn == nil {
		return ctx
	}
	return context.WithValue(ctx, ctxKeyExecApprovalRequester{}, fn)
}

// ExecApprovalRequesterFromContext extracts the interactive approval callback, or nil.
func ExecApprovalRequesterFromContext(ctx context.Context) ApprovalRequester {
	if ctx == nil {
		return nil
	}
	fn, _ := ctx.Value(ctxKeyExecApprovalRequester{}).(ApprovalRequester)
	return fn
}

// ApprovalCoordinator tracks concurrent pending exec approval requests and
// in-memory TTL always-allow grants safely.
type ApprovalCoordinator struct {
	mu      sync.Mutex
	pending map[string]*PendingApproval
	grants  map[string]time.Time
}

// NewApprovalCoordinator creates an empty ApprovalCoordinator.
func NewApprovalCoordinator() *ApprovalCoordinator {
	return &ApprovalCoordinator{
		pending: make(map[string]*PendingApproval),
		grants:  make(map[string]time.Time),
	}
}

// DefaultApprovalCoordinator is the shared coordinator used by interactive channels.
var DefaultApprovalCoordinator = NewApprovalCoordinator()

func grantKey(sessionKey, executable, scope string) string {
	if scope == "session" {
		return "session:" + sessionKey
	}
	return "cmd:" + sessionKey + ":" + strings.ToLower(strings.TrimSpace(executable))
}

// GrantAlways records a temporary in-memory allow grant for RiskUnknown commands.
func (c *ApprovalCoordinator) GrantAlways(sessionKey, executable, scope string, ttl time.Duration) {
	if c == nil || sessionKey == "" || ttl <= 0 {
		return
	}
	if scope != "session" && strings.TrimSpace(executable) == "" {
		return
	}
	key := grantKey(sessionKey, executable, scope)
	c.mu.Lock()
	if c.grants == nil {
		c.grants = make(map[string]time.Time)
	}
	c.grants[key] = time.Now().Add(ttl)
	c.mu.Unlock()
}

// HasAlwaysGrant reports whether a non-expired grant covers (sessionKey, executable, scope).
func (c *ApprovalCoordinator) HasAlwaysGrant(sessionKey, executable, scope string) bool {
	if c == nil || sessionKey == "" {
		return false
	}
	key := grantKey(sessionKey, executable, scope)
	now := time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	exp, ok := c.grants[key]
	if !ok {
		return false
	}
	if now.After(exp) {
		delete(c.grants, key)
		return false
	}
	return true
}

// Register creates a pending approval with an opaque 8-hex ID.
func (c *ApprovalCoordinator) Register(req ExecApprovalRequest) *PendingApproval {
	var b [4]byte
	_, _ = rand.Read(b[:])
	id := hex.EncodeToString(b[:])
	timeout := req.Timeout
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	req.ID = id
	req.Timeout = timeout

	p := &PendingApproval{
		ID:        id,
		Request:   req,
		ExpiresAt: time.Now().Add(timeout),
		decision:  make(chan ApprovalDecision, 1),
	}

	c.mu.Lock()
	if c.pending == nil {
		c.pending = make(map[string]*PendingApproval)
	}
	c.pending[id] = p
	c.mu.Unlock()
	return p
}

// Resolve records a boolean approve/deny decision for id.
func (c *ApprovalCoordinator) Resolve(id, senderID string, approved bool) error {
	decision := DecisionDenied
	if approved {
		decision = DecisionApproved
	}
	return c.ResolveDecision(id, senderID, decision)
}

// ResolveDecision records a user decision for id, rejecting expired or mismatched senders.
// If decision is DecisionAlways and risk is "unknown", a TTL grant is recorded.
func (c *ApprovalCoordinator) ResolveDecision(id, senderID string, decision ApprovalDecision) error {
	c.mu.Lock()
	p, ok := c.pending[id]
	if !ok {
		c.mu.Unlock()
		return fmt.Errorf("approval request %q not found or expired", id)
	}
	if p.Request.SenderID != "" && senderID != p.Request.SenderID {
		c.mu.Unlock()
		return fmt.Errorf("only the originating sender may resolve approval %q", id)
	}
	if time.Now().After(p.ExpiresAt) {
		delete(c.pending, id)
		c.mu.Unlock()
		return ErrApprovalTimedOut
	}
	delete(c.pending, id)
	if decision == DecisionAlways && p.Request.Risk == RiskUnknown.String() && p.Request.AlwaysTTL > 0 {
		scope := p.Request.AlwaysScope
		if scope != "session" {
			scope = "command"
		}
		key := grantKey(p.Request.SessionKey, p.Request.Executable, scope)
		if c.grants == nil {
			c.grants = make(map[string]time.Time)
		}
		c.grants[key] = time.Now().Add(p.Request.AlwaysTTL)
	}
	c.mu.Unlock()

	select {
	case p.decision <- decision:
	default:
	}
	return nil
}

// Wait blocks until p is resolved, times out, or ctx is canceled.
func (c *ApprovalCoordinator) Wait(ctx context.Context, p *PendingApproval) (bool, error) {
	decision, err := c.WaitDecision(ctx, p)
	return decision == DecisionApproved || decision == DecisionAlways, err
}

// WaitDecision blocks until p is resolved with an ApprovalDecision, times out, or ctx is canceled.
func (c *ApprovalCoordinator) WaitDecision(ctx context.Context, p *PendingApproval) (ApprovalDecision, error) {
	if p == nil {
		return DecisionDenied, fmt.Errorf("nil pending approval")
	}
	defer func() {
		c.mu.Lock()
		delete(c.pending, p.ID)
		c.mu.Unlock()
	}()

	remaining := time.Until(p.ExpiresAt)
	if remaining <= 0 {
		return DecisionDenied, ErrApprovalTimedOut
	}
	timer := time.NewTimer(remaining)
	defer timer.Stop()

	select {
	case decision := <-p.decision:
		return decision, nil
	case <-timer.C:
		return DecisionDenied, ErrApprovalTimedOut
	case <-ctx.Done():
		return DecisionDenied, ctx.Err()
	}
}
