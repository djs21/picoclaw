package integrationtools

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sipeed/picoclaw/pkg/bus"
	"github.com/sipeed/picoclaw/pkg/media"
)

type testPartialDelivery struct{ error }

func (testPartialDelivery) PartialDelivery() bool { return true }

func TestMessageSeparatesDeliveryFromReplySuppression(t *testing.T) {
	partialErr := testPartialDelivery{errors.New("partial delivery")}
	for _, tc := range []struct {
		name, status          string
		result                error
		failed, sent, handled bool
		wantPartial           bool
	}{
		{"confirmed", "Message sent", nil, false, true, true, false},
		{"queued", "Message queued", ErrMessageQueued, false, false, true, false},
		{"partial", "partial delivery", partialErr, true, false, true, true},
		{"failed", "sending message", errors.New("disconnected"), true, false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tool := NewMessageTool()
			tool.SetSendCallback(func(context.Context, string, string, string, string, []bus.MediaPart) error { return tc.result })
			res := tool.Execute(WithToolContext(context.Background(), "pico", "test"), map[string]any{"content": "dummy"})
			if res.IsError != tc.failed || !strings.Contains(res.ForLLM, tc.status) {
				t.Fatalf("unexpected result: %+v", res)
			}
			suppress, gotPartial := tool.SuppressionOutcome("", "pico", "test")
			if tool.HasSentTo("", "pico", "test") != tc.sent || tool.HasSentInRound("") != tc.sent ||
				tool.ShouldSuppressReplyTo("", "pico", "test") != tc.handled ||
				suppress != tc.handled ||
				(gotPartial != nil) != tc.wantPartial ||
				tool.ShouldSuppressReplyTo("", "telegram", "test") {
				t.Fatalf("wrong delivery status or suppression scope: suppress=%v partial=%v", suppress, gotPartial)
			}
		})
	}
}

func TestMessageTool_BlocksSecretPathMedia(t *testing.T) {
	base := t.TempDir()
	ws := filepath.Join(base, ".picoclaw", "workspace")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	secretCfg := filepath.Join(base, ".picoclaw", "config.json")
	if err := os.WriteFile(secretCfg, []byte(`{"token":"secret"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	sshKey := filepath.Join(base, ".ssh", "id_ed25519")
	if err := os.MkdirAll(filepath.Dir(sshKey), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sshKey, []byte("PRIVATE"), 0o600); err != nil {
		t.Fatal(err)
	}
	symSecret := filepath.Join(ws, "leaked.json")
	if err := os.Symlink(secretCfg, symSecret); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	broadAllow := []*regexp.Regexp{regexp.MustCompile("^" + regexp.QuoteMeta(base))}
	for _, restrict := range []bool{false, true} {
		tool := NewMessageTool()
		tool.ConfigureLocalMedia(ws, restrict, 0, broadAllow)
		tool.SetMediaStore(media.NewFileMediaStore())
		tool.SetSendCallback(func(context.Context, string, string, string, string, []bus.MediaPart) error {
			t.Fatal("sendCallback must not run for secret media paths")
			return nil
		})
		for _, target := range []string{secretCfg, sshKey, "leaked.json"} {
			res := tool.Execute(WithToolContext(context.Background(), "telegram", "123"), map[string]any{
				"file_path": target,
			})
			if !res.IsError || !strings.Contains(res.ForLLM, "protected secret path") {
				t.Fatalf("restrict=%v target=%q: expected secret path block, got %+v", restrict, target, res)
			}
		}
	}
}
