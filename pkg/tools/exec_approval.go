package tools

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"
)

// ErrApprovalTimedOut is returned when an interactive exec approval expires.
var ErrApprovalTimedOut = errors.New("exec approval timed out")

// ExecApprovalRequest describes an exec command requiring interactive user approval.
type ExecApprovalRequest struct {
	ID         string
	SessionKey string
	ChatID     string
	SenderID   string
	Command    string
	Risk       string
	Reason     string
	Timeout    time.Duration
}

// PendingApproval represents a registered approval request awaiting resolution.
type PendingApproval struct {
	ID        string
	Request   ExecApprovalRequest
	ExpiresAt time.Time
	decision  chan bool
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

// ApprovalCoordinator tracks concurrent pending exec approval requests safely.
type ApprovalCoordinator struct {
	mu      sync.Mutex
	pending map[string]*PendingApproval
}

// NewApprovalCoordinator creates an empty ApprovalCoordinator.
func NewApprovalCoordinator() *ApprovalCoordinator {
	return &ApprovalCoordinator{
		pending: make(map[string]*PendingApproval),
	}
}

// DefaultApprovalCoordinator is the shared coordinator used by interactive channels.
var DefaultApprovalCoordinator = NewApprovalCoordinator()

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
		decision:  make(chan bool, 1),
	}

	c.mu.Lock()
	if c.pending == nil {
		c.pending = make(map[string]*PendingApproval)
	}
	c.pending[id] = p
	c.mu.Unlock()
	return p
}

// Resolve records a user decision for id, rejecting expired or mismatched senders.
func (c *ApprovalCoordinator) Resolve(id, senderID string, approved bool) error {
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
	c.mu.Unlock()

	select {
	case p.decision <- approved:
	default:
	}
	return nil
}

// Wait blocks until p is resolved, times out, or ctx is canceled.
func (c *ApprovalCoordinator) Wait(ctx context.Context, p *PendingApproval) (bool, error) {
	if p == nil {
		return false, fmt.Errorf("nil pending approval")
	}
	defer func() {
		c.mu.Lock()
		delete(c.pending, p.ID)
		c.mu.Unlock()
	}()

	remaining := time.Until(p.ExpiresAt)
	if remaining <= 0 {
		return false, ErrApprovalTimedOut
	}
	timer := time.NewTimer(remaining)
	defer timer.Stop()

	select {
	case approved := <-p.decision:
		return approved, nil
	case <-timer.C:
		return false, ErrApprovalTimedOut
	case <-ctx.Done():
		return false, ctx.Err()
	}
}
