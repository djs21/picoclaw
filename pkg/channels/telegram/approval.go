package telegram

import (
	"context"
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/mymmrac/telego"
	tu "github.com/mymmrac/telego/telegoutil"

	"github.com/sipeed/picoclaw/pkg/redact"
	"github.com/sipeed/picoclaw/pkg/tools"
)

const (
	approvalCallbackApprovePrefix = "exec_ok:"
	approvalCallbackDenyPrefix    = "exec_no:"
	approvalCallbackAlwaysPrefix  = "exec_al:"
	approvalCommandPreviewLimit   = 500
)

func parseApprovalCallbackData(data string) (id string, approved bool, ok bool) {
	id, decision, ok := parseApprovalCallbackDecision(data)
	if !ok {
		return "", false, false
	}
	return id, decision == tools.DecisionApproved || decision == tools.DecisionAlways, true
}

func parseApprovalCallbackDecision(data string) (id string, decision tools.ApprovalDecision, ok bool) {
	if strings.HasPrefix(data, approvalCallbackApprovePrefix) {
		id = strings.TrimPrefix(data, approvalCallbackApprovePrefix)
		return id, tools.DecisionApproved, id != ""
	}
	if strings.HasPrefix(data, approvalCallbackDenyPrefix) {
		id = strings.TrimPrefix(data, approvalCallbackDenyPrefix)
		return id, tools.DecisionDenied, id != ""
	}
	if strings.HasPrefix(data, approvalCallbackAlwaysPrefix) {
		id = strings.TrimPrefix(data, approvalCallbackAlwaysPrefix)
		return id, tools.DecisionAlways, id != ""
	}
	return "", tools.DecisionDenied, false
}

func shortenWorkspacePaths(cmd, workspace string) string {
	ws := strings.TrimRight(strings.TrimSpace(workspace), "/")
	if ws == "" {
		return cmd
	}
	cmd = strings.ReplaceAll(cmd, ws+"/", "./")
	cmd = strings.ReplaceAll(cmd, ws, ".")
	return cmd
}

func riskBadge(risk string) string {
	switch risk {
	case "high_risk":
		return "🟠 HIGH RISK"
	case "blocked":
		return "🔴 BLOCKED"
	default:
		return "🟡 UNKNOWN"
	}
}

func formatApprovalMessage(req tools.ExecApprovalRequest) string {
	cmd := shortenWorkspacePaths(redact.Text(req.Command), req.Workspace)
	if len(cmd) > approvalCommandPreviewLimit {
		cmd = cmd[:approvalCommandPreviewLimit] + "... [truncated]"
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "🔐 <b>Exec Approval</b> · %s\n", html.EscapeString(riskBadge(req.Risk)))
	if req.Reason != "" {
		fmt.Fprintf(&sb, "<b>Reason:</b> %s\n", html.EscapeString(req.Reason))
	}
	fmt.Fprintf(&sb, "\n<pre><code>%s</code></pre>", html.EscapeString(cmd))
	if req.Timeout > 0 {
		fmt.Fprintf(&sb, "\n<i>Timeout %ds · Only you can approve</i>", int(req.Timeout.Round(time.Second)/time.Second))
	}
	return sb.String()
}

func formatAlwaysLabel(req tools.ExecApprovalRequest) string {
	mins := int(req.AlwaysTTL / time.Minute)
	if mins <= 0 {
		mins = 60
	}
	if req.AlwaysScope == "session" {
		return fmt.Sprintf("♾️ Allow all unknown (%dm)", mins)
	}
	if req.Executable != "" {
		return fmt.Sprintf("♾️ Allow %s (%dm)", req.Executable, mins)
	}
	return fmt.Sprintf("♾️ Allow (%dm)", mins)
}

// RequestExecApproval sends an HTML inline keyboard card to the target chat and
// waits for the originating sender to tap Approve, Deny, or Allow (TTL).
func (c *TelegramChannel) RequestExecApproval(ctx context.Context, req tools.ExecApprovalRequest) (bool, error) {
	if c == nil || c.bot == nil {
		return false, fmt.Errorf("telegram bot is not initialized")
	}
	chatID, threadID, err := parseTelegramChatID(req.ChatID)
	if err != nil {
		return false, fmt.Errorf("invalid telegram chat id for approval: %w", err)
	}

	pending := tools.DefaultApprovalCoordinator.Register(req)
	rows := [][]telego.InlineKeyboardButton{
		tu.InlineKeyboardRow(
			tu.InlineKeyboardButton("✅ Approve").WithCallbackData(approvalCallbackApprovePrefix+pending.ID),
			tu.InlineKeyboardButton("❌ Deny").WithCallbackData(approvalCallbackDenyPrefix+pending.ID),
		),
	}
	if pending.Request.Risk == tools.RiskUnknown.String() && pending.Request.AlwaysTTL > 0 {
		rows = append(rows, tu.InlineKeyboardRow(
			tu.InlineKeyboardButton(formatAlwaysLabel(pending.Request)).WithCallbackData(approvalCallbackAlwaysPrefix+pending.ID),
		))
	}
	keyboard := tu.InlineKeyboard(rows...)
	params := tu.Message(tu.ID(chatID), formatApprovalMessage(pending.Request)).
		WithParseMode(telego.ModeHTML).
		WithReplyMarkup(keyboard)
	if threadID != 0 {
		params.MessageThreadID = threadID
	}

	sent, err := c.bot.SendMessage(ctx, params)
	if err != nil {
		return false, fmt.Errorf("failed to send approval prompt: %w", err)
	}

	decision, waitErr := tools.DefaultApprovalCoordinator.WaitDecision(ctx, pending)
	if sent != nil {
		status := "❌ Denied"
		if waitErr != nil {
			status = "⏱ Expired"
		} else if decision == tools.DecisionApproved {
			status = "✅ Approved"
		} else if decision == tools.DecisionAlways {
			mins := int(pending.Request.AlwaysTTL / time.Minute)
			if mins <= 0 {
				mins = 60
			}
			status = fmt.Sprintf("♾️ Allowed (%dm)", mins)
		}
		finalText := fmt.Sprintf("%s\n\n<b>Decision:</b> %s", formatApprovalMessage(pending.Request), html.EscapeString(status))
		_, _ = c.bot.EditMessageText(context.Background(), &telego.EditMessageTextParams{
			ChatID:    tu.ID(chatID),
			MessageID: sent.MessageID,
			Text:      finalText,
			ParseMode: telego.ModeHTML,
		})
	}
	return decision == tools.DecisionApproved || decision == tools.DecisionAlways, waitErr
}

func (c *TelegramChannel) handleApprovalCallback(ctx context.Context, query telego.CallbackQuery) error {
	id, decision, ok := parseApprovalCallbackDecision(query.Data)
	if !ok {
		return nil
	}
	senderID := fmt.Sprintf("%d", query.From.ID)
	err := tools.DefaultApprovalCoordinator.ResolveDecision(id, senderID, decision)
	toast := "Denied"
	if err != nil {
		toast = err.Error()
	} else if decision == tools.DecisionApproved {
		toast = "Approved"
	} else if decision == tools.DecisionAlways {
		toast = "Allowed temporarily"
	}
	_ = c.bot.AnswerCallbackQuery(ctx, &telego.AnswerCallbackQueryParams{
		CallbackQueryID: query.ID,
		Text:            toast,
	})
	return nil
}
