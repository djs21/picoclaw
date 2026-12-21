// Package redact masks credential-looking values in text that may reach logs,
// runtime events, or user-facing channels.
//
// Two layers work together:
//   - Exact values registered with SetSecrets are always replaced with Marker,
//     including their JSON-escaped forms.
//   - Heuristic patterns mask common token formats, auth headers, URL
//     credentials, and credential assignments even when unregistered.
package redact

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"sync/atomic"
)

// Marker is the placeholder substituted for masked credential values.
const Marker = "[FILTERED]"

// minSecretLen prevents short strings from corrupting ordinary text.
const minSecretLen = 8

type secretSet struct {
	replacer *strings.Replacer
	forms    []string
}

var registered atomic.Pointer[secretSet]

func init() {
	registered.Store(&secretSet{replacer: strings.NewReplacer()})
}

// SetSecrets replaces the registered exact credential values atomically.
// Empty and very short values are ignored. Each value is also registered in
// its JSON-escaped form so secrets containing &, <, >, ", or \ are masked
// inside JSON-encoded payloads.
func SetSecrets(values []string) {
	cleaned := normalizeSecrets(values)
	forms := make([]string, 0, len(cleaned)*2)
	forms = append(forms, cleaned...)
	for _, value := range cleaned {
		if escaped := jsonEscaped(value); escaped != value {
			forms = append(forms, escaped)
		}
	}
	// Longest first keeps overlapping secrets intact.
	sort.Slice(forms, func(i, j int) bool {
		if len(forms[i]) != len(forms[j]) {
			return len(forms[i]) > len(forms[j])
		}
		return forms[i] < forms[j]
	})
	pairs := make([]string, 0, len(forms)*2)
	for _, form := range forms {
		pairs = append(pairs, form, Marker)
	}
	registered.Store(&secretSet{
		replacer: strings.NewReplacer(pairs...),
		forms:    forms,
	})
}

// Text masks registered exact secrets and heuristic credential patterns in s.
func Text(s string) string {
	if s == "" {
		return s
	}
	out := s
	if ss := registered.Load(); ss != nil && len(ss.forms) > 0 {
		for _, form := range ss.forms {
			if strings.Contains(out, form) {
				out = ss.replacer.Replace(out)
				break
			}
		}
	}
	for _, rule := range heuristicRules {
		out = rule.re.ReplaceAllString(out, rule.repl)
	}
	return out
}

func normalizeSecrets(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, v := range values {
		v = strings.TrimSpace(v)
		if len(v) < minSecretLen {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

func jsonEscaped(s string) string {
	b, err := json.Marshal(s)
	if err != nil || len(b) < 2 {
		return s
	}
	return string(b[1 : len(b)-1])
}

type redactRule struct {
	re   *regexp.Regexp
	repl string
}

var heuristicRules = []redactRule{
	// Telegram bot token: keep "bot" prefix, mask <id>:<token>
	{
		re:   regexp.MustCompile(`(bot)\d+:[A-Za-z0-9_-]{20,}`),
		repl: "${1}" + Marker,
	},
	// Bearer authorization header value
	{
		re:   regexp.MustCompile(`(?i)(bearer\s+)[A-Za-z0-9._~+/=-]{12,}`),
		repl: "${1}" + Marker,
	},
	// URL user:password@host
	{
		re:   regexp.MustCompile(`(://[^/\s:@]+:)[^/\s@]+(@)`),
		repl: "${1}" + Marker + "${2}",
	},
	// Well-known provider/platform API key prefixes
	{
		re:   regexp.MustCompile(`\b(?:sk-(?:proj-|ant-)?[A-Za-z0-9_-]{16,}|gh[pousr]_[A-Za-z0-9_]{20,}|github_pat_[A-Za-z0-9_]{20,}|xox[baprs]-[A-Za-z0-9-]{16,}|AIza[0-9A-Za-z_-]{30,})`),
		repl: Marker,
	},
	// Credential assignments like api_key="...", token='...', secret=...
	{
		re:   regexp.MustCompile(`(?i)((?:api[_-]?key|access[_-]?token|auth[_-]?token|client[_-]?secret|password|passwd)\s*[:=]\s*["']?)[^\s"',;}{]{8,}(["']?)`),
		repl: "${1}" + Marker + "${2}",
	},
}
