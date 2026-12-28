package tools

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestApprovalCoordinator_ApproveAndSenderVerification(t *testing.T) {
	coord := NewApprovalCoordinator()
	req := ExecApprovalRequest{
		SessionKey: "sess-1",
		ChatID:     "-1001",
		SenderID:   "user-42",
		Command:    "my-unknown-cmd",
		Risk:       RiskUnknown.String(),
		Reason:     "unclassified command",
		Timeout:    2 * time.Second,
	}

	pending := coord.Register(req)
	if len(pending.ID) != 8 {
		t.Fatalf("pending ID len = %d (%q), want 8", len(pending.ID), pending.ID)
	}

	// Wrong sender must NOT resolve the request.
	if err := coord.Resolve(pending.ID, "user-99", true); err == nil {
		t.Fatal("expected sender mismatch error")
	}

	go func() {
		time.Sleep(20 * time.Millisecond)
		if err := coord.Resolve(pending.ID, "user-42", true); err != nil {
			t.Errorf("valid Resolve failed: %v", err)
		}
	}()

	approved, err := coord.Wait(context.Background(), pending)
	if err != nil {
		t.Fatalf("Wait error: %v", err)
	}
	if !approved {
		t.Fatal("expected approved=true")
	}
}

func TestApprovalCoordinator_DenyAndTimeoutAndCancel(t *testing.T) {
	coord := NewApprovalCoordinator()

	// Deny case.
	p1 := coord.Register(ExecApprovalRequest{SenderID: "u1", Timeout: time.Second})
	go func() { _ = coord.Resolve(p1.ID, "u1", false) }()
	approved, err := coord.Wait(context.Background(), p1)
	if err != nil || approved {
		t.Fatalf("deny: approved=%v err=%v, want false, nil", approved, err)
	}

	// Timeout case.
	p2 := coord.Register(ExecApprovalRequest{SenderID: "u1", Timeout: 30 * time.Millisecond})
	approved, err = coord.Wait(context.Background(), p2)
	if approved || !errors.Is(err, ErrApprovalTimedOut) {
		t.Fatalf("timeout: approved=%v err=%v, want false, ErrApprovalTimedOut", approved, err)
	}

	// Context cancel case.
	ctx, cancel := context.WithCancel(context.Background())
	p3 := coord.Register(ExecApprovalRequest{SenderID: "u1", Timeout: 2 * time.Second})
	go func() {
		time.Sleep(20 * time.Millisecond)
		cancel()
	}()
	approved, err = coord.Wait(ctx, p3)
	if approved || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: approved=%v err=%v, want false, context.Canceled", approved, err)
	}
}

func TestApprovalCoordinator_ParallelIsolation(t *testing.T) {
	coord := NewApprovalCoordinator()
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		wantApprove := i%2 == 0
		p := coord.Register(ExecApprovalRequest{SenderID: "u1", Timeout: 2 * time.Second})
		go func(id string, approve bool) {
			defer wg.Done()
			time.Sleep(15 * time.Millisecond)
			if err := coord.Resolve(id, "u1", approve); err != nil {
				t.Errorf("Resolve(%s) error: %v", id, err)
			}
		}(p.ID, wantApprove)
		got, err := coord.Wait(context.Background(), p)
		if err != nil {
			t.Fatalf("Wait(%s) error: %v", p.ID, err)
		}
		if got != wantApprove {
			t.Fatalf("Wait(%s) = %v, want %v", p.ID, got, wantApprove)
		}
	}
	wg.Wait()
}

func TestApprovalCoordinator_AlwaysGrantScopesAndExpiry(t *testing.T) {
	coord := NewApprovalCoordinator()

	// Command scope: only matches exact executable in the same session.
	coord.GrantAlways("sess-1", "sed", "command", 100*time.Millisecond)
	if !coord.HasAlwaysGrant("sess-1", "sed", "command") {
		t.Fatal("expected command-scoped grant for (sess-1, sed)")
	}
	if coord.HasAlwaysGrant("sess-1", "awk", "command") {
		t.Fatal("command-scoped grant must NOT match different executable")
	}
	if coord.HasAlwaysGrant("sess-2", "sed", "command") {
		t.Fatal("command-scoped grant must NOT leak across sessions")
	}

	// Session scope: matches any executable in the same session.
	coord.GrantAlways("sess-3", "sed", "session", 100*time.Millisecond)
	if !coord.HasAlwaysGrant("sess-3", "awk", "session") {
		t.Fatal("expected session-scoped grant to match other executable")
	}
	if coord.HasAlwaysGrant("sess-4", "awk", "session") {
		t.Fatal("session-scoped grant must NOT leak across sessions")
	}

	// Expiry clears both scopes.
	time.Sleep(130 * time.Millisecond)
	if coord.HasAlwaysGrant("sess-1", "sed", "command") {
		t.Fatal("expected command-scoped grant to expire")
	}
	if coord.HasAlwaysGrant("sess-3", "awk", "session") {
		t.Fatal("expected session-scoped grant to expire")
	}
}
