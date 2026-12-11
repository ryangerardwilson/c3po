## Why

The operator wants a harnessed grok to change `feat/add-sutradhar` in the wiom monorepo. The task is cut from that branch with `--base`, but the monorepo's checkout is on `digidesk-monthly-attendance`, which diverged from `feat/add-sutradhar` at `ad6d104`. `c3po harness land` only fast-forwards the checkout, so it correctly refuses, and the commit sits on `c3po/<id>` with nothing to move the branch the work belongs on. The checkout must not be switched off the operator's branch, and the sandbox must not gain `.git`.

## What Changes

- A Task records the local branch `c3po harness task --base` named, when it names one at the commit the worktree was cut from. A commit, tag, remote-tracking ref, expression, or no `--base` records none.
- `c3po harness land` keeps today's behavior when the checkout can fast-forward. When it cannot (detached, dirty, or diverged) and the task was cut from a branch, the broker fast-forwards that branch ref with `git update-ref`, outside the sandbox, and leaves the checkout's HEAD, index, and files alone. It refuses a base branch that is missing, checked out in a worktree still on disk, or not an ancestor of the task's branch. It does not rebase or force.
- When the base branch has an upstream on a remote whose head is an ancestor of the new tip, the broker fast-forward pushes that one branch. Otherwise it leaves the remote alone and says so; with no upstream it says nothing was pushed.
- The sandbox still cannot write the checkout's `.git`.
- The harness prompt gains one sentence: when the checkout cannot fast-forward, land moves the branch the task was cut from, and leaves the checkout on its own branch.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `harness-runtime`: land fast-forwards the branch a task was cut from when the checkout cannot fast-forward.
- `harness-peers`: the harness prompt says so.

## Impact

- Code: `harness/land.go`, `harness/session.go`, `harness/store.go`, `harness/publish.go`, `harness/rootsession.go`, `harness/command.go`, `harness/levers.go`, `harness/prompt.go`, `internal/sqlxdb/migrate.go`, `README.md`.
- Store: migration 25 rebuilds `harness_task` with a nullable `base_branch`.
- A caller that only used the checkout fast-forward sees the same result; land can now also move a base branch and push it. Version: minor.
