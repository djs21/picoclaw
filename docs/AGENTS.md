# Project Instructions

## Purpose
Project documentation: `architecture`, `channels`, `design`, `guides`,
`migration`, `operations`, `project`, `reference`, `security`.

## Ownership
`docs/` and all `*.md` files beneath it. Root AGENTS.md references `docs/` for
cross-cutting changes (e.g. tool removal).

## Local Contracts
- Documentation is English-only: one canonical English file per document. Do not
  add localized variants (`<name>.<locale>.md`, `<name>_<locale>.md`) or
  locale-named subdirectories under `docs/`; `scripts/lint-docs.sh` rejects both.
- Directory type comes first: `docs/<type>/<name>.md`. Only `docs/README.md` and
  the DOX `docs/AGENTS.md` may sit directly under `docs/`.

## Work Guidance

- Config docs must match the JSON struct tags in `pkg/config` and the defaults in
  `pkg/config/defaults.go`; never document a default from memory.
- Verify environment variables through the actual config load path before
  documenting them. `LoadConfig` binds tagged fields with `env.Parse`; custom
  compatibility variables may use `os.LookupEnv`.
- Tool names in docs must match currently registered tools. Retired tools and
  their replacements are recorded in `applyToolState` in
  `web/backend/api/tools.go`; grep that switch before documenting a tool name.

## Verification
`scripts/lint-docs.sh` (runs from the git toplevel)

## Child DOX Index
(none)
