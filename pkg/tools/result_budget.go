package tools

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// Bytes-per-token heuristic used when only token window size is known.
	bytesPerTokenHeuristic = 4

	// Per-result inline byte limits (~15% of context window, clamped).
	MinInlineResultBudgetBytes     = 4 * 1024
	DefaultInlineResultBudgetBytes = 16 * 1024
	MaxInlineResultBudgetBytes     = 64 * 1024

	// Per-turn inline byte target (~30% of context window, clamped).
	MinTurnResultBudgetBytes     = 16 * 1024
	DefaultTurnResultBudgetBytes = 32 * 1024
	MaxTurnResultBudgetBytes     = 128 * 1024

	artifactsDirName = ".artifacts"
)

type ctxKeyToolContextWindow struct{}

// ResultBudget holds dynamic inline byte limits for tool outputs.
type ResultBudget struct {
	PerResultBytes int
	PerTurnBytes   int
}

// WithToolContextWindow attaches the active model's context window (in tokens)
// to ctx so tools can size inline output budgets dynamically.
func WithToolContextWindow(ctx context.Context, windowTokens int) context.Context {
	if ctx == nil || windowTokens <= 0 {
		return ctx
	}
	return context.WithValue(ctx, ctxKeyToolContextWindow{}, windowTokens)
}

// ToolContextWindow returns the active model's context window in tokens, or 0
// when unset.
func ToolContextWindow(ctx context.Context) int {
	if ctx == nil {
		return 0
	}
	v, ok := ctx.Value(ctxKeyToolContextWindow{}).(int)
	if !ok || v <= 0 {
		return 0
	}
	return v
}

// ComputeResultBudget derives per-result (~15%) and per-turn (~30%) inline
// byte limits from a model's token context window, clamped to safe bounds.
func ComputeResultBudget(windowTokens int) ResultBudget {
	if windowTokens <= 0 {
		return ResultBudget{
			PerResultBytes: DefaultInlineResultBudgetBytes,
			PerTurnBytes:   DefaultTurnResultBudgetBytes,
		}
	}
	windowBytes := windowTokens * bytesPerTokenHeuristic
	perResult := clampInt((windowBytes*15)/100, MinInlineResultBudgetBytes, MaxInlineResultBudgetBytes)
	perTurn := clampInt((windowBytes*30)/100, MinTurnResultBudgetBytes, MaxTurnResultBudgetBytes)
	return ResultBudget{
		PerResultBytes: perResult,
		PerTurnBytes:   perTurn,
	}
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// ApplyResultBudget returns output unchanged if it fits within the effective
// inline budget. Otherwise, it writes the full output to <workspace>/.artifacts/
// (when workspace is non-empty) and returns a UTF-8-safe head+tail preview.
func ApplyResultBudget(ctx context.Context, workspace, output string, maxCharsOverride int) string {
	budget := ComputeResultBudget(ToolContextWindow(ctx)).PerResultBytes
	if maxCharsOverride > 0 && maxCharsOverride < budget {
		budget = maxCharsOverride
	}
	if len(output) <= budget {
		return output
	}

	totalBytes := len(output)
	totalLines := strings.Count(output, "\n")
	if totalBytes > 0 && !strings.HasSuffix(output, "\n") {
		totalLines++
	}

	relPath, spillErr := writeToolArtifact(workspace, output)

	headBudget := (budget * 60) / 100
	tailBudget := budget - headBudget
	head := trimUTF8Prefix(output, headBudget)
	tail := trimUTF8Suffix(output, tailBudget)

	var notice strings.Builder
	notice.WriteString("\n\n... [TRUNCATED: ")
	fmt.Fprintf(&notice, "%d bytes, %d lines", totalBytes, totalLines)
	if spillErr == nil && relPath != "" {
		fmt.Fprintf(&notice, "; full output saved to %s (use read_file or grep to inspect)", relPath)
	} else {
		notice.WriteString("; full output could not be saved to .artifacts/")
	}
	notice.WriteString("] ...\n\n")

	return head + notice.String() + tail
}

func writeToolArtifact(workspace, content string) (string, error) {
	if strings.TrimSpace(workspace) == "" {
		return "", fmt.Errorf("workspace not set")
	}
	dir := filepath.Join(workspace, artifactsDirName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	var rnd [4]byte
	_, _ = rand.Read(rnd[:])
	name := fmt.Sprintf("tool-%s-%s.txt", time.Now().UTC().Format("20060102-150405"), hex.EncodeToString(rnd[:]))
	fullPath := filepath.Join(dir, name)
	if err := os.WriteFile(fullPath, []byte(content), 0o600); err != nil {
		return "", err
	}
	return filepath.ToSlash(filepath.Join(artifactsDirName, name)), nil
}

func trimUTF8Prefix(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if len(s) <= maxBytes {
		return s
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	if nl := strings.LastIndexByte(s[:cut], '\n'); nl > cut/2 {
		return s[:nl]
	}
	return s[:cut]
}

func trimUTF8Suffix(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if len(s) <= maxBytes {
		return s
	}
	start := len(s) - maxBytes
	for start < len(s) && !utf8.RuneStart(s[start]) {
		start++
	}
	if nl := strings.IndexByte(s[start:], '\n'); nl >= 0 && nl < maxBytes/2 {
		return s[start+nl+1:]
	}
	return s[start:]
}
