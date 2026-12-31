## ADDED Requirements

### Requirement: Conservative quoted heredoc masking
`maskSafeQuotedHeredocs` SHALL replace quoted heredoc bodies (`<<'EOF'`, `<<"EOF"`, `<<\EOF`) before `defaultDenyPatterns` only when the statement consumer is a pure data tool (`cat`, `tee`, `grep`, `rg`, `head`, `tail`, `wc`, `jq`, `sed`, `tr`, `cut`, `sort`, `uniq`) and all downstream pipe segments are safe data filters.

#### Scenario: Pure data consumer heredoc is masked
- **WHEN** `cat <<'EOF' > notes.md` contains `rm -rf /tmp/x` or `$(whoami)` in its body
- **THEN** `guardCommand` masks the heredoc body and allows the command

#### Scenario: Code consumer heredoc remains inspected
- **WHEN** `python3 <<'EOF'` contains `rm -rf /tmp/x` in its body
- **THEN** `maskSafeQuotedHeredocs` leaves the body unmasked and `guardCommand` blocks it

### Requirement: Inline eval risk elevation
`ClassifyShellCommandAST` SHALL classify `python`/`python3 -c` and `node -e`/`--eval`/`-p`/`--print` as `RiskUnknown` while keeping script-file invocations (`python3 script.py`, `node app.js`) as `RiskSafe`.

#### Scenario: Inline python3 -c requires approval policy
- **WHEN** `ClassifyShellCommandAST("python3 -c 'print(1)'")` is called
- **THEN** `Risk` is `RiskUnknown` and `Executable` is `"python3"`

### Requirement: Unconditional hardline and self-protection deny rules
`hardlineDenyPatterns` and `selfProtectionHardlinePatterns` SHALL run in `guardCommand` even when `enable_deny_patterns` is `false` or `custom_allow_patterns` is permissive, while `customDenyPatterns` SHALL continue running on the raw command string.

#### Scenario: Fork bomb blocked even with enable_deny_patterns=false
- **WHEN** `EnableDenyPatterns` is `false` and `CustomAllowPatterns` is `[".*"]`
- **THEN** `guardCommand` still blocks `:(){ :|:& };:` and `rm -rf ~/.picoclaw`

### Requirement: AST-first workspace path guard
On Unix, when Bash AST parsing succeeds, `guardCommand` SHALL validate workspace path containment using normalized AST words and redirect targets (including `file://` URIs), catching quote-spliced and ANSI-C obfuscated paths while avoiding regex splits inside web URLs.

#### Scenario: Quote-spliced outside path is blocked
- **WHEN** `guardCommand` evaluates `cat /e""tc/pa\sswd` with `restrictToWorkspace=true`
- **THEN** the command is blocked as a path outside the working directory

### Requirement: Conditional dedicated-file-tools hint
`ExecTool.Description()` SHALL append a hint at the end naming enabled dedicated file tools (`read_file`, `edit_file`, `grep_search`) when configured.

#### Scenario: Default config appends file-tools hint
- **WHEN** `NewExecToolWithConfig` is initialized with default config
- **THEN** `ExecTool.Description()` ends with a hint mentioning `read_file`, `edit_file`, and `grep_search`
