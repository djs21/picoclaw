# workspace-ttl-cleanup Specification

## Purpose

Automatically prune aged temporary files under `<workspace>/tmp/` and `<workspace>/.artifacts/`.

## ADDED Requirements

### Requirement: Age-based directory pruning
`PruneDirByAge` SHALL delete regular files older than `maxAge` and remove emptied subdirectories while leaving the root directory intact.

#### Scenario: Stale files removed, fresh files preserved
- **WHEN** a directory contains a file older than `maxAge` and a fresh file
- **THEN** only the stale file is deleted and the root directory still exists
