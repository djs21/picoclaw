# Project Instructions

## Purpose
orcflow orchestration artifacts for this repo: committed authority
(`.orcflow/policy.yaml`), the bead plan (`workflow/<scope>.yaml`), and the order
templates sent to worker panes (`workflow/orders/`).

## Ownership
Parent: root `AGENTS.md` (root owns sbeads task tracking and the orc contract
block). This doc owns `.orcflow/policy.yaml`, `.orcflow/local.yaml`,
`workflow/*.yaml`, and `workflow/orders/`.

## Local Contracts
- `policy.yaml` is committed authority; it can never be widened by
  `.orcflow/local.yaml`, which may only set `placement`, `wait`, `log`, `paths`.
- `vcs.commit_by` and `authority.close` grant commit/close to the orc only
  (`orc` / `orcflow` + `autonomy: true`). Workers implement, verify, and report a
  diff plus a suggested commit subject; they never run `git commit` or
  `sbeads close`. `vcs.push_by` stays `none`.
- Placement targets the four Antigravity profiles, one Herdr tab per role in the
  `picoclaw` workspace: `agy-picoclaw` (default), `agyl-picoclaw` (go),
  `agys-picoclaw` (docs), `agyu-picoclaw` (review). Never give a role its own
  workspace: scope == workspace label, so a second workspace changes the scope
  and breaks `orcmail`/`orcflow` addressing.
- One workflow phase = one reviewable slice; one bead = one atomic commit worth
  of work. Every bead referenced in the workflow must exist in sbeads and have a
  matching `workflow/orders/<bead>.md`.
- `acceptance` in a step is either a command (contains a space, run without a
  shell) or a path that must exist. Keep it to a single command; `&&`, pipes and
  globs are not available.
- Approval and permission dialogs in panes the orc spawned are answered by the
  orc/orchestrator, not by the human: dismiss banners with `herdr agent
  send-keys <name> esc`, confirm a startup screen with `enter`, and pick the
  narrowest grant the dialog offers. This covers the Antigravity trust prompt,
  tool-permission prompts, and update banners. Ask the human only when the dialog
  appears in a pane the orc did not create, or when it asks for something the
  policy does not grant (push, commit grants for a worker, credential entry).
- `orcflow`'s AGENTS.md block generator reads `vcs.allow_push` for its push
  prohibition, but the schema puts `allow_push` under `authority`. The generated
  block therefore keeps saying `jangan push` even with `vcs.push_by: orc`; the
  policy file and this doc are authoritative: only the orc pushes.
- Before sending a new order to a worker whose previous bead already reported,
  send `/clear` to that agent so it starts the bead with a fresh view instead of
  stale prior-bead context. Never clear a worker mid-bead. Status lives in the
  worktree, the tracker and the order file, so a cleared agent can resume from
  those alone.

## Work Guidance
- Validate before running: `orcflow plan --scope picoclaw` must exit 0, and
  `orcflow doctor` must report `ORCFLOW SIAP`.
- `orcflow` parses `--as worker` as another positional argument, so the root
  positional must come first: `orcflow next . --as worker`. `orcflow next` alone
  is the orc directive.
- Solo pane (one agent is both orc and worker): use `orcflow next . --as worker`.
  Do not override placement in `.orcflow/local.yaml` just to avoid spawning a
  worker; keep the committed profile roles visible so a missing role is reported
  as a missing role.
- Start a worker role in its own tab (`agyl` shown; repeat per profile):

  ```bash
  herdr tab create --workspace <ws> --cwd /home/djs/project/picoclaw \
    --label agyl --env ORCMAIL_SCOPE=picoclaw
  herdr pane run <pane> orcinit agent --bin agyl --manifest agy picoclaw --name agyl
  ```

  `orcinit` then writes the brief, keeps the AGENTS contract, and execs the
  profile wrapper in place. Verify with `herdr agent list` (expect
  `agyl-picoclaw`) and `orcflow next` (expect `role=agyl-picoclaw`).
- First launch of a profile in this project stops at the Antigravity trust dialog
  ("Do you trust the contents of this project?"). That is an approval UI: a
  human answers it in that tab, and only then can the agent take work. The role
  name is already registered while blocked, so `orcflow next` will target it and
  `orcmail order` will refuse until it is idle.
- Profile wrappers are nlauncher homes: `agy` is the plain binary while
  `agyu`/`agys`/`agyl` keep separate `~/.config`, `~/.cache`, and `~/.local/share`
  under `~/kontainer-config/<profile>`, so each is an independent Antigravity
  session. Do not point two roles at the same profile.
- Run state (`.orcflow/run-*.json`, `*.lock`, `*.sock`, `local.yaml`) is
  gitignored; never commit it. `state` is a gitignored symlink to the bridge
  repo's mailbox (`herdr-orc-bridge/state`), because `orcflow` looks for reports
  under `<repo>/state/inbox/<scope>` while `orcmail` writes them in the bridge.
- `orcflow` discovers a finished bead only through a line `BEAD: <id>` inside the
  inbox message, so every order template must require it as the first line of the
  report body. A report without it looks like a bead that never reported.
- Verification runs the step's `acceptance` command in the **main checkout**, so
  the orc merges the worker's worktree branch before `orcflow run` reaches the
  verify step. `orcflow` never commits; the orc commits on the bead branch, merges
  with `--no-ff`, then lets `orcflow` verify and close.
- A report with a `BEAD:` line makes `orcflow` verify that bead on its next step,
  and acceptance can pass on `main` even when the branch is not merged (the new
  tests simply do not exist yet). Treat `merged == verified`: never leave a
  report unmerged when running orcflow. If a bead is closed this way, reopen it,
  merge, re-run acceptance, then close again so the audit trail stays honest.
- Use `orcflow run --max-steps N` as a bounded dispatcher/verifier. An unbounded
  run blocks on the mailbox socket until a report or the stall budget expires.

## Verification
`orcflow doctor`
`orcflow plan --scope picoclaw`
`orcflow status --audit`

## Child DOX Index
(none)
