# tool-loop-detection Specification

## Purpose

Stop runaway per-turn tool loops cleanly instead of exhausting `max_tool_iterations`.

## Requirements

### Requirement: Repeated exact tool-call detection
`toolLoopDetector` SHALL hash canonical tool name and sorted JSON arguments per turn, warning at 3 exact repeats and stopping the turn at 5 exact repeats.

#### Scenario: Consecutive identical tool calls
- **WHEN** the same tool and arguments repeat within a turn
- **THEN** the detector warns at count `3` and stops the turn at count `5`

### Requirement: Consecutive safety-block streak stop
`toolLoopDetector` SHALL stop the turn after 4 consecutive `Command blocked by safety guard` errors from the same tool.

#### Scenario: Repeated safety-guard rejection
- **WHEN** a tool returns `"Command blocked by safety guard"` 4 consecutive times
- **THEN** the detector returns `loopActionStop` with guidance mentioning `restrict_to_workspace`, `allow_read_paths`, `allow_write_paths`, and deny patterns
