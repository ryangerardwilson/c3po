## Why

The harness never removes what an ended Session leaves under its root: each `sessions/<id>/` keeps a git worktree, scratch, build, and shims; each `root-runs/<id>/` keeps its marker and summary; each `assignments/<message>.log` keeps a task's output. They pile up under `~/.local/state/c3po/harness` and keep worktrees registered in the operator's repositories long after anyone uses them.

## What Changes

- When a top-level harness Session starts, the broker sweeps its own root and removes what ended and went unused for 30 days. Unused means the later of the recorded end time and the path's modification time is older than 30 days. No timer is added.
- An ended Session's scratch and build directories are removed. Its worktree goes through `git worktree remove` without `--force`, and `sessions/<id>/` is removed only when that succeeded; a worktree with uncommitted or untracked work is kept.
- An ended root run's `root-runs/<id>/` and an ended task's `assignments/<message>.log` are removed.
- Kept: every open Session and any path holding or inside its worktree, scratch, or build; anything ended less than 30 days ago; any directory with no harness record; anything outside the harness root. `c3po mess` worktrees and their rules are unchanged.
- The sweep is safe to run twice: a path already gone is skipped, and a failure is printed and never stops the launch.

Non-goals: no new command, no `--force`, no change to `c3po mess`, no branch deletion.

## Capabilities

### New Capabilities

- `harness-cleanup`: the sweep of defunct harness directories.

### Modified Capabilities

None.

## Impact

- Code: `harness/sweep.go`, `harness/launch.go`, `harness/sweep_test.go`.
- Migration: minor version bump, 1.5.0 to 1.6.0. Automatic removal of ended, unused harness directories is new, and current commands still succeed.
