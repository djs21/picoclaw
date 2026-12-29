# telegram-nav-keyboards Specification

## Purpose

Provide paginated Telegram inline keyboards for `/list`, `/use`, and `/switch` without colliding with exec approval callbacks.

## ADDED Requirements

### Requirement: Disjoint `nav:` callback routing
Navigation inline keyboards SHALL use the `nav:` callback prefix and SHALL NOT interfere with `exec_ok:`, `exec_no:`, or `exec_al:` approval callbacks.

#### Scenario: Navigation pagination callback parsed cleanly
- **WHEN** a callback payload is `nav:skills:1` or `nav:models:2`
- **THEN** the navigation parser extracts the target view and 0-based page index
- **AND** `parseApprovalCallbackDecision` ignores it (`ok=false`)

### Requirement: Paginated skill and model keyboard builder
The keyboard builder SHALL slice skill/model lists into pages of 8 items with `Prev` / `Next` controls only when additional pages exist.

#### Scenario: Multi-page list shows Next and Prev appropriately
- **WHEN** a list has more than 8 items
- **THEN** page `0` includes `Next` (not `Prev`), middle pages include both, and the final page includes `Prev` (not `Next`)
