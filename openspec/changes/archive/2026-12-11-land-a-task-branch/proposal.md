## Why

A task on tesseract committed its theme work and a version bump on `c3po/<id>`, and `tesseract apply theme` wrote the installed theme from that worktree. The checkout listed under `[[task]]` stayed on the older commit. A fast-forward from inside the Session died with `Permission denied` on `.git/ORIG_HEAD.lock`. That is the sandbox doing its job: other repos are read-only and the broker is the only git writer. But the broker only commits the task worktree, `c3po harness merge` merges a child into its parent's worktree, which is the requester's repo, and `c3po harness commit` does not merge. Nothing could move the checkout that owns the files to the branch that holds them.

## What Changes

- New broker command `c3po harness land --session <id>`, inside a Session, for a task that Session requested. The broker, outside the sandbox, runs `git merge --ff-only` in the checkout listed under `[[task]]` for the task's repo, to the head of the task's branch, with hooks off. It prints the checkout and the commit it moved to.
- It refuses, writing nothing, when the caller did not request the task, when the checkout is the task's own worktree, is detached, has uncommitted or untracked files, or cannot fast-forward. A dirty checkout's refusal names it and says the operator has uncommitted work there. It does not rebase, force, or push, and the task branch stays.
- The sandbox does not gain write access to that checkout's `.git`; a direct git command in the Session still fails.
- `land` is a Step action. The check constraint cannot be altered, so `harness_step` is rebuilt as migration 15 rebuilt it.
- The harness prompt gains one sentence: after a task is committed, `c3po harness land --session <id>` moves the repo's checkout to that branch when it is clean and can fast-forward; on a refusal, tell the operator and do not try to lock `.git`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `harness-runtime`: a requester lands a committed task branch on the repo's checkout through the broker.
- `harness-peers`: the harness prompt names `c3po harness land`.

## Impact

- Code: `harness/land.go`, `harness/broker.go`, `harness/command.go`, `harness/levers.go`, `harness/prompt.go`, `internal/sqlxdb/migrate.go`, `README.md`.
- Store: migration 24 rebuilds `harness_step` to take the action `land`.
- `c3po harness merge`, `commit`, and `push` are unchanged.
- Version: minor, a new command.
