package telegram

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/mymmrac/telego"
	tu "github.com/mymmrac/telego/telegoutil"

	"github.com/sipeed/picoclaw/pkg/redact"
	"github.com/sipeed/picoclaw/pkg/tools"
)

const (
	approvalCallbackApprovePrefix = "exec_ok:"
	approvalCallbackDenyPrefix    = "exec_no:"
	approvalCommandPreviewLimit   = 500
)

func parseApprovalCallbackData(data string) (id string, approved bool, ok bool) {
	if strings.HasPrefix(data, approvalCallbackApprovePrefix) {
		id = strings.TrimPrefix(data, approvalCallbackApprovePrefix)
		return id, true, id != ""
	}
	if strings.HasPrefix(data, approvalCallbackDenyPrefix) {
		id = strings.TrimPrefix(data, approvalCallbackDenyPrefix)
		return id, false, id != ""
	}
	return "", false, false
}

func formatApprovalMessage(req tools.ExecApprovalRequest) string {
	cmd := redact.Text(req.Command)
	if len(cmd) > approvalCommandPreviewLimit {
		cmd = cmd[:approvalCommandPreviewLimit] + "... [truncated]"
	}
	var sb strings.Builder
	sb.WriteString("Exec approval required\n")
	if req.Risk != "" {
		fmt.Fprintf(&sb, "Risk: %s\n", req.Risk)
	}
	if req.Reason != "" {
		fmt.Fprintf(&sb, "Reason: %s\n", req.Reason)
	}
	fmt.Fprintf(&sb, "Command:\n%s", cmd)
	return sb.String()
}

// RequestExecApproval sends an inline keyboard prompt to the target chat and
// waits for the originating sender to tap Approve or Deny.
func (c *TelegramChannel) RequestExecApproval(ctx context.Context, req tools.ExecApprovalRequest) (bool, error) {
	if c == nil || c.bot == nil {
		return false, fmt.Errorf("telegram bot is not initialized")
	}
	chatID, threadID, err := parseTelegramChatID(req.ChatID)
	if err != nil {
		return false, fmt.Errorf("invalid telegram chat id for approval: %w", err)
	}

	pending := tools.DefaultApprovalCoordinator.Register(req)
	keyboard := tu.InlineKeyboard(
		tu.InlineKeyboardRow(
			tu.InlineKeyboardButton("Approve").WithCallbackData(approvalCallbackApprovePrefix+pending.ID),
			tu.InlineKeyboardButton("Deny").WithCallbackData(approvalCallbackDenyPrefix+pending.ID),
		),
	)
	params := tu.Message(tu.ID(chatID), formatApprovalMessage(pending.Request)).WithReplyMarkup(keyboard)
	if threadID != 0 {
		params.MessageThreadID = threadID
	}

	sent, err := c.bot.SendMessage(ctx, params)
	if err != nil {
		return false, fmt.Errorf("failed to send approval prompt: %w", err)
	}

	approved, waitErr := tools.DefaultApprovalCoordinator.Wait(ctx, pending)
	if sent != nil {
		status := "Denied"
		if waitErr != nil {
			status = "Expired"
		} else if approved {
			status = "Approved"
		}
		finalText := fmt.Sprintf("%s\n\nDecision: %s", formatApprovalMessage(pending.Request), status)
		_, _ = c.bot.EditMessageText(context.Background(), &telego.EditMessageTextParams{
			ChatID:    tu.ID(chatID),
			MessageID: sent.MessageID,
			Text:      finalText,
		})
	}
	return approved, waitErr
}

func (c *TelegramChannel) handleApprovalCallback(ctx context.Context, query telego.CallbackQuery) error {
	id, approved, ok := parseApprovalCallbackData(query.Data)
	if !ok {
		return nil
	}
	senderID := strconv.FormatInt(query.From.ID, 10)
	err := tools.DefaultApprovalCoordinator.Resolve(id, senderID, approved)
	toast := "Denied"
	if err != nil {
		toast = err.Error()
	} else if approved {
		toast = "Approved"
	}
	_ = c.bot.AnswerCallbackQuery(ctx, &telego.AnswerCallbackQueryParams{
		CallbackQueryID: query.ID,
		Text:            toast,
	})
	return nil
}
