## ADDED Requirements

### Requirement: Propagate loopActionStop finalContent on ToolControlBreak
When `ExecuteTools` returns `ToolControlBreak` due to `loopActionStop`, `turn_coord.go` SHALL propagate `exec.finalContent` (falling back to `ts.opts.DefaultResponse` if empty) to `pipeline.Finalize` rather than returning an empty assistant message.

#### Scenario: Safety block streak stops turn with non-empty explanation
- **WHEN** `toolLoopDetector` triggers `loopActionStop` after consecutive safety blocks
- **THEN** `runTurn` completes with `result.finalContent` containing the stop explanation and persists a non-empty assistant message in session history

#### Scenario: Repeat stop on ResponseHandled=true tool still delivers stop message
- **WHEN** `loopActionStop` triggers on a tool whose `ToolResult.ResponseHandled` is `true`
- **THEN** `pipeline_execute.go` sets `exec.allResponsesHandled = false` and `runTurn` delivers the loop-stop message

### Requirement: Mid-batch tool_call_id pairing on loopActionStop
When `loopActionStop` occurs mid-batch, `pipeline_execute.go` SHALL emit placeholder `"tool"` messages for all remaining `normalizedToolCalls[i+1:]` so `tool_call_id` pairing remains valid.

#### Scenario: Skipped trailing tool call receives placeholder message
- **WHEN** a 5-call batch stops at call 4 due to `loopActionStop`
- **THEN** session history contains a `"tool"` message with `ToolCallID` matching call 5

### Requirement: Structured deniedToolStopMessage with unblock hint
`toolLoopDetector.Record` SHALL classify denials via typed `denialKind` (so paths containing `"approval"` are not misclassified), truncate the last denial reason on UTF-8 rune boundaries, include the offending tool name and last denial reason, and provide a concrete `"To unblock:"` hint (naming `restrict_to_workspace`, `allow_read_paths`, `allow_write_paths`, and `deny patterns` for safety-guard stops).

#### Scenario: Sliding-window denial stop includes reason and unblock hint
- **WHEN** `windowDenialStopThreshold` is reached
- **THEN** the returned stop message names the latest denied tool, summarizes the last denial reason, and includes `"To unblock:"`
