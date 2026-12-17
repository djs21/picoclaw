package sessionnotes

import (
	"bytes"
	"encoding/json"
)

const (
	// DefaultSummaryMaxTokens is the default total summary prompt budget.
	DefaultSummaryMaxTokens = 1600
	// DefaultVCCBudgetRatio is the default share of the summary budget given to VCC.
	DefaultVCCBudgetRatio = 0.4
	// DefaultObserverTimeoutSeconds is the default observer provider timeout.
	DefaultObserverTimeoutSeconds = 30
	// DefaultObserverChunkMaxTokens is the default token cap for one observed chunk.
	DefaultObserverChunkMaxTokens = 1500
)

// Settings configures the notebook context manager. Values come from
// agents.defaults.context_manager_config using camelCase keys.
type Settings struct {
	SummaryMaxTokens       int     `json:"summaryMaxTokens"`
	VCCBudgetRatio         float64 `json:"vccBudgetRatio"`
	ObserverTimeoutSeconds int     `json:"observerTimeoutSeconds"`
	ObserverChunkMaxTokens int     `json:"observerChunkMaxTokens"`
}

// DefaultSettings returns the documented notebook defaults.
func DefaultSettings() Settings {
	return Settings{
		SummaryMaxTokens:       DefaultSummaryMaxTokens,
		VCCBudgetRatio:         DefaultVCCBudgetRatio,
		ObserverTimeoutSeconds: DefaultObserverTimeoutSeconds,
		ObserverChunkMaxTokens: DefaultObserverChunkMaxTokens,
	}
}

// ParseSettings parses notebook settings from context_manager_config. Missing or
// invalid values fall back to defaults; malformed JSON returns an error.
func ParseSettings(raw json.RawMessage) (Settings, error) {
	s := DefaultSettings()
	if len(bytes.TrimSpace(raw)) == 0 {
		return s, nil
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		return Settings{}, err
	}
	defaults := DefaultSettings()
	if s.SummaryMaxTokens <= 0 {
		s.SummaryMaxTokens = defaults.SummaryMaxTokens
	}
	if s.VCCBudgetRatio <= 0 || s.VCCBudgetRatio > 1 {
		s.VCCBudgetRatio = defaults.VCCBudgetRatio
	}
	if s.ObserverTimeoutSeconds <= 0 {
		s.ObserverTimeoutSeconds = defaults.ObserverTimeoutSeconds
	}
	if s.ObserverChunkMaxTokens <= 0 {
		s.ObserverChunkMaxTokens = defaults.ObserverChunkMaxTokens
	}
	return s, nil
}
