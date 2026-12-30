# native-grep-search Specification

## Purpose

Provide a lean pure-Go `grep_search` builtin tool returning compact `path:LINE: content` matches to replace excess `exec grep`/`rg` invocations.

## ADDED Requirements

### Requirement: Pure-Go regex search honoring workspace boundaries
`grep_search` SHALL search UTF-8 text files under the target path using Go `regexp`, skipping `.git`, `node_modules`, `.cache`, binary files, and secret paths, and formatting matches as `path:LINE: content`.

#### Scenario: Matching lines returned with line numbers
- **WHEN** `grep_search` runs with a regex pattern inside a workspace containing matching and binary files
- **THEN** matching text lines are returned as `path:LINE: content` and binary/`.git` files are skipped
