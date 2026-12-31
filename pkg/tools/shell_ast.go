package tools

import (
	"bytes"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// ExecRisk describes the AST-classified risk tier for a shell command.
type ExecRisk uint8

const (
	RiskSafe ExecRisk = iota
	RiskUnknown
	RiskHighRisk
	RiskBlocked
)

func (r ExecRisk) String() string {
	switch r {
	case RiskSafe:
		return "safe"
	case RiskUnknown:
		return "unknown"
	case RiskHighRisk:
		return "high_risk"
	case RiskBlocked:
		return "blocked"
	default:
		return "unknown"
	}
}

// ASTClassification summarizes the highest risk found in a parsed shell command
// along with normalized word literals for downstream path validation.
type ASTClassification struct {
	Risk            ExecRisk
	Reason          string
	Executable      string
	NormalizedWords []string
}

func (c *ASTClassification) raise(risk ExecRisk, reason string) {
	if risk > c.Risk {
		c.Risk = risk
		c.Reason = reason
	}
}

func (c *ASTClassification) raiseExe(risk ExecRisk, exe, reason string) {
	if risk > c.Risk {
		c.Risk = risk
		c.Reason = reason
		c.Executable = exe
	}
}

var safeASTExecutables = map[string]struct{}{
	"ls":     {},
	"cat":    {},
	"head":   {},
	"tail":   {},
	"grep":   {},
	"rg":     {},
	"find":   {},
	"wc":     {},
	"stat":   {},
	"pwd":    {},
	"echo":   {},
	"printf": {},
	"date":   {},
	"uname":  {},
	"diff":   {},
	"sort":   {},
	"uniq":   {},
	"cut":    {},
	"tr":     {},
	"jq":     {},
	"true":   {},
	"false":  {},
	"test":   {},
	"[":      {},
	"[[":     {},
	"cd":     {},
	"which":  {},
	"dirname": {},
	"basename": {},
	"realpath": {},
	"readlink": {},
	"python3": {},
	"python":  {},
	"node":    {},
	"curl":    {},
	"wget":    {},
}

var safeGoSubcommands = map[string]struct{}{
	"build":   {},
	"test":    {},
	"vet":     {},
	"list":    {},
	"doc":     {},
	"version": {},
	"env":     {},
	"fmt":     {},
	"mod":     {},
}

var safeGitSubcommands = map[string]struct{}{
	"status":    {},
	"diff":      {},
	"log":       {},
	"show":      {},
	"branch":    {},
	"tag":       {},
	"rev-parse": {},
	"ls-files":  {},
	"grep":      {},
}

var highRiskExecutables = map[string]struct{}{
	"sudo":    {},
	"su":      {},
	"doas":    {},
	"chmod":   {},
	"chown":   {},
	"chgrp":   {},
	"kill":    {},
	"pkill":   {},
	"killall": {},
	"ssh":     {},
	"scp":     {},
	"rsync":   {},
	"apt":     {},
	"apt-get": {},
	"yum":     {},
	"dnf":     {},
	"pacman":  {},
	"apk":     {},
	"eval":    {},
	"exec":    {},
	"rmdir":   {},
	"unlink":  {},
	"shred":   {},
}

var blockedExecutables = map[string]struct{}{
	"shutdown": {},
	"reboot":   {},
	"poweroff": {},
	"halt":     {},
	"mkfs":     {},
	"fdisk":    {},
	"parted":   {},
	"diskpart": {},
}

var shellInterpreters = map[string]struct{}{
	"sh":   {},
	"bash": {},
	"zsh":  {},
	"dash": {},
	"ksh":  {},
}

// ClassifyShellCommandAST performs a single-parse AST walk of command using
// mvdan.cc/sh/v3/syntax (Bash variant), normalizing common obfuscation tricks
// and returning the highest risk tier encountered.
func ClassifyShellCommandAST(command string) ASTClassification {
	res := ASTClassification{Risk: RiskSafe}
	trimmed := strings.TrimSpace(command)
	if trimmed == "" {
		return res
	}

	parser := syntax.NewParser(syntax.Variant(syntax.LangBash))
	prog, err := parser.Parse(strings.NewReader(trimmed), "exec")
	if err != nil {
		return ASTClassification{
			Risk:   RiskUnknown,
			Reason: fmt.Sprintf("shell parse error: %v", err),
		}
	}

	syntax.Walk(prog, func(node syntax.Node) bool {
		switch n := node.(type) {
		case *syntax.ParamExp:
			if n.Param != nil && n.Param.Value == "IFS" {
				res.raise(RiskHighRisk, "shell obfuscation detected ($IFS expansion)")
			}
		case *syntax.BinaryCmd:
			if n.Op == syntax.Pipe || n.Op == syntax.PipeAll {
				if isShellSink(n.Y) {
					res.raise(RiskHighRisk, "pipe to shell interpreter detected")
				}
			}
		case *syntax.Stmt:
			if call, ok := n.Cmd.(*syntax.CallExpr); ok && len(call.Args) > 0 && stmtHasHeredoc(n) {
				exe := strings.ToLower(filepath.Base(normalizeASTWord(call.Args[0])))
				if exe == "python" || exe == "python3" || exe == "node" {
					res.raiseExe(RiskUnknown, exe, fmt.Sprintf("inline script evaluation via heredoc requires approval: %s", exe))
				}
			}
		case *syntax.CallExpr:
			classifyCallExpr(n, &res)
		}
		return true
	})

	return res
}

// allNonSafeCallsMatchCustomAllow parses command and returns true iff at least
// one non-safe CallExpr exists, no CallExpr is RiskBlocked, and every non-safe
// CallExpr matches at least one pattern in customAllowPatterns.
// This allows wrappers like `cd /dir && herdr ...` and `timeout 30 herdr ...`
// without letting `herdr ... && sudo ...` bypass approval.
func allNonSafeCallsMatchCustomAllow(command string, patterns []*regexp.Regexp) bool {
	if len(patterns) == 0 {
		return false
	}
	trimmed := strings.TrimSpace(command)
	if trimmed == "" {
		return false
	}

	parser := syntax.NewParser(syntax.Variant(syntax.LangBash))
	prog, err := parser.Parse(strings.NewReader(trimmed), "exec")
	if err != nil {
		return false
	}

	printer := syntax.NewPrinter()
	sawNonSafe := false
	allAllowed := true

	syntax.Walk(prog, func(node syntax.Node) bool {
		if !allAllowed {
			return false
		}
		call, ok := node.(*syntax.CallExpr)
		if !ok || len(call.Args) == 0 {
			return true
		}

		var single ASTClassification
		classifyCallExpr(call, &single)
		if single.Risk == RiskSafe {
			return true
		}
		if single.Risk == RiskBlocked {
			allAllowed = false
			return false
		}

		sawNonSafe = true
		var buf bytes.Buffer
		if printErr := printer.Print(&buf, call); printErr != nil {
			allAllowed = false
			return false
		}
		rendered := strings.TrimSpace(buf.String())
		matched := false
		for _, re := range patterns {
			if re.MatchString(rendered) {
				matched = true
				break
			}
		}
		if !matched {
			allAllowed = false
			return false
		}
		return true
	})

	return sawNonSafe && allAllowed
}

func isShellSink(stmt *syntax.Stmt) bool {
	if stmt == nil || stmt.Cmd == nil {
		return false
	}
	call, ok := stmt.Cmd.(*syntax.CallExpr)
	if !ok || len(call.Args) == 0 {
		return false
	}
	name := filepath.Base(normalizeASTWord(call.Args[0]))
	_, isShell := shellInterpreters[name]
	return isShell
}

func classifyCallExpr(call *syntax.CallExpr, res *ASTClassification) {
	if len(call.Args) == 0 {
		return
	}
	words := make([]string, 0, len(call.Args))
	for _, arg := range call.Args {
		w := normalizeASTWord(arg)
		words = append(words, w)
		if w != "" {
			res.NormalizedWords = append(res.NormalizedWords, w)
		}
	}

	exeRaw := words[0]
	if exeRaw == "" || strings.Contains(exeRaw, "$") {
		res.raise(RiskUnknown, "dynamic command name")
		return
	}
	exe := strings.ToLower(filepath.Base(exeRaw))
	args := words[1:]

	if _, ok := blockedExecutables[exe]; ok || strings.HasPrefix(exe, "mkfs.") {
		res.raiseExe(RiskBlocked, exe, fmt.Sprintf("blocked command: %s", exe))
		return
	}
	if exe == "rm" {
		if hasRecursiveForceRm(args) {
			res.raiseExe(RiskBlocked, exe, "blocked command: recursive force rm")
			return
		}
		res.raiseExe(RiskHighRisk, exe, "file deletion command: rm")
		return
	}
	if exe == "dd" {
		for _, a := range args {
			if strings.HasPrefix(strings.ToLower(a), "if=") {
				res.raiseExe(RiskBlocked, exe, "blocked command: dd if=")
				return
			}
		}
		res.raiseExe(RiskHighRisk, exe, "low-level disk utility: dd")
		return
	}
	if _, ok := highRiskExecutables[exe]; ok {
		res.raiseExe(RiskHighRisk, exe, fmt.Sprintf("high-risk command: %s", exe))
		return
	}
	if exe == "go" {
		if len(args) > 0 {
			if _, ok := safeGoSubcommands[args[0]]; ok {
				return
			}
		}
		res.raiseExe(RiskUnknown, exe, "unknown go subcommand")
		return
	}
	if exe == "git" {
		if len(args) > 0 {
			sub := args[0]
			if sub == "push" || sub == "reset" || sub == "clean" {
				res.raiseExe(RiskHighRisk, exe, fmt.Sprintf("high-risk git command: git %s", sub))
				return
			}
			if _, ok := safeGitSubcommands[sub]; ok {
				return
			}
		}
		res.raiseExe(RiskUnknown, exe, "unknown git subcommand")
		return
	}
	if exe == "python" || exe == "python3" {
		if _, ok := pythonInlineEvalCode(args); ok {
			res.raiseExe(RiskUnknown, exe, fmt.Sprintf("inline script evaluation requires approval: %s -c", exe))
			return
		}
	}
	if exe == "node" {
		if flag, _, ok := nodeInlineEvalInfo(args); ok {
			res.raiseExe(RiskUnknown, exe, fmt.Sprintf("inline script evaluation requires approval: %s %s", exe, flag))
			return
		}
	}
	if _, ok := safeASTExecutables[exe]; ok {
		return
	}

	res.raiseExe(RiskUnknown, exe, fmt.Sprintf("unclassified command: %s", exe))
}

func stmtHasHeredoc(stmt *syntax.Stmt) bool {
	if stmt == nil {
		return false
	}
	for _, r := range stmt.Redirs {
		if r != nil && (r.Op == syntax.Hdoc || r.Op == syntax.DashHdoc) {
			return true
		}
	}
	return false
}

func pythonInlineEvalCode(args []string) (string, bool) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" || a == "-" || !strings.HasPrefix(a, "-") {
			return "", false
		}
		if strings.HasPrefix(a, "--") {
			if a == "--check-hash-based-pycs" {
				i++
			}
			continue
		}
		for j := 1; j < len(a); j++ {
			switch a[j] {
			case 'c':
				if j+1 < len(a) {
					return a[j+1:], true
				}
				if i+1 < len(args) {
					return args[i+1], true
				}
				return "", true
			case 'm':
				return "", false
			case 'W', 'X':
				if j+1 >= len(a) {
					i++
				}
				j = len(a)
			}
		}
	}
	return "", false
}

func nodeInlineEvalInfo(args []string) (string, string, bool) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" || a == "-" || !strings.HasPrefix(a, "-") {
			return "", "", false
		}
		if a == "--eval" || a == "--print" {
			if i+1 < len(args) {
				return a, args[i+1], true
			}
			return a, "", true
		}
		if strings.HasPrefix(a, "--eval=") {
			return a, strings.TrimPrefix(a, "--eval="), true
		}
		if strings.HasPrefix(a, "--print=") {
			return a, strings.TrimPrefix(a, "--print="), true
		}
		if a == "--require" || a == "--loader" || a == "--import" || a == "--conditions" {
			i++
			continue
		}
		if strings.HasPrefix(a, "--") {
			continue
		}
		for j := 1; j < len(a); j++ {
			switch a[j] {
			case 'e', 'p':
				if j+1 < len(a) {
					// Distinguish attached code (node -e"1+1") from combined short flags (node -pe "1+1").
					rest := a[j+1:]
					if rest == "e" || rest == "p" || rest == "i" {
						if i+1 < len(args) {
							return a, args[i+1], true
						}
						return a, "", true
					}
					return a, rest, true
				}
				if i+1 < len(args) {
					return a, args[i+1], true
				}
				return a, "", true
			case 'r', 'C':
				if j+1 >= len(a) {
					i++
				}
				j = len(a)
			}
		}
	}
	return "", "", false
}

func shellInlineCommand(args []string) (string, bool) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" || a == "-" || !strings.HasPrefix(a, "-") {
			return "", false
		}
		if strings.HasPrefix(a, "--") {
			continue
		}
		if strings.ContainsRune(a[1:], 'c') {
			if i+1 < len(args) {
				return args[i+1], true
			}
			return "", true
		}
	}
	return "", false
}

// astHasEvalOrShellSink returns true when a parsed shell AST invokes eval or
// pipes output into a shell interpreter.
func astHasEvalOrShellSink(prog *syntax.File) bool {
	if prog == nil {
		return false
	}
	found := false
	syntax.Walk(prog, func(node syntax.Node) bool {
		if found {
			return false
		}
		switch n := node.(type) {
		case *syntax.CallExpr:
			if len(n.Args) > 0 && strings.ToLower(filepath.Base(normalizeASTWord(n.Args[0]))) == "eval" {
				found = true
				return false
			}
		case *syntax.BinaryCmd:
			if (n.Op == syntax.Pipe || n.Op == syntax.PipeAll) && isShellSink(n.Y) {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

func hasRecursiveForceRm(args []string) bool {
	hasR := false
	hasF := false
	for _, a := range args {
		if a == "--recursive" {
			hasR = true
			continue
		}
		if a == "--force" {
			hasF = true
			continue
		}
		if strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") {
			for _, ch := range a[1:] {
				if ch == 'r' || ch == 'R' {
					hasR = true
				}
				if ch == 'f' {
					hasF = true
				}
			}
		}
	}
	return hasR && hasF
}

func normalizeASTWord(w *syntax.Word) string {
	if w == nil {
		return ""
	}
	var sb strings.Builder
	for _, part := range w.Parts {
		appendNormalizedPart(&sb, part)
	}
	return sb.String()
}

func appendNormalizedPart(sb *strings.Builder, part syntax.WordPart) {
	switch p := part.(type) {
	case *syntax.Lit:
		sb.WriteString(stripBackslashEscapes(p.Value))
	case *syntax.SglQuoted:
		if p.Dollar {
			sb.WriteString(decodeANSICString(p.Value))
		} else {
			sb.WriteString(p.Value)
		}
	case *syntax.DblQuoted:
		for _, inner := range p.Parts {
			appendNormalizedPart(sb, inner)
		}
	case *syntax.ParamExp:
		if p.Param != nil {
			sb.WriteByte('$')
			sb.WriteString(p.Param.Value)
		}
	}
}

func stripBackslashEscapes(s string) string {
	if !strings.ContainsRune(s, '\\') {
		return s
	}
	var sb strings.Builder
	sb.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
		}
		sb.WriteByte(s[i])
	}
	return sb.String()
}

func decodeANSICString(s string) string {
	if !strings.ContainsRune(s, '\\') {
		return s
	}
	var sb strings.Builder
	sb.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 >= len(s) {
			sb.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 'n':
			sb.WriteByte('\n')
		case 'r':
			sb.WriteByte('\r')
		case 't':
			sb.WriteByte('\t')
		case '\\':
			sb.WriteByte('\\')
		case '\'':
			sb.WriteByte('\'')
		case 'x':
			if i+2 < len(s) {
				if v, err := strconv.ParseUint(s[i+1:i+3], 16, 8); err == nil {
					sb.WriteByte(byte(v))
					i += 2
					continue
				}
			}
			sb.WriteByte('x')
		case '0', '1', '2', '3', '4', '5', '6', '7':
			end := i + 1
			for end < len(s) && end < i+3 && s[end] >= '0' && s[end] <= '7' {
				end++
			}
			if v, err := strconv.ParseUint(s[i:end], 8, 8); err == nil {
				sb.WriteByte(byte(v))
				i = end - 1
				continue
			}
			sb.WriteByte(s[i])
		default:
			sb.WriteByte(s[i])
		}
	}
	return sb.String()
}

type astPathCandidate struct {
	rawPath    string
	isRedirect bool
}

const maxASTPathRecursionDepth = 3

var embeddedPathOrURLPattern = regexp.MustCompile(
	`[a-zA-Z][a-zA-Z0-9+.-]*://[^\s'"` + "`" + `(),;]+|~/[^\s'"` + "`" + `(),;]+|/[^\s'"` + "`" + `(),;]+`,
)

// extractASTPathCandidates parses command with mvdan.cc/sh/v3/syntax (Bash)
// and returns normalized path-like word literals from CallExpr args/assigns,
// WordIter items, TestClause expressions, Redirect targets, unmasked heredoc
// bodies, and inline code interpreter scripts. Returns ok=false if parsing fails.
func extractASTPathCandidates(command string) ([]astPathCandidate, bool) {
	trimmed := strings.TrimSpace(command)
	if trimmed == "" {
		return nil, true
	}

	prog, ok := parseBashAST(command)
	if !ok {
		return nil, false
	}
	return extractASTPathCandidatesFromAST(command, prog, 0), true
}

func extractASTPathCandidatesFromAST(source string, prog *syntax.File, depth int) []astPathCandidate {
	if prog == nil {
		return nil
	}
	var candidates []astPathCandidate
	appendWord := func(w *syntax.Word, isRedirect bool) {
		if w == nil {
			return
		}
		word := normalizeASTWord(w)
		if cand, ok := normalizeWordPathCandidate(word); ok {
			candidates = append(candidates, astPathCandidate{rawPath: cand, isRedirect: isRedirect})
		}
	}
	appendCodeText := func(exe, code string) {
		if strings.TrimSpace(code) == "" {
			return
		}
		if _, isShell := shellInterpreters[exe]; isShell && depth < maxASTPathRecursionDepth {
			if subProg, ok := parseBashAST(code); ok {
				candidates = append(candidates, extractASTPathCandidatesFromAST(code, subProg, depth+1)...)
				return
			}
		}
		candidates = append(candidates, scanEmbeddedPathTokens(code)...)
	}

	syntax.Walk(prog, func(node syntax.Node) bool {
		switch n := node.(type) {
		case *syntax.CallExpr:
			for _, assign := range n.Assigns {
				if assign != nil {
					appendWord(assign.Value, false)
				}
			}
			words := make([]string, 0, len(n.Args))
			for _, arg := range n.Args {
				words = append(words, normalizeASTWord(arg))
			}
			if len(words) == 0 {
				return true
			}
			exe := strings.ToLower(filepath.Base(words[0]))
			args := words[1:]

			// Always inspect the executable itself (e.g. /outside/bin).
			if cand, ok := normalizeWordPathCandidate(words[0]); ok {
				candidates = append(candidates, astPathCandidate{rawPath: cand})
			}

			// Handle inline scripts for shell and code interpreters instead of
			// treating multi-word code strings as single relative filenames.
			if _, isShell := shellInterpreters[exe]; isShell {
				if code, ok := shellInlineCommand(args); ok {
					appendCodeText(exe, code)
				}
			} else if exe == "python" || exe == "python3" {
				if code, ok := pythonInlineEvalCode(args); ok {
					appendCodeText(exe, code)
				}
			} else if exe == "node" {
				if _, code, ok := nodeInlineEvalInfo(args); ok {
					appendCodeText(exe, code)
				}
			} else if exe == "eval" {
				for _, a := range args {
					appendCodeText("sh", a)
				}
			} else if exe == "perl" || exe == "ruby" || exe == "php" {
				for i := 0; i < len(args); i++ {
					if args[i] == "--" {
						break
					}
					if args[i] == "-e" || args[i] == "-r" {
						if i+1 < len(args) {
							appendCodeText(exe, args[i+1])
							i++
						}
					} else if !strings.HasPrefix(args[i], "-") {
						break
					}
				}
			} else if exe == "awk" || exe == "gawk" || exe == "mawk" {
				sawProg := false
				for i := 0; i < len(args); i++ {
					a := args[i]
					if a == "--" {
						break
					}
					if a == "-f" || a == "-F" || a == "-v" {
						i++
						continue
					}
					if strings.HasPrefix(a, "-") {
						continue
					}
					if !sawProg {
						sawProg = true
						appendCodeText(exe, a)
						continue
					}
					if cand, ok := normalizeWordPathCandidate(a); ok {
						candidates = append(candidates, astPathCandidate{rawPath: cand})
					}
				}
				return true
			}

			for _, w := range args {
				if cand, ok := normalizeWordPathCandidate(w); ok {
					candidates = append(candidates, astPathCandidate{rawPath: cand})
				}
			}
		case *syntax.WordIter:
			for _, item := range n.Items {
				appendWord(item, false)
			}
		case *syntax.UnaryTest:
			if w, ok := n.X.(*syntax.Word); ok {
				appendWord(w, false)
			}
		case *syntax.BinaryTest:
			if w, ok := n.X.(*syntax.Word); ok {
				appendWord(w, false)
			}
			if w, ok := n.Y.(*syntax.Word); ok {
				appendWord(w, false)
			}
		case *syntax.Redirect:
			if n.Op == syntax.Hdoc || n.Op == syntax.DashHdoc {
				if n.Hdoc != nil {
					body := heredocBodyText(source, n.Hdoc)
					if body != "" && strings.TrimSpace(body) != "[quoted heredoc omitted]" {
						candidates = append(candidates, scanEmbeddedPathTokens(body)...)
					}
				}
				return true
			}
			appendWord(n.Word, true)
		}
		return true
	})
	return candidates
}

func heredocBodyText(source string, hdoc *syntax.Word) string {
	if hdoc == nil {
		return ""
	}
	if source != "" {
		start := int(hdoc.Pos().Offset())
		end := int(hdoc.End().Offset())
		if start >= 0 && end > start && end <= len(source) {
			return source[start:end]
		}
	}
	return normalizeASTWord(hdoc)
}

func scanEmbeddedPathTokens(text string) []astPathCandidate {
	indices := embeddedPathOrURLPattern.FindAllStringIndex(text, -1)
	if len(indices) == 0 {
		return nil
	}
	out := make([]astPathCandidate, 0, len(indices))
	for _, loc := range indices {
		raw := strings.TrimRight(text[loc[0]:loc[1]], ";,)]}|&<>")
		if raw == "" {
			continue
		}
		if strings.Contains(raw, "://") {
			if strings.HasPrefix(raw, "file://") {
				rest := strings.TrimPrefix(raw, "file://")
				if strings.HasPrefix(rest, "localhost/") {
					rest = strings.TrimPrefix(rest, "localhost")
				}
				if rest != "" {
					out = append(out, astPathCandidate{rawPath: rest})
				}
			}
			// Skip http://, https://, and other non-file URI schemes.
			continue
		}
		if raw[0] == '/' && loc[0] > 0 {
			prev := text[loc[0]-1]
			if isEmbeddedWordChar(prev) {
				// Skip arithmetic division (10/2), regex separators, and relative segments.
				continue
			}
		}
		if raw[0] == '~' && loc[0] > 0 {
			prev := text[loc[0]-1]
			if isEmbeddedWordChar(prev) {
				continue
			}
		}
		out = append(out, astPathCandidate{rawPath: raw})
	}
	return out
}

func isEmbeddedWordChar(b byte) bool {
	return (b >= 'a' && b <= 'z') ||
		(b >= 'A' && b <= 'Z') ||
		(b >= '0' && b <= '9') ||
		b == '_' || b == '.'
}

func normalizeWordPathCandidate(word string) (string, bool) {
	w := strings.TrimSpace(word)
	if w == "" {
		return "", false
	}
	if eq := strings.IndexByte(w, '='); eq > 0 && strings.HasPrefix(w[:eq], "-") {
		w = strings.TrimSpace(w[eq+1:])
	} else if strings.HasPrefix(w, "-") && !strings.HasPrefix(w, "--") {
		if idx := strings.IndexByte(w, '/'); idx > 0 {
			w = w[idx:]
		}
	}
	if w == "" {
		return "", false
	}
	if strings.HasPrefix(w, "file://") {
		rest := strings.TrimPrefix(w, "file://")
		if strings.HasPrefix(rest, "localhost/") {
			rest = strings.TrimPrefix(rest, "localhost")
		}
		if rest != "" {
			return rest, true
		}
	}
	if strings.HasPrefix(w, "/") || strings.HasPrefix(w, "~/") || strings.HasPrefix(w, "./") || strings.HasPrefix(w, "../") {
		return w, true
	}
	if strings.Contains(w, "/") && !strings.Contains(w, "://") && !strings.ContainsAny(w, " \t\r\n") {
		return w, true
	}
	return "", false
}
