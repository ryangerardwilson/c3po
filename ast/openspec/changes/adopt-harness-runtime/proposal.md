## Why

The root change `openspec/changes/adopt-harness-runtime` makes c3po the harness runtime: inside an agent's sandbox the session worktree is read-only and a broker outside the sandbox is its only writer. The living spec for `c3po ast patch` is `ast/openspec/specs/file-boundary/spec.md`, so the patch part of that change sits here, beside it. The proposal, design, open questions, and tasks are in the root change and are not repeated.

## What Changes

- Inside a harness sandbox, `c3po ast patch` is a client request to the broker. The broker performs the hash check, the cyclomatic gate, and the write, with the same outcomes as today.
- Outside a sandbox, `c3po ast patch` is unchanged.

## Non-goals

- The other write commands (`create`, `append`, `delete`, `move`, `apply`). They follow later.
- The confinement mechanism, and any change to the global config or to `agent-hook`.

## Capabilities

### Modified Capabilities

- `file-boundary`: a patch inside a sandbox is a broker request.

## Impact

`c3po ast patch` inside a sandbox needs the Session's broker. Exit codes, output, and hash rules stay the same.
