package sessionnotes

import (
	"encoding/json"
	"testing"
)

func TestParseSettingsDefaultsAndOverrides(t *testing.T) {
	want := Settings{SummaryMaxTokens: 1600, VCCBudgetRatio: 0.4, ObserverTimeoutSeconds: 30, ObserverChunkMaxTokens: 1500}
	for _, raw := range []json.RawMessage{nil, {}, []byte("{}")} {
		got, err := ParseSettings(raw)
		if err != nil {
			t.Fatalf("ParseSettings(%q): %v", raw, err)
		}
		if got != want {
			t.Fatalf("ParseSettings(%q) = %+v, want %+v", raw, got, want)
		}
	}

	got, err := ParseSettings(json.RawMessage(`{"summaryMaxTokens":800,"vccBudgetRatio":0.5,"observerTimeoutSeconds":10,"observerChunkMaxTokens":600}`))
	if err != nil {
		t.Fatalf("ParseSettings override: %v", err)
	}
	wantOverride := Settings{SummaryMaxTokens: 800, VCCBudgetRatio: 0.5, ObserverTimeoutSeconds: 10, ObserverChunkMaxTokens: 600}
	if got != wantOverride {
		t.Fatalf("ParseSettings override = %+v, want %+v", got, wantOverride)
	}
}

func TestParseSettingsMalformedAndBounds(t *testing.T) {
	if _, err := ParseSettings(json.RawMessage(`{"summaryMaxTokens":`)); err == nil {
		t.Fatal("ParseSettings malformed JSON did not error")
	}
	got, err := ParseSettings(json.RawMessage(`{"summaryMaxTokens":-1,"vccBudgetRatio":2,"observerTimeoutSeconds":0,"observerChunkMaxTokens":-4}`))
	if err != nil {
		t.Fatalf("ParseSettings bounds: %v", err)
	}
	if got != DefaultSettings() {
		t.Fatalf("ParseSettings invalid values = %+v, want defaults", got)
	}
}
