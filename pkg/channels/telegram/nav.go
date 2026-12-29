package telegram

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/mymmrac/telego"
	tu "github.com/mymmrac/telego/telegoutil"
)

const (
	navCallbackPrefix = "nav:"
	navPageSize       = 8
)

type navKeyboard = *telego.InlineKeyboardMarkup

func parseNavCallbackData(data string) (view string, page int, ok bool) {
	if !strings.HasPrefix(data, navCallbackPrefix) {
		return "", 0, false
	}
	rest := strings.TrimPrefix(data, navCallbackPrefix)
	if rest == "menu" {
		return "menu", 0, true
	}
	parts := strings.SplitN(rest, ":", 2)
	if len(parts) != 2 {
		return "", 0, false
	}
	view = parts[0]
	if view != "skills" && view != "models" {
		return "", 0, false
	}
	p, err := strconv.Atoi(parts[1])
	if err != nil || p < 0 {
		return "", 0, false
	}
	return view, p, true
}

func buildNavMenuKeyboard() navKeyboard {
	return tu.InlineKeyboard(
		tu.InlineKeyboardRow(
			tu.InlineKeyboardButton("🧩 Skills").WithCallbackData("nav:skills:0"),
			tu.InlineKeyboardButton("🤖 Models").WithCallbackData("nav:models:0"),
		),
	)
}

func buildPaginatedNavKeyboard(view string, items []string, page int) navKeyboard {
	if page < 0 {
		page = 0
	}
	start := page * navPageSize
	if start >= len(items) && len(items) > 0 {
		page = (len(items) - 1) / navPageSize
		start = page * navPageSize
	}
	end := start + navPageSize
	if end > len(items) {
		end = len(items)
	}

	rows := make([][]telego.InlineKeyboardButton, 0, (end-start)+2)
	for i := start; i < end; i++ {
		label := items[i]
		rows = append(rows, tu.InlineKeyboardRow(
			tu.InlineKeyboardButton(label).WithCallbackData(fmt.Sprintf("nav:%s:%d", view, page)),
		))
	}

	var navRow []telego.InlineKeyboardButton
	if page > 0 {
		navRow = append(navRow, tu.InlineKeyboardButton("⬅️ Prev").WithCallbackData(fmt.Sprintf("nav:%s:%d", view, page-1)))
	}
	if end < len(items) {
		navRow = append(navRow, tu.InlineKeyboardButton("Next ➡️").WithCallbackData(fmt.Sprintf("nav:%s:%d", view, page+1)))
	}
	if len(navRow) > 0 {
		rows = append(rows, navRow)
	}
	rows = append(rows, tu.InlineKeyboardRow(
		tu.InlineKeyboardButton("↩️ Menu").WithCallbackData("nav:menu"),
	))
	return tu.InlineKeyboard(rows...)
}

func (c *TelegramChannel) handleNavCallback(ctx context.Context, query telego.CallbackQuery) error {
	view, page, ok := parseNavCallbackData(query.Data)
	if !ok {
		return nil
	}
	_ = c.bot.AnswerCallbackQuery(ctx, &telego.AnswerCallbackQueryParams{
		CallbackQueryID: query.ID,
		Text:            fmt.Sprintf("%s (page %d)", view, page+1),
	})
	return nil
}
