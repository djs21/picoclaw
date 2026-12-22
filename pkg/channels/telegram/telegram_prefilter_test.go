package telegram

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mymmrac/telego"
	ta "github.com/mymmrac/telego/telegoapi"

	"github.com/sipeed/picoclaw/pkg/bus"
	"github.com/sipeed/picoclaw/pkg/channels"
	"github.com/sipeed/picoclaw/pkg/config"
)

type countingFileCaller struct {
	username     string
	getFileCalls atomic.Int32
}

func (c *countingFileCaller) Call(_ context.Context, url string, _ *ta.RequestData) (*ta.Response, error) {
	if strings.HasSuffix(url, "/getMe") {
		result := `{"id":1,"is_bot":true,"first_name":"bot","username":"` + c.username + `"}`
		return &ta.Response{Ok: true, Result: []byte(result)}, nil
	}
	if strings.HasSuffix(url, "/getFile") {
		c.getFileCalls.Add(1)
		return &ta.Response{Ok: false, Error: &ta.Error{Description: "blocked in test"}}, nil
	}
	return &ta.Response{Ok: true, Result: []byte("true")}, nil
}

func newCountingGroupChannel(t *testing.T, botUsername string) (*TelegramChannel, *countingFileCaller) {
	t.Helper()
	caller := &countingFileCaller{username: botUsername}
	token := "123456:" + strings.Repeat("a", 35)
	bot, err := telego.NewBot(token,
		telego.WithAPICaller(caller),
		telego.WithDiscardLogger(),
	)
	if err != nil {
		t.Fatalf("NewBot error: %v", err)
	}
	messageBus := bus.NewMessageBus()
	ch := &TelegramChannel{
		BaseChannel: channels.NewBaseChannel("telegram", nil, messageBus, nil,
			channels.WithGroupTrigger(config.GroupTriggerConfig{MentionOnly: true}),
		),
		bot:     bot,
		chatIDs: make(map[string]int64),
		ctx:     context.Background(),
	}
	return ch, caller
}

func TestHandleMessages_GroupPrefilterSkipsAttachmentDownloads(t *testing.T) {
	ch, caller := newCountingGroupChannel(t, "testbot")

	ignored := &telego.Message{
		MessageID: 100,
		Caption:   "just chatting with a photo",
		Photo:     []telego.PhotoSize{{FileID: "photo-123", Width: 100, Height: 100}},
		Chat:      telego.Chat{ID: -1001, Type: "group"},
		From:      &telego.User{ID: 42, FirstName: "Alice"},
	}

	if err := ch.handleMessages(context.Background(), []*telego.Message{ignored}); err != nil {
		t.Fatalf("handleMessages error: %v", err)
	}
	if got := caller.getFileCalls.Load(); got != 0 {
		t.Fatalf("ignored group message triggered %d getFile calls, want 0", got)
	}

	// Mentioned group message MUST still attempt to download attachments.
	mentioned := &telego.Message{
		MessageID: 101,
		Caption:   "@testbot look at this",
		CaptionEntities: []telego.MessageEntity{{
			Type:   telego.EntityTypeMention,
			Offset: 0,
			Length: len("@testbot"),
		}},
		Photo: []telego.PhotoSize{{FileID: "photo-456", Width: 100, Height: 100}},
		Chat:  telego.Chat{ID: -1001, Type: "group"},
		From:  &telego.User{ID: 42, FirstName: "Alice"},
	}

	if err := ch.handleMessages(context.Background(), []*telego.Message{mentioned}); err != nil {
		t.Fatalf("handleMessages error: %v", err)
	}
	if got := caller.getFileCalls.Load(); got == 0 {
		t.Fatalf("mentioned group message made 0 getFile calls, want > 0")
	}
}
