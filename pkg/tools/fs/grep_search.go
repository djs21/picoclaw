package fstools

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	toolshared "github.com/sipeed/picoclaw/pkg/tools/shared"
)

const (
	grepDefaultMaxResults = 50
	grepHardMaxResults    = 200
	grepMaxLineChars      = 240
	grepMaxFileBytes      = 2 * 1024 * 1024
)

var grepSkippedDirs = map[string]struct{}{
	".git":         {},
	"node_modules": {},
	".cache":       {},
	".worktrees":   {},
}

// GrepSearchTool is a lean pure-Go regex file search tool returning compact
// `path:LINE: content` results while respecting workspace boundaries.
type GrepSearchTool struct {
	workspace  string
	restrict   bool
	allowPaths []*regexp.Regexp
}

// NewGrepSearchTool creates a GrepSearchTool scoped to workspace.
func NewGrepSearchTool(workspace string, restrict bool, allowPaths ...[]*regexp.Regexp) *GrepSearchTool {
	var patterns []*regexp.Regexp
	if len(allowPaths) > 0 {
		patterns = allowPaths[0]
	}
	return &GrepSearchTool{
		workspace:  workspace,
		restrict:   restrict,
		allowPaths: patterns,
	}
}

func (t *GrepSearchTool) Name() string {
	return "grep_search"
}

func (t *GrepSearchTool) Description() string {
	return "Search text files using a Go regular expression and return compact `path:LINE: content` matches. Faster and safer than running grep/rg/sed via exec."
}

func (t *GrepSearchTool) Parameters() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"pattern": map[string]any{
				"type":        "string",
				"description": "Go regular expression pattern to search for.",
			},
			"path": map[string]any{
				"type":        "string",
				"description": "Optional directory or file path to search (defaults to workspace root).",
			},
			"max_results": map[string]any{
				"type":        "integer",
				"description": "Optional maximum number of matching lines to return (default 50, max 200).",
			},
			"case_insensitive": map[string]any{
				"type":        "boolean",
				"description": "If true, match pattern case-insensitively.",
			},
		},
		"required": []string{"pattern"},
	}
}

func (t *GrepSearchTool) Execute(ctx context.Context, args map[string]any) *ToolResult {
	if err := ctx.Err(); err != nil {
		return ErrorResult(err.Error()).WithError(err)
	}
	pattern, ok := args["pattern"].(string)
	if !ok || strings.TrimSpace(pattern) == "" {
		return ErrorResult("pattern is required")
	}
	if ci, _ := args["case_insensitive"].(bool); ci {
		pattern = "(?i)" + pattern
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return ErrorResult(fmt.Sprintf("invalid regex pattern: %v", err))
	}

	maxResults := grepDefaultMaxResults
	if raw, ok := args["max_results"]; ok && raw != nil {
		if v, err := getInt64Arg(args, "max_results", grepDefaultMaxResults); err == nil && v > 0 {
			maxResults = int(v)
		}
	}
	if maxResults > grepHardMaxResults {
		maxResults = grepHardMaxResults
	}

	target := t.workspace
	if rawPath, ok := args["path"].(string); ok && strings.TrimSpace(rawPath) != "" {
		if filepath.IsAbs(rawPath) {
			target = filepath.Clean(rawPath)
		} else if t.workspace != "" {
			target = filepath.Join(t.workspace, rawPath)
		} else {
			target = filepath.Clean(rawPath)
		}
	}
	if target == "" {
		target = "."
	}

	if t.restrict && t.workspace != "" {
		validated, valErr := validatePathWithAllowPaths(target, t.workspace, true, t.allowPaths)
		if valErr != nil {
			return ErrorResult(valErr.Error())
		}
		target = validated
	}
	if isProtectedSecretPath(t.workspace, target) {
		return ErrorResult("access denied: protected secret path")
	}

	walkRoot := target
	info, lstatErr := os.Lstat(target)
	if lstatErr != nil {
		return ErrorResult(fmt.Sprintf("search failed: %v", lstatErr)).WithError(lstatErr)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		resolvedTarget, resolveErr := filepath.EvalSymlinks(target)
		if resolveErr != nil {
			return ErrorResult(fmt.Sprintf("search failed: %v", resolveErr)).WithError(resolveErr)
		}
		if t.restrict && t.workspace != "" {
			if _, valErr := validatePathWithAllowPaths(resolvedTarget, t.workspace, true, t.allowPaths); valErr != nil {
				return ErrorResult(valErr.Error())
			}
		}
		if isProtectedSecretPath(t.workspace, resolvedTarget) {
			return ErrorResult("access denied: protected secret path")
		}
		walkRoot = resolvedTarget
	}

	matches := make([]string, 0, min(maxResults, 32))
	truncated := false
	incomplete := 0
	unread := func(path string, err error) error {
		if path == walkRoot {
			return err
		}
		incomplete++
		return nil
	}

	walkErr := filepath.WalkDir(walkRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			return unread(path, walkErr)
		}
		if d.IsDir() {
			name := d.Name()
			if _, skip := grepSkippedDirs[name]; skip {
				return filepath.SkipDir
			}
			if toolshared.IsSecretPath(path) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 || toolshared.IsSecretPath(path) {
			return nil
		}
		info, statErr := d.Info()
		if statErr != nil {
			return unread(path, statErr)
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		if info.Size() > grepMaxFileBytes {
			incomplete++
			return nil
		}

		f, openErr := os.Open(path)
		if openErr != nil {
			return unread(path, openErr)
		}
		defer f.Close()

		sample := make([]byte, 512)
		n, readErr := f.Read(sample)
		if readErr != nil && readErr != io.EOF {
			return unread(path, readErr)
		}
		if bytes.IndexByte(sample[:n], 0) >= 0 {
			return nil
		}

		displayPath := path
		if t.workspace != "" {
			if rel, relErr := filepath.Rel(t.workspace, path); relErr == nil {
				displayPath = filepath.ToSlash(rel)
			}
		}

		input := &io.LimitedReader{R: io.MultiReader(bytes.NewReader(sample[:n]), f), N: grepMaxFileBytes + 1}
		scanner := bufio.NewScanner(input)
		scanner.Buffer(make([]byte, 0, 16*1024), grepMaxFileBytes+1)
		lineNo := 0
		for scanner.Scan() {
			if err := ctx.Err(); err != nil {
				return err
			}
			lineNo++
			line := scanner.Text()
			if re.MatchString(line) {
				if len(line) > grepMaxLineChars {
					end := grepMaxLineChars
					for end > 0 && !utf8.RuneStart(line[end]) {
						end--
					}
					line = line[:end] + "..."
				}
				matches = append(matches, fmt.Sprintf("%s:%d: %s", displayPath, lineNo, line))
				if len(matches) >= maxResults {
					truncated = true
					return io.EOF
				}
			}
		}
		if err := scanner.Err(); err != nil {
			return unread(path, err)
		}
		if input.N == 0 {
			incomplete++
		}
		return nil
	})
	if err := ctx.Err(); err != nil {
		return ErrorResult(err.Error()).WithError(err)
	}
	if walkErr != nil && walkErr != io.EOF {
		return ErrorResult(fmt.Sprintf("search failed: %v", walkErr)).WithError(walkErr)
	}

	if len(matches) == 0 && incomplete == 0 {
		return NewToolResult("No matches found.")
	}
	out := strings.Join(matches, "\n")
	if incomplete > 0 {
		if out != "" {
			out += "\n"
		}
		out += fmt.Sprintf("Search incomplete: %d path(s) unreadable or over the file size limit.", incomplete)
	}
	if truncated {
		out += fmt.Sprintf("\n... (capped at %d matches; refine pattern or path)", maxResults)
	}
	return NewToolResult(out)
}

func matchesAnyPattern(candidate string, patterns []*regexp.Regexp) bool {
	for _, p := range patterns {
		if p.MatchString(candidate) {
			return true
		}
	}
	return false
}
