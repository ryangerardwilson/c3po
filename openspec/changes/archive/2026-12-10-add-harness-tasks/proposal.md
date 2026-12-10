## Why

A peer often wants another peer to do something, not just know something. If the ask entered the recipient's conversation, the recipient would stop its own work. A task should run beside the recipient, in a Session the broker opens under it, and come back as a report.

## What Changes

- `c3po harness send <session> <position> task` along a link that allows tasks. The broker records the message, opens a child Session under the recipient's open Session, branched from the recipient's worktree, and runs the recipient's own agent there headless with the message as its prompt. The child has no pane and is not a peer.
- `harness_assignment` ties the task message to its child Session (each unique). The assignment is a `spawn` Step on the recipient's Session and counts against its fan-out and budget.
- The recipient's pane gets one line; its conversation is untouched.
- When the child closes, the broker reconciles, runs the closing checks, and sends the sender a reply report with the checks and the tail of the child's output. The recipient's pane gets a line naming `c3po harness merge <child>`, which merges through the broker when the recipient wants the work.
- A Session opened for a task sends reports but not tasks.
- Each agent profile gains the arguments that run it headless with a prompt (`task_args`, overridable in the harness config).

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `harness-peers`: tasks, assignments, and the reply report.

## Impact

- Code: `harness/assignment.go`, `harness/message.go`, `harness/profile.go`, `harness/command.go`, `internal/sqlxdb/migrate.go`.
- Data: migration 18 `harness-assignments`. Rollback: the previous binary ignores it.
- Migration: part of the minor bump to 1.1.0.
