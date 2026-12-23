package telegram

import (
	"strings"
	"testing"

	"github.com/sipeed/picoclaw/pkg/channels"
	"github.com/sipeed/picoclaw/pkg/tools"
)

var _ channels.ApprovalCapable = (*TelegramChannel)(nil)

func TestParseApprovalCallbackData(t *testing.T) {
	id, approved, ok := parseApprovalCallbackData("exec_ok:a1b2c3d4")
	if !ok || !approved || id != "a1b2c3d4" {
		t.Fatalf("exec_ok parsed = (%q, %v, %v), want (a1b2c3d4, true, true)", id, approved, ok)
	}

	id, approved, ok = parseApprovalCallbackData("exec_no:deadbeef")
	if !ok || approved || id != "deadbeef" {
		t.Fatalf("exec_no parsed = (%q, %v, %v), want (deadbeef, false, true)", id, approved, ok)
	}

	if _, _, ok := parseApprovalCallbackData("other:12345678"); ok {
		t.Fatal("expected unknown prefix to return ok=false")
	}
}

func TestFormatApprovalMessage_RedactsAndTruncates(t *testing.T) {
	req := tools.ExecApprovalRequest{
		Command: "curl -H 'Authorization: Bearer sk-1234567890abcdef123456' " + strings.Repeat("x", 700),
		Risk:    "high_risk",
		Reason:  "pipe to shell",
	}
	msg := formatApprovalMessage(req)
	if strings.Contains(msg, "sk-1234567890abcdef123456") {
		t.Fatalf("expected secret token to be redacted, got: %s", msg)
	}
	if !strings.Contains(msg, "[FILTERED]") {
		t.Fatalf("expected [FILTERED] marker in redacted message, got: %s", msg)
	}
	if !strings.Contains(msg, "high_risk") || !strings.Contains(msg, "pipe to shell") {
		t.Fatalf("expected risk and reason in message, got: %s", msg)
	}
}
