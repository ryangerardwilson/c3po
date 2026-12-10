## Why

A sender had no command to ask how a task it sent is doing. The child's output went only into the reply, so until the child ended, and if it never replied, the sender saw nothing.

## What Changes

- `c3po harness tasks` inside a Session lists each task its peer sent, with the address, where it is now (waiting for its runner, running, finished with its exit status, failed and why, or ended with no report), and the child.
- `c3po harness tasks <id>` prints that task's child and branch, its state, the report to read, and the runner's output so far.
- The runner writes the child's output to its log, `assignments/<id>.log` under the broker's root, as well as into the reply.
- Nothing new is stored: the state is derived from the message, the assignment, the child Session, its report, the runner's start marker, and the log.

## Impact

- `harness/taskstatus.go` (new), `harness/assignment.go` (`runAssignment` writes the child's output to the log), `harness/broker.go`, `harness/command.go`, `harness/levers.go`.
- Spec `harness-peers`: ADDED "A sender sees how its tasks are doing".
- Migration: none. c3po takes a minor bump: `tasks` is a new command.
