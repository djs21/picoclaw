# sliding-window-loop-detection Specification

## Purpose

Extend per-turn tool loop detection to catch non-consecutive repeated calls inside a sliding window and stop turns after repeated policy, approval, or safety denials.

## MODIFIED Requirements

### Requirement: Repeated exact tool-call detection
`toolLoopDetector` SHALL hash canonical tool name and sorted JSON arguments per turn across a bounded sliding window of the last 16 calls, warning at 3 occurrences and stopping the turn at 5 occurrences (even when non-consecutive).

#### Scenario: Alternating identical tool calls within window
- **WHEN** the same `(toolName, args)` signature appears 3 times inside the last 16 calls with different calls interleaved
- **THEN** the detector warns at count `3` and stops the turn at count `5`

### Requirement: Consecutive safety-block streak stop
`toolLoopDetector` SHALL stop the turn after 4 consecutive safety/policy/approval denials or 6 total denials inside the sliding window.

#### Scenario: Repeated approval denials stop turn
- **WHEN** tool calls return `"exec approval denied"` or `"Command blocked by safety guard"` 4 consecutive times (or 6 times in the window)
- **THEN** the detector returns `loopActionStop` with clear guidance to stop retrying
