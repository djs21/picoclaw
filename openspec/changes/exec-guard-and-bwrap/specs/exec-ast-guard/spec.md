## ADDED Requirements

### Requirement: Conservative quoted heredoc masking
`maskSafeQuotedHeredocsAST` SHALL replace quoted heredoc bodies (`<<'EOF'`, `<<"EOF"`, `<<\EOF`) before `defaultDenyPatterns` only when the statement consumer is a pure data tool (`cat`, `tee`, `grep`, `rg`, `head`, `tail`, `wc`, `jq`, `sed`, `tr`, `cut`, `sort`, `uniq`) without unsafe flags (`sort --compress-program`, `rg --pre`, relative binary paths, or `sed` `-f`/`e`/`w` flags/commands), evaluated across the entire pipeline as a single unit and never recursing into command substitutions.

#### Scenario: Pure data consumer heredoc is masked
- **WHEN** `cat <<'EOF' > notes.md` contains `rm -rf /tmp/x` or `$(whoami)` in its body
- **THEN** `guardCommand` masks the heredoc body and allows the command

#### Scenario: Code consumer heredoc and unsafe pipeline remain inspected
- **WHEN** `python3 <<'EOF'` or `cat <<'EOF' | bash` contains `rm -rf /tmp/x` in its body
- **THEN** the heredoc body remains unmasked and `guardCommand` blocks it

### Requirement: Inline eval risk elevation
`ClassifyShellCommandAST` SHALL classify `python`/`python3` inline execution (`-c`, combined short flags such as `-uc`/`-Bc`, and heredocs) and `node` inline execution (`-e`, `--eval`, `--eval=`, `-p`, `--print`, `--print=`, combined short flags such as `-pe`, and heredocs) as `RiskUnknown` while stopping option scanning at positional script arguments, Python `-m`, or Node `-r` so script-file invocations (`python3 script.py -c config.toml`, `node app.js -e prod`) stay `RiskSafe`.

#### Scenario: Inline python3 -c requires approval policy
- **WHEN** `ClassifyShellCommandAST("python3 -c 'print(1)'")` or `ClassifyShellCommandAST("python3 -uc 'print(1)'")` is called
- **THEN** `Risk` is `RiskUnknown` and `Executable` is `"python3"`

#### Scenario: Script arguments stay safe
- **WHEN** `ClassifyShellCommandAST("python3 script.py -c config.toml")` is called
- **THEN** `Risk` is `RiskSafe`

### Requirement: Unconditional hardline and self-protection deny rules
`hardlineDenyPatterns` (including `rm -rf /*`, `rm -r -f /`, `rm --recursive --force /`) and `selfProtectionHardlinePatterns` (including `${HOME}/.picoclaw`) SHALL run in `guardCommand` even when `enable_deny_patterns` is `false` or `custom_allow_patterns` is permissive, while `customDenyPatterns` SHALL continue running on the raw command string and `defaultDenyPatterns` plus AST `eval`/shell-sink checks SHALL block pipe-to-shell and `eval` invocations (including `write`/`send-keys` and `unknown_command_policy: "allow"`) without blocking prose like `echo "eval is fine in prose"`.

#### Scenario: Fork bomb and root deletion blocked even with enable_deny_patterns=false
- **WHEN** `EnableDenyPatterns` is `false` and `CustomAllowPatterns` is `[".*"]`
- **THEN** `guardCommand` still blocks `:(){ :|:& };:`, `rm -rf /*`, `rm -r -f /`, and `rm -rf ${HOME}/.picoclaw`

### Requirement: AST-first workspace path guard
On Unix, when Bash AST parsing succeeds, `guardCommand` SHALL parse once (re-parsing only when heredoc masking changes the string) and validate workspace path containment across `CallExpr.Args`/`Assigns`, `WordIter`, `TestClause`, redirects (including `file://` and `file://localhost/` URIs), unmasked heredoc bodies, recursive shell `-c` scripts, and embedded path scans inside code-interpreter args without falsely blocking `jq` filter literals or non-local printf URL templates. On Windows, `expandWindowsPaths` SHALL expand `~`, `$env:VAR`, and `%VAR%` on `maskedCmd` before regex path scanning.

#### Scenario: Quote-spliced and interpreter-wrapped outside paths are blocked
- **WHEN** `guardCommand` evaluates `cat /e""tc/pa\sswd`, `sh -c 'cat /etc/passwd'`, `python3 -c "open('/etc/passwd').read()"`, or `P=/etc/passwd; cat "$P"` with `restrictToWorkspace=true`
- **THEN** the command is blocked as a path outside the working directory

### Requirement: Conditional dedicated-file-tools hint
`ExecTool.Description()` SHALL append a hint at the end naming enabled dedicated file tools (`read_file`, `edit_file`, `grep_search`) when configured.

#### Scenario: Default config appends file-tools hint
- **WHEN** `NewExecToolWithConfig` is initialized with default config
- **THEN** `ExecTool.Description()` ends with a hint mentioning `read_file`, `edit_file`, and `grep_search`
