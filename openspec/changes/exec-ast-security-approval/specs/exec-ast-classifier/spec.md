# exec-ast-classifier Specification

## Purpose

Classify foreground `exec` shell commands using a single-parse `mvdan.cc/sh/v3` AST walker with obfuscation normalization instead of relying solely on raw string regexes.

## ADDED Requirements

### Requirement: Single-parse shell AST risk classification
The system SHALL parse shell commands with `mvdan.cc/sh/v3/syntax` (Bash variant) and classify the command into `RiskSafe`, `RiskUnknown`, `RiskHighRisk`, or `RiskBlocked`.

#### Scenario: Safe inspection command inside workspace
- **WHEN** a command contains only safe read-only or standard dev invocations with all paths inside `workspaceRoot` or `allowedPathPatterns`
- **THEN** the classifier returns `RiskSafe`

#### Scenario: Unparsable shell syntax fails safe
- **WHEN** `mvdan.cc/sh/v3/syntax` returns a parse error
- **THEN** the classifier returns `RiskUnknown` (never `RiskSafe`)

#### Scenario: Catastrophic command always blocked
- **WHEN** a command contains `rm -rf /`, `mkfs`, `dd if=`, fork bomb, `shutdown`/`reboot`/`poweroff`, or a `custom_deny_patterns` match
- **THEN** the classifier returns `RiskBlocked`

### Requirement: Obfuscation normalization before classification
The classifier SHALL normalize ANSI-C quoting (`$'...'`), unnecessary backslash escapes in paths (e.g. `\/etc\/passwd`), and flag `$IFS`-based command splitting before matching rules.

#### Scenario: Escaped path traversal normalized
- **WHEN** a command references `\/etc\/passwd` or `$'\x2fetc\x2fpasswd'`
- **THEN** the normalized path is evaluated against workspace containment and risk rules
