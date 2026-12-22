package usage

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Record represents a single completed LLM call stored as one JSONL line.
// ReasoningTokens are always included in OutputTokens totals during aggregation.
type Record struct {
	Timestamp         time.Time `json:"ts"`
	SessionKey        string    `json:"session_key"`
	Channel           string    `json:"channel,omitempty"`
	Model             string    `json:"model"`
	PromptTokens      int       `json:"prompt_tokens"`
	CompletionTokens  int       `json:"completion_tokens"`
	ReasoningTokens   int       `json:"reasoning_tokens,omitempty"`
	CachedInputTokens int       `json:"cached_input_tokens,omitempty"`
	EstimatedCostUSD  float64   `json:"estimated_cost_usd,omitempty"`
}

// ModelTotals aggregates token usage and estimated cost for a single model.
type ModelTotals struct {
	Turns             int     `json:"turns"`
	PromptTokens      int     `json:"prompt_tokens"`
	CompletionTokens  int     `json:"completion_tokens"`
	ReasoningTokens   int     `json:"reasoning_tokens"`
	OutputTokens      int     `json:"output_tokens"`
	CachedInputTokens int     `json:"cached_input_tokens"`
	EstimatedCostUSD  float64 `json:"estimated_cost_usd"`
}

// Summary aggregates token usage across records with per-model breakdown.
type Summary struct {
	Turns             int                     `json:"turns"`
	PromptTokens      int                     `json:"prompt_tokens"`
	CompletionTokens  int                     `json:"completion_tokens"`
	ReasoningTokens   int                     `json:"reasoning_tokens"`
	OutputTokens      int                     `json:"output_tokens"`
	CachedInputTokens int                     `json:"cached_input_tokens"`
	EstimatedCostUSD  float64                 `json:"estimated_cost_usd"`
	ByModel           map[string]*ModelTotals `json:"by_model"`
}

// Ledger appends usage records to an append-only JSONL file.
type Ledger struct {
	path string
	mu   sync.Mutex
}

// NewLedger returns a Ledger targeting path.
func NewLedger(path string) *Ledger {
	return &Ledger{path: path}
}

// DefaultLedgerPath returns the default ledger location under home.
func DefaultLedgerPath(home string) string {
	return filepath.Join(home, "state", "usage.jsonl")
}

// Append writes rec as a single JSON line with mode 0600, filling Timestamp
// and EstimatedCostUSD when unset.
func (l *Ledger) Append(rec Record) error {
	if l == nil || strings.TrimSpace(l.path) == "" {
		return nil
	}
	if rec.Timestamp.IsZero() {
		rec.Timestamp = time.Now().UTC()
	} else {
		rec.Timestamp = rec.Timestamp.UTC()
	}
	if rec.EstimatedCostUSD == 0 {
		rec.EstimatedCostUSD = EstimateCostUSD(
			rec.Model,
			rec.PromptTokens,
			rec.CachedInputTokens,
			rec.CompletionTokens+rec.ReasoningTokens,
		)
	}
	line, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	line = append(line, '\n')

	l.mu.Lock()
	defer l.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(l.path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(line)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}

// SummarizeSession aggregates all records matching sessionKey from path.
func SummarizeSession(path, sessionKey string) (Summary, error) {
	return summarize(path, func(rec Record) bool {
		return rec.SessionKey == sessionKey
	})
}

// SummarizeWindow aggregates all records with Timestamp >= since from path.
func SummarizeWindow(path string, since time.Time) (Summary, error) {
	cutoff := since.UTC()
	return summarize(path, func(rec Record) bool {
		return !rec.Timestamp.Before(cutoff)
	})
}

func summarize(path string, match func(Record) bool) (Summary, error) {
	sum := Summary{ByModel: make(map[string]*ModelTotals)}
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return sum, nil
		}
		return sum, err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var rec Record
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			continue
		}
		if !match(rec) {
			continue
		}
		model := strings.TrimSpace(rec.Model)
		if model == "" {
			model = "unknown"
		}
		out := rec.CompletionTokens + rec.ReasoningTokens
		cost := rec.EstimatedCostUSD
		if cost == 0 {
			cost = EstimateCostUSD(model, rec.PromptTokens, rec.CachedInputTokens, out)
		}

		sum.Turns++
		sum.PromptTokens += rec.PromptTokens
		sum.CompletionTokens += rec.CompletionTokens
		sum.ReasoningTokens += rec.ReasoningTokens
		sum.OutputTokens += out
		sum.CachedInputTokens += rec.CachedInputTokens
		sum.EstimatedCostUSD += cost

		mt, ok := sum.ByModel[model]
		if !ok {
			mt = &ModelTotals{}
			sum.ByModel[model] = mt
		}
		mt.Turns++
		mt.PromptTokens += rec.PromptTokens
		mt.CompletionTokens += rec.CompletionTokens
		mt.ReasoningTokens += rec.ReasoningTokens
		mt.OutputTokens += out
		mt.CachedInputTokens += rec.CachedInputTokens
		mt.EstimatedCostUSD += cost
	}
	return sum, scanner.Err()
}

type modelPricing struct {
	prefix            string
	inputPerMillion   float64
	cachedPerMillion  float64
	outputPerMillion  float64
}

// Built-in approximate USD rates per 1M tokens for common model prefixes.
// Unknown models return 0 cleanly so local/custom endpoints remain supported.
var knownPricing = []modelPricing{
	{prefix: "gpt-4o-mini", inputPerMillion: 0.15, cachedPerMillion: 0.075, outputPerMillion: 0.60},
	{prefix: "gpt-4o", inputPerMillion: 2.50, cachedPerMillion: 1.25, outputPerMillion: 10.00},
	{prefix: "gpt-4.1-mini", inputPerMillion: 0.40, cachedPerMillion: 0.10, outputPerMillion: 1.60},
	{prefix: "gpt-4.1", inputPerMillion: 2.00, cachedPerMillion: 0.50, outputPerMillion: 8.00},
	{prefix: "claude-3-5-sonnet", inputPerMillion: 3.00, cachedPerMillion: 0.30, outputPerMillion: 15.00},
	{prefix: "claude-sonnet-4", inputPerMillion: 3.00, cachedPerMillion: 0.30, outputPerMillion: 15.00},
	{prefix: "claude-opus-4", inputPerMillion: 15.00, cachedPerMillion: 1.50, outputPerMillion: 75.00},
	{prefix: "claude-3-5-haiku", inputPerMillion: 0.80, cachedPerMillion: 0.08, outputPerMillion: 4.00},
	{prefix: "gemini-2.5-flash", inputPerMillion: 0.30, cachedPerMillion: 0.075, outputPerMillion: 2.50},
	{prefix: "gemini-2.5-pro", inputPerMillion: 1.25, cachedPerMillion: 0.31, outputPerMillion: 10.00},
}

// EstimateCostUSD returns the approximate USD cost for a single call, or 0
// when model pricing is not in the built-in table.
func EstimateCostUSD(model string, promptTokens, cachedInputTokens, outputTokens int) float64 {
	lower := strings.ToLower(strings.TrimSpace(model))
	for _, p := range knownPricing {
		if strings.Contains(lower, p.prefix) {
			uncached := promptTokens - cachedInputTokens
			if uncached < 0 {
				uncached = 0
			}
			inCost := (float64(uncached) * p.inputPerMillion) / 1_000_000
			cacheCost := (float64(cachedInputTokens) * p.cachedPerMillion) / 1_000_000
			outCost := (float64(outputTokens) * p.outputPerMillion) / 1_000_000
			return inCost + cacheCost + outCost
		}
	}
	return 0
}
