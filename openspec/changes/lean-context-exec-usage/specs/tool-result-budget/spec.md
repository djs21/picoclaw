# tool-result-budget Specification

## Purpose

Bound inline tool outputs dynamically according to the active model's context window, spill oversized outputs to `<workspace>/.artifacts/`, and preserve both head and tail context for the model.

## ADDED Requirements

### Requirement: Model-aware inline output budget
The system SHALL compute a per-result inline byte limit and a per-turn inline target from the active model's context window, clamped to safe bounds so small models stay protected and large models are not flooded.

#### Scenario: Standard context window budget
- **WHEN** the active model context window is known
- **THEN** the per-result inline limit SHALL be ~15% of the context window clamped to `[4 KiB, 64 KiB]`
- **AND** the per-turn target SHALL be ~30% of the context window clamped to `[16 KiB, 131072 bytes]`

#### Scenario: Unknown context window fallback
- **WHEN** no model context window is attached to the tool execution context
- **THEN** the budget helper SHALL fall back to a deterministic conservative default within `[4 KiB, 64 KiB]`

### Requirement: Oversized output spills to workspace artifacts
When a tool result exceeds the active inline budget, the system SHALL save the full output to `<workspace>/.artifacts/` and return a head+tail truncated preview referencing the artifact path.

#### Scenario: Head+tail truncation with artifact reference
- **WHEN** foreground `exec` output exceeds the inline byte limit
- **THEN** the full stripped output is written to `<workspace>/.artifacts/<filename>` with restrictive file permissions
- **AND** the inline result contains the head portion, a truncation notice with byte/line counts and the relative artifact path, and the tail portion

#### Scenario: Artifact write failure degrades gracefully
- **WHEN** writing to `<workspace>/.artifacts/` fails
- **THEN** the tool call still returns the head+tail truncated output with a note that the full artifact could not be saved

### Requirement: Explicit config overrides
The system SHALL honor `tools.exec.max_output_chars` and `tools.read_file.max_lines` when configured to positive integers.

#### Scenario: `tools.exec.max_output_chars` caps exec output
- **WHEN** `tools.exec.max_output_chars` is set to a positive value smaller than the dynamic budget
- **THEN** foreground `exec` truncates and spills output against that smaller cap

#### Scenario: `tools.read_file.max_lines` sets default read limit
- **WHEN** `tools.read_file.max_lines` is set to a positive integer and a `read_file` call omits `max_lines`
- **THEN** `read_file` applies the configured default line cap
