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
// osascript, node, etc.), unsafe pipelines (e.g. cat <<'EOF' | bash), and
// command substitutions keep their heredoc bodies unmasked for inspection.
func parseBashAST(command string) (*syntax.File, bool) {
	if strings.TrimSpace(command) == "" {
		return nil, true
	}
	parser := syntax.NewParser(syntax.Variant(syntax.LangBash))
	prog, err := parser.Parse(strings.NewReader(command), "exec")
	if err != nil {
		return nil, false
	}
	return prog, true
}

func maskSafeQuotedHeredocs(command string) (string, bool) {
	trimmed := strings.TrimSpace(command)
	if trimmed == "" {
		return command, true
	}

	prog, ok := parseBashAST(command)
	if !ok {
		return command, false
	}
	return maskSafeQuotedHeredocsAST(command, prog), true
}

func maskSafeQuotedHeredocsAST(command string, prog *syntax.File) string {
	if prog == nil {
		return command
	}
	var spans []byteSpan
	for _, stmt := range prog.Stmts {
		collectSafeHeredocSpansStmt(command, stmt, &spans)
	}

	if len(spans) == 0 {
		return command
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
	return sb.String()
}

func collectSafeHeredocSpansStmt(command string, stmt *syntax.Stmt, spans *[]byteSpan) {
	if stmt == nil || stmt.Cmd == nil {
		return
	}
	switch c := stmt.Cmd.(type) {
	case *syntax.CallExpr:
		if callIsSafeDataConsumer(c) {
			appendQuotedHeredocSpans(command, stmt.Redirs, spans)
		}
		// Never recurse into CallExpr args or CmdSubst (e.g. bash -c "$(cat <<'EOF'...)").
	case *syntax.BinaryCmd:
		if c.Op == syntax.Pipe || c.Op == syntax.PipeAll {
			// Evaluate the entire pipeline as a single unit; do not visit stages independently.
			if cmdAllowsHeredocMasking(c) {
				collectPipelineHeredocSpans(command, stmt, spans)
			}
			return
		}
		// Non-pipe lists (&&, ||): evaluate left and right independently.
		collectSafeHeredocSpansStmt(command, c.X, spans)
		collectSafeHeredocSpansStmt(command, c.Y, spans)
	case *syntax.Block:
		for _, inner := range c.Stmts {
			collectSafeHeredocSpansStmt(command, inner, spans)
		}
	case *syntax.Subshell:
		for _, inner := range c.Stmts {
			collectSafeHeredocSpansStmt(command, inner, spans)
		}
	case *syntax.IfClause:
		for cur := c; cur != nil; cur = cur.Else {
			for _, inner := range cur.Cond {
				collectSafeHeredocSpansStmt(command, inner, spans)
			}
			for _, inner := range cur.Then {
				collectSafeHeredocSpansStmt(command, inner, spans)
			}
		}
	case *syntax.WhileClause:
		for _, inner := range c.Cond {
			collectSafeHeredocSpansStmt(command, inner, spans)
		}
		for _, inner := range c.Do {
			collectSafeHeredocSpansStmt(command, inner, spans)
		}
	case *syntax.ForClause:
		for _, inner := range c.Do {
			collectSafeHeredocSpansStmt(command, inner, spans)
		}
	case *syntax.CaseClause:
		for _, item := range c.Items {
			for _, inner := range item.Stmts {
				collectSafeHeredocSpansStmt(command, inner, spans)
			}
		}
	}
}

func collectPipelineHeredocSpans(command string, stmt *syntax.Stmt, spans *[]byteSpan) {
	if stmt == nil || stmt.Cmd == nil {
		return
	}
	switch c := stmt.Cmd.(type) {
	case *syntax.CallExpr:
		appendQuotedHeredocSpans(command, stmt.Redirs, spans)
	case *syntax.BinaryCmd:
		collectPipelineHeredocSpans(command, c.X, spans)
		collectPipelineHeredocSpans(command, c.Y, spans)
	}
}

func appendQuotedHeredocSpans(command string, redirs []*syntax.Redirect, spans *[]byteSpan) {
	for _, r := range redirs {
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
			*spans = append(*spans, byteSpan{start: start, end: end})
		}
	}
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
	args := make([]string, 0, len(call.Args)-1)
	for _, arg := range call.Args[1:] {
		args = append(args, normalizeASTWord(arg))
	}
	if exe == "sed" {
		return !sedArgsAreUnsafe(args)
	}
	for _, rawVal := range args {
		val := strings.ToLower(rawVal)
		if exe == "sort" && strings.HasPrefix(val, "--compress-program") {
			return false
		}
		if exe == "rg" && (val == "--pre" || strings.HasPrefix(val, "--pre=")) {
			return false
		}
	}
	return true
}

func sedArgsAreUnsafe(args []string) bool {
	sawExprFlag := false
	sawScript := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			if !sawExprFlag && !sawScript && i+1 < len(args) {
				if sedExprMayExecuteOrWrite(args[i+1]) {
					return true
				}
			}
			break
		}
		if a == "-f" || a == "--file" || strings.HasPrefix(a, "--file=") || (strings.HasPrefix(a, "-f") && len(a) > 2) {
			return true
		}
		if a == "-e" || a == "--expression" {
			sawExprFlag = true
			if i+1 >= len(args) {
				return true
			}
			i++
			if sedExprMayExecuteOrWrite(args[i]) {
				return true
			}
			continue
		}
		if strings.HasPrefix(a, "--expression=") {
			sawExprFlag = true
			if sedExprMayExecuteOrWrite(strings.TrimPrefix(a, "--expression=")) {
				return true
			}
			continue
		}
		if strings.HasPrefix(a, "-e") && len(a) > 2 {
			sawExprFlag = true
			if sedExprMayExecuteOrWrite(a[2:]) {
				return true
			}
			continue
		}
		if strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") {
			for j := 1; j < len(a); j++ {
				if a[j] == 'f' {
					return true
				}
				if a[j] == 'e' {
					sawExprFlag = true
					if j+1 < len(a) {
						if sedExprMayExecuteOrWrite(a[j+1:]) {
							return true
						}
					} else if i+1 < len(args) {
						i++
						if sedExprMayExecuteOrWrite(args[i]) {
							return true
						}
					} else {
						return true
					}
					break
				}
			}
			continue
		}
		if strings.HasPrefix(a, "--") {
			continue
		}
		if !sawExprFlag && !sawScript {
			sawScript = true
			if sedExprMayExecuteOrWrite(a) {
				return true
			}
		}
	}
	return false
}

// sedExprMayExecuteOrWrite checks whether a sed script uses GNU execute ('e')
// or file-write ('w'/'W') commands or substitution flags without falsely
// rejecting pattern text like s/eval/test/g.
func sedExprMayExecuteOrWrite(expr string) bool {
	i := 0
	n := len(expr)
	for i < n {
		// Skip whitespace, command separators, block braces, and negation.
		for i < n && (expr[i] == ' ' || expr[i] == '\t' || expr[i] == '\n' || expr[i] == ';' || expr[i] == '{' || expr[i] == '}' || expr[i] == '!') {
			i++
		}
		// Skip optional numeric, $, or /regex/ address prefixes.
		for i < n {
			if expr[i] >= '0' && expr[i] <= '9' || expr[i] == '$' || expr[i] == ',' || expr[i] == '~' || expr[i] == '+' || expr[i] == ' ' || expr[i] == '\t' {
				i++
				continue
			}
			if expr[i] == '/' || (expr[i] == '\\' && i+1 < n) {
				var delim byte = '/'
				if expr[i] == '\\' {
					delim = expr[i+1]
					i += 2
				} else {
					i++
				}
				for i < n && expr[i] != delim {
					if expr[i] == '\\' && i+1 < n {
						i += 2
						continue
					}
					i++
				}
				if i < n {
					i++
				}
				continue
			}
			break
		}
		if i >= n {
			break
		}
		cmd := expr[i]
		i++
		switch cmd {
		case 'e', 'w', 'W':
			return true
		case 's':
			if i >= n {
				break
			}
			delim := expr[i]
			i++
			// Skip pattern and replacement fields.
			for field := 0; field < 2; field++ {
				for i < n && expr[i] != delim {
					if expr[i] == '\\' && i+1 < n {
						i += 2
						continue
					}
					i++
				}
				if i < n {
					i++
				}
			}
			// Inspect substitution flags until separator or end.
			for i < n && expr[i] != ';' && expr[i] != '\n' && expr[i] != '}' && expr[i] != ' ' && expr[i] != '\t' {
				if expr[i] == 'e' || expr[i] == 'w' || expr[i] == 'W' {
					return true
				}
				i++
			}
		case 'y':
			if i >= n {
				break
			}
			delim := expr[i]
			i++
			for field := 0; field < 2; field++ {
				for i < n && expr[i] != delim {
					if expr[i] == '\\' && i+1 < n {
						i += 2
						continue
					}
					i++
				}
				if i < n {
					i++
				}
			}
		case '#':
			for i < n && expr[i] != '\n' {
				i++
			}
		default:
			for i < n && expr[i] != ';' && expr[i] != '\n' && expr[i] != '}' {
				i++
			}
		}
	}
	return false
}
