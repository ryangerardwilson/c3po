## Why

A task Session's agent can write its whole patch into its own scratch and then die. Its broker socket goes with it, so it can no longer run `c3po ast`, and its worktree stays a clean `c3po/<id>` with nothing committed. The Session that requested the task has no way to finish it:

- `c3po ast apply` from the requester is refused by the broker, because the path is outside the requester's worktree.
- The refusal names `c3po harness task`, but a new task means a new worktree and a new branch. It does not apply the diff that is already in the finished task's scratch.
- A shell copy is the same kind of write. The sandbox does not own that checkout, and the repo is under `c3po ast`.
- `c3po harness land` fast-forwards a checkout to a committed task branch. It does not apply an uncommitted diff, and here nothing is committed.

## What Changes

- Add `c3po harness apply --session <id> <diff>`, run from inside the Session that requested the task. The broker, outside the sandbox, runs `c3po ast apply` on that diff in the task's worktree and nowhere else. The requester's sandbox still cannot write that worktree.
- The broker refuses, with a refused Step, and writes nothing, when:
  - the caller did not request the task;
  - the task is read-only;
  - a Session holds the repo's writer Lease;
  - the diff is not a regular file inside the task's scratch;
  - the diff names a path outside the task's worktree, or the worktree's `.git`.
- The broker holds the repo's writer Lease only while the apply runs, and releases it before it returns, on failure too. It does not commit, push, land, or open a Session.
- The apply is a Step on the requester and on the task. Its lever is reversible: the broker wrote the task's worktree and did not judge the content. The new broker operation is in `opLevers`.
- When a write is refused because its path is inside the worktree of a task this Session requested, the refusal names `c3po harness apply --session <id> <diff>` instead of `c3po harness task`. Any other repo is still named with `c3po harness task`.
- The agent prompt gets one sentence about this.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `harness-runtime`: a requester can have the broker apply a task's finished diff in the task's worktree.

## Impact

- Code: `harness/taskapply.go` (new), `harness/broker.go`, `harness/levers.go`, `harness/command.go`, `harness/prompt.go`, `README.md`.
- Tests: `harness/taskapply_test.go`.
- A Session that is already running keeps the broker it started with until it is restarted.
