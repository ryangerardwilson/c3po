## Why

The runner was never reaped. The broker started `c3po harness __assignment` and released it without waiting, which left a zombie in the sender's launcher once the runner exited.

## What Changes

- The broker starts the runner and waits for it in a goroutine. The send still returns as soon as the runner has started and never waits for the child.

## Impact

- `harness/assignment.go` (`startAssignment`, `startReaped`).
- Spec `harness-peers`: ADDED "The broker reaps the task runner".
- Migration: none. c3po takes a minor bump with the rest of this release.
