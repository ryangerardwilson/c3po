## Why

c3po is a CLI that agents are asked to use. Nothing stops an agent from not using it: an agent can edit a repo file with `sed -i`, start another agent with a bare `claude`, or type into a tmux pane that runs as the operator. The `c3po ast hook` deny is a setting inside the agent's reach, so it is the weakest lever. Two agents in one checkout also see each other's half-finished edits, so a test can pass or fail for the wrong reason. The design note "c3po as an unshakeable harness" (8 December 2026) answers this by making c3po the harness runtime: the only path by which an agent can change anything on the machine. Nothing in that note is built.

## What Changes

- `c3po claude`, `c3po codex`, and `c3po grok` (the launcher) become the only way an agent starts. PATH shims make the bare names resolve to them. An agent started outside the launcher does not receive credentials.
- A broker outside the sandbox is the only writer of a session worktree. Inside the sandbox the worktree is read-only, under confinement the agent process cannot drop. A direct edit of a repo file from inside the sandbox fails. That failure is the proof of slice 1.
- `c3po ast patch`, `create`, `append`, `delete`, `move`, and `apply` inside a sandbox are client requests. The broker performs the hash checks, the complexity gate, and the write. The living spec for those commands lives only under `ast/openspec/specs/file-boundary/`, so that delta is in `ast/openspec/changes/adopt-harness-runtime/specs/file-boundary/spec.md`, beside it, and is not repeated here.
- Each launch opens one Session with its own git worktree, scratch directory, and build directory. On exit the broker reconciles the worktree and flags a bypass.
- Child sessions are created by the broker, never wider than their parent in what it grants, within spawn limits. Merging a child branch is a Step verified on the merged result.
- tmux, the systemd user bus, D-Bus, the Docker socket, the SSH agent, and the Wayland socket are not visible inside a sandbox.
- Native agent hooks fail early with a message that names the c3po command. They are not the enforcement.
- Session, Step, Check, and Lease rows are added to c3po's sqlite store, tagged by session, and nebula keep keeps backing that file up. Probability and trust are derived and never stored.

## Capabilities

### New Capabilities

- `harness-runtime`: the launcher, the broker, Sessions, child sessions, Leases, the records the broker writes, and what an agent can and cannot reach.

### Modified Capabilities

- `file-boundary` (in `ast/openspec`): `c3po ast patch`, `create`, `append`, `delete`, `move`, and `apply` inside a sandbox are broker requests.

## Scope

This change states the contract, not the kernel mechanism. It does not choose Landlock or bubblewrap. It does not pick spawn limit numbers, survival-rate budgets, hostname lists, or signing commands. Network stays open and commits stay unsigned until later slices. The separate harness repository the note assumes is an open decision and is not created. The other Apps align in their own changes: tesseract `restore-agent-sessions-through-c3po`, nebula `back-harness-credentials-and-leases`, and r2d2 `save-skills-through-c3po`.

## Impact

Agents stop starting from a bare binary once the shims are installed; an agent started any other way is logged out. Repo writes from inside a sandbox go only through the broker, so `c3po ast` write commands need the broker running. `$XDG_RUNTIME_DIR/c3po/c3po.sqlite` gains tables and keeps its name, its backup `s3://backups/c3po.sqlite`, and `nebula keep mark c3po`. The existing tables are unchanged. Rollback is removing the shims and starting agents as today.
