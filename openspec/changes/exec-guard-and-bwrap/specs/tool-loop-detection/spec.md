## MODIFIED Requirements

### Requirement: Consecutive safety-block streak stop
`toolLoopDetector` SHALL stop the turn after 4 consecutive safety/policy/approval denials or 6 total denials inside the sliding window, classifying denials via typed `denialKind` and formatting `deniedToolStopMessage` with UTF-8 rune truncation.

#### Scenario: Repeated safety-guard rejection
- **WHEN** a tool returns `"Command blocked by safety guard"` 4 consecutive times (even when the blocked path contains `"approval"`)
- **THEN** the detector returns `loopActionStop` with `"To unblock:"` guidance mentioning `restrict_to_workspace`, `allow_read_paths`, `allow_write_paths`, and `deny patterns`

#### Scenario: Repeated approval denials stop turn
- **WHEN** tool calls return `"exec approval denied"`, `"exec approval timed out"`, or `"requires approval"` 4 consecutive times (or 6 times in the window)
- **THEN** the detector returns `loopActionStop` with clear `"To unblock:"` guidance for interactive approval, `unknown_command_policy`, or `custom_allow_patterns`
