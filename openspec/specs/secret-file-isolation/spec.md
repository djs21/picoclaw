# secret-file-isolation Specification

## Purpose
TBD - created by archiving change sandbox-grep-parallel-v090. Update Purpose after archive.
## Requirements
### Requirement: Known secret paths are denied at tool level
`IsSecretPath` SHALL identify `.picoclaw/config.json` (and `.bak*`), `.picoclaw/.security.yml`, `.ssh`, `.gnupg`, and `.aws` paths and refuse tool access.

#### Scenario: Credential files rejected
- **WHEN** a tool inspects `~/.picoclaw/config.json`, `~/.picoclaw/.security.yml`, `~/.ssh/id_ed25519`, `~/.gnupg/secring.gpg`, or `~/.aws/credentials`
- **THEN** `IsSecretPath` returns `true` and access is denied

#### Scenario: Normal workspace files unaffected
- **WHEN** a tool inspects `<workspace>/projects/app/main.go`
- **THEN** `IsSecretPath` returns `false`

