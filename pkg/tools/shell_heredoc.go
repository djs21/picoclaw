package tools

import (
	"path/filepath"
	"sort"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

var safeHeredocDataConsumers = map[string]struct{}{
	"cat":  {},
	"tee":  {},
	"grep": {},
	"rg":   {},
	"head": {},
	"tail": {},
	"wc":   {},
	"jq":   {},
	"sed":  {},
	"tr":   {},
	"cut":  {},
	"sort": {},
	"uniq": {},
}

type byteSpan struct {
	start int
	end   int
}

// maskSafeQuotedHeredocs parses command using mvdan.cc/sh/v3/syntax (Bash)
// and replaces quoted heredoc bodies (<<'EOF', <<"EOF", <<\EOF) with
// "[quoted heredoc omitted]\n" only when the heredoc feeds a pure data
// consumer (e.g. cat/tee) and any downstream pipe segments are safe text
// filters (Hermes #127698 conservative rule). Code consumers (python, bash,
// osascript, node, etc.) keep their heredoc bodies unmasked for inspection.
func maskSafeQuotedHeredocs(command string) (string, bool) {
	trimmed := strings.TrimSpace(command)
	if trimmed == "" {
		return command, true
	}

	parser := syntax.NewParser(syntax.Variant(syntax.LangBash))
	prog, err := parser.Parse(strings.NewReader(command), "exec")
	if err != nil {
		return command, false
	}

	var spans []byteSpan
	syntax.Walk(prog, func(node syntax.Node) bool {
		stmt, ok := node.(*syntax.Stmt)
		if !ok || len(stmt.Redirs) == 0 {
			return true
		}
		if !stmtAllowsHeredocMasking(stmt) {
			return true
		}
		for _, r := range stmt.Redirs {
			if r == nil || r.Hdoc == nil {
				continue
			}
			if r.Op != syntax.Hdoc && r.Op != syntax.DashHdoc {
				continue
			}
			if !isQuotedHeredocDelimiter(r.Word) {
				continue
			}
			start := int(r.Hdoc.Pos().Offset())
			end := int(r.Hdoc.End().Offset())
			if start >= 0 && end > start && end <= len(command) {
				spans = append(spans, byteSpan{start: start, end: end})
			}
		}
		return true
	})

	if len(spans) == 0 {
		return command, true
	}

	sort.Slice(spans, func(i, j int) bool {
		return spans[i].start < spans[j].start
	})

	var sb strings.Builder
	sb.Grow(len(command))
	cursor := 0
	for _, sp := range spans {
		if sp.start < cursor {
			continue
		}
		sb.WriteString(command[cursor:sp.start])
		sb.WriteString("[quoted heredoc omitted]\n")
		cursor = sp.end
	}
	sb.WriteString(command[cursor:])
	return sb.String(), true
}

func isQuotedHeredocDelimiter(w *syntax.Word) bool {
	if w == nil {
		return false
	}
	for _, part := range w.Parts {
		switch p := part.(type) {
		case *syntax.SglQuoted, *syntax.DblQuoted:
			return true
		case *syntax.Lit:
			if strings.ContainsRune(p.Value, '\\') {
				return true
			}
		}
	}
	return false
}

func stmtAllowsHeredocMasking(stmt *syntax.Stmt) bool {
	if stmt == nil || stmt.Cmd == nil {
		return false
	}
	return cmdAllowsHeredocMasking(stmt.Cmd)
}

func cmdAllowsHeredocMasking(cmd syntax.Command) bool {
	switch c := cmd.(type) {
	case *syntax.CallExpr:
		return callIsSafeDataConsumer(c)
	case *syntax.BinaryCmd:
		if c.Op != syntax.Pipe && c.Op != syntax.PipeAll {
			return false
		}
		return stmtAllowsHeredocMasking(c.X) && stmtAllowsHeredocMasking(c.Y)
	default:
		return false
	}
}

func callIsSafeDataConsumer(call *syntax.CallExpr) bool {
	if call == nil || len(call.Args) == 0 {
		return false
	}
	rawExe := normalizeASTWord(call.Args[0])
	if rawExe == "" || strings.Contains(rawExe, "/") && !strings.HasPrefix(rawExe, "/") {
		// Reject relative binary paths like ./grep.
		return false
	}
	exe := strings.ToLower(filepath.Base(rawExe))
	if _, ok := safeHeredocDataConsumers[exe]; !ok {
		return false
	}
	for _, arg := range call.Args[1:] {
		val := strings.ToLower(normalizeASTWord(arg))
		if exe == "sort" && strings.HasPrefix(val, "--compress-program") {
			return false
		}
		if exe == "rg" && (val == "--pre" || strings.HasPrefix(val, "--pre=")) {
			return false
		}
		if exe == "sed" && strings.Contains(val, "e") && !strings.HasPrefix(val, "-") {
			continue
		}
	}
	return true
}
