## Why

A failed task was silent. When the runner could not start, the message stood with an open child and nobody was told. When the child exited without doing anything, the sender got the same reply as for finished work, and nothing said it failed.

## What Changes

- When the broker cannot start the runner, it ends the child and sends the sender a report in reply to the task that starts `task <id> failed:` and names the cause. The send exits non-zero and says the failure report is in the sender's inbox.
- When a child exits without the broker doing anything for it (no executed Step other than its closing checks) and either exits non-zero or prints no summary, the reply is a failure report, `task <id> failed: child <id> exited <code> without doing work`, with the output tail. The sender's pane gets `task <id> failed`, and the recipient's pane gets `nothing to merge` instead of the merge line.
- A child that did work, or exited 0 with a summary, replies as before.

## Impact

- `harness/assignment.go` (`sendTask`, `runAssignment`, `didWork`, `failTask`).
- Spec `harness-peers`: ADDED "A task that did no work reports its failure".
- Migration: none. c3po takes a minor bump with the rest of this release.
