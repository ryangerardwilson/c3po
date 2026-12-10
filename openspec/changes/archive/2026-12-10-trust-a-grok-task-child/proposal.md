## Why

A Grok task child started in an untrusted folder. Grok folder trust was recorded for a top-level Session, a spawned child, and a repo task, but not on the task-message path. Grok asks before it works in an untrusted folder, and a headless child has nobody to answer, so the task did nothing.

## What Changes

- When the recipient's agent is Grok, the broker records the task child's worktree in `~/.grok/trusted_folders.toml` before it starts the runner. A failure to record it ends the child and fails the send before any message is stored.

## Impact

- `harness/assignment.go` (`sendTask`).
- Spec `harness-peers`: ADDED "A Grok task child starts in a trusted folder".
- Migration: none. c3po takes a minor bump with the rest of this release.
