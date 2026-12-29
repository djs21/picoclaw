package telegram

import (
	"fmt"
	"testing"
)

func TestParseNavCallbackData_DisjointFromApproval(t *testing.T) {
	view, page, ok := parseNavCallbackData("nav:menu")
	if !ok || view != "menu" || page != 0 {
		t.Fatalf("nav:menu parsed = (%q, %d, %v), want (menu, 0, true)", view, page, ok)
	}

	view, page, ok = parseNavCallbackData("nav:skills:1")
	if !ok || view != "skills" || page != 1 {
		t.Fatalf("nav:skills:1 parsed = (%q, %d, %v), want (skills, 1, true)", view, page, ok)
	}

	view, page, ok = parseNavCallbackData("nav:models:2")
	if !ok || view != "models" || page != 2 {
		t.Fatalf("nav:models:2 parsed = (%q, %d, %v), want (models, 2, true)", view, page, ok)
	}

	// Must NOT collide with exec approval callbacks.
	for _, data := range []string{"exec_ok:12345678", "exec_no:12345678", "exec_al:12345678", "other:foo"} {
		if _, _, ok := parseNavCallbackData(data); ok {
			t.Fatalf("expected %q to be ignored by parseNavCallbackData", data)
		}
	}
	if _, _, ok := parseApprovalCallbackDecision("nav:skills:1"); ok {
		t.Fatal("expected nav:skills:1 to be ignored by parseApprovalCallbackDecision")
	}
}

func TestBuildPaginatedNavKeyboard(t *testing.T) {
	items := make([]string, 18)
	for i := range items {
		items[i] = fmt.Sprintf("item-%d", i+1)
	}

	// Page 0: Next present, Prev absent.
	kb0 := buildPaginatedNavKeyboard("skills", items, 0)
	if !hasCallbackData(kb0, "nav:skills:1") {
		t.Fatal("page 0 missing Next button (nav:skills:1)")
	}
	if hasCallbackData(kb0, "nav:skills:-1") {
		t.Fatal("page 0 must not have Prev button")
	}

	// Middle page 1: both Prev and Next present.
	kb1 := buildPaginatedNavKeyboard("skills", items, 1)
	if !hasCallbackData(kb1, "nav:skills:0") || !hasCallbackData(kb1, "nav:skills:2") {
		t.Fatal("page 1 must have both Prev and Next buttons")
	}

	// Final page 2: Prev present, Next absent.
	kb2 := buildPaginatedNavKeyboard("skills", items, 2)
	if !hasCallbackData(kb2, "nav:skills:1") {
		t.Fatal("page 2 missing Prev button (nav:skills:1)")
	}
	if hasCallbackData(kb2, "nav:skills:3") {
		t.Fatal("page 2 must not have Next button")
	}
}

func hasCallbackData(kb navKeyboard, target string) bool {
	for _, row := range kb.InlineKeyboard {
		for _, btn := range row {
			if btn.CallbackData == target {
				return true
			}
		}
	}
	return false
}
