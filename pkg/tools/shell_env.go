package tools

import (
	"crypto/rand"
	"encoding/hex"
	"path/filepath"
	"regexp"
	"strings"
)

const cwdMarkerPrefix = "__PICOCLAW_CWD__"

// Matches CSI (ESC [ ... letter) and OSC (ESC ] ... BEL or ST) ANSI sequences.
var ansiEscapeRegexp = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)`)

var secretEnvFragments = []string{
	"KEY",
	"TOKEN",
	"SECRET",
	"PASSWORD",
	"PASSWD",
	"CREDENTIAL",
	"API_KEY",
	"AUTH",
	"COOKIE",
	"DSN",
}

var allowedExecEnvExact = map[string]struct{}{
	"PATH":          {},
	"HOME":          {},
	"USER":          {},
	"LOGNAME":       {},
	"SHELL":         {},
	"LANG":          {},
	"TERM":          {},
	"TMPDIR":        {},
	"TMP":           {},
	"TEMP":          {},
	"TZ":            {},
	"GOPATH":        {},
	"GOMODCACHE":    {},
	"GOCACHE":       {},
	"CARGO_HOME":    {},
	"RUSTUP_HOME":   {},
	"NODE_ENV":      {},
	"SSL_CERT_FILE": {},
	"SSL_CERT_DIR":  {},
	"HTTP_PROXY":    {},
	"HTTPS_PROXY":   {},
	"NO_PROXY":      {},
	"http_proxy":    {},
	"https_proxy":   {},
	"no_proxy":      {},
}

var allowedExecEnvPrefixes = []string{
	"LC_",
	"XDG_",
}

// stripANSI removes CSI and OSC ANSI escape sequences while preserving newlines and tabs.
func stripANSI(s string) string {
	if !strings.ContainsRune(s, '\x1b') {
		return s
	}
	return ansiEscapeRegexp.ReplaceAllString(s, "")
}

// exitNoteForCommand returns a concise non-error explanation for well-known
// Unix commands where exit code 1 represents a normal outcome.
func exitNoteForCommand(command string, exitCode int) string {
	if exitCode != 1 {
		return ""
	}
	name := leadingCommandName(command)
	switch name {
	case "grep", "rg":
		return "note: exit code 1 means no matches found (not a command error)"
	case "diff":
		return "note: exit code 1 means files differ (not a command error)"
	case "test", "[":
		return "note: exit code 1 means condition evaluated to false (not a command error)"
	default:
		return ""
	}
}

func leadingCommandName(command string) string {
	fields := strings.Fields(command)
	for _, f := range fields {
		// Skip leading KEY=VAL environment assignments.
		if strings.Contains(f, "=") && !strings.HasPrefix(f, "=") && !strings.HasPrefix(f, "-") {
			continue
		}
		return filepath.Base(f)
	}
	return ""
}

// sanitizedExecEnv returns an allowlisted subset of parentEnv with secret-like
// variable names stripped and PWD set to cwd when non-empty.
func sanitizedExecEnv(parentEnv []string, cwd string) []string {
	out := make([]string, 0, len(allowedExecEnvExact)+1)
	for _, kv := range parentEnv {
		key, _, ok := strings.Cut(kv, "=")
		if !ok || key == "" || key == "PWD" {
			continue
		}
		if hasSecretEnvFragment(key) {
			continue
		}
		if !isAllowedExecEnvKey(key) {
			continue
		}
		out = append(out, kv)
	}
	if cwd != "" {
		out = append(out, "PWD="+cwd)
	}
	return out
}

func isAllowedExecEnvKey(key string) bool {
	if _, ok := allowedExecEnvExact[key]; ok {
		return true
	}
	for _, prefix := range allowedExecEnvPrefixes {
		if strings.HasPrefix(key, prefix) {
			return true
		}
	}
	return false
}

func hasSecretEnvFragment(key string) bool {
	upper := strings.ToUpper(key)
	for _, frag := range secretEnvFragments {
		if strings.Contains(upper, frag) {
			return true
		}
	}
	return false
}

func makeCwdMarker() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return cwdMarkerPrefix + hex.EncodeToString(b[:]) + ":"
}

func wrapCommandWithCwdMarker(command, marker string) string {
	return "{ " + command + "\n}; __pc_rc=$?; printf '\\n" + marker + "%s\\n' \"$(pwd -P)\"; exit $__pc_rc"
}

func stripCwdMarker(stdout, marker string) (cleaned, reportedCwd string) {
	if marker == "" {
		return stdout, ""
	}
	idx := strings.LastIndex(stdout, marker)
	if idx < 0 {
		return stdout, ""
	}
	tail := stdout[idx+len(marker):]
	if nl := strings.IndexByte(tail, '\n'); nl >= 0 {
		reportedCwd = strings.TrimSpace(tail[:nl])
		tail = tail[nl+1:]
	} else {
		reportedCwd = strings.TrimSpace(tail)
		tail = ""
	}
	before := stdout[:idx]
	before = strings.TrimSuffix(before, "\n")
	if tail != "" {
		if before != "" {
			return before + "\n" + tail, reportedCwd
		}
		return tail, reportedCwd
	}
	return before, reportedCwd
}
