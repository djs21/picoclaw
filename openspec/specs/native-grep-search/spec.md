# native-grep-search Specification

## Purpose
TBD - created by archiving change sandbox-grep-parallel-v090. Update Purpose after archive.
## Requirements
### Requirement: Pure-Go regex search honoring workspace boundaries
`grep_search` SHALL search UTF-8 text files under the target path using Go `regexp`, skipping `.git`, `node_modules`, `.cache`, binary files, and secret paths, and formatting matches as `path:LINE: content`.

#### Scenario: Matching lines returned with line numbers
- **WHEN** `grep_search` runs with a regex pattern inside a workspace containing matching and binary files
- **THEN** matching text lines are returned as `path:LINE: content` and binary/`.git` files are skipped

