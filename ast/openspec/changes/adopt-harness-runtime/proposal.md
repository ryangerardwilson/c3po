## Why

The root change `openspec/changes/adopt-harness-runtime` makes c3po the harness runtime: inside an agent's sandbox the session worktree is read-only and a broker outside the sandbox is its only writer. The living spec for the `c3po ast` write commands is `ast/openspec/specs/file-boundary/spec.md`, so their part of that change sits here, beside it. The proposal, design, open questions, and tasks are in the root change and are not repeated.

## What Changes

- Inside a harness sandbox, `c3po ast patch` is a client request to the broker. The broker performs the hash check, the cyclomatic gate, and the write, with the same outcomes as today.
- Inside a harness sandbox, `c3po ast create`, `append`, `delete`, `move`, and `apply` are client requests to the broker on the same path as patch. Each request runs only the operation it names. The broker performs the hash checks, `--expect-absent`, the cyclomatic gate, and the write, with the same outcomes as today, and writes only inside the Session's worktree.
- Outside a sandbox, every write command is unchanged.

## Non-goals

- The confinement mechanism, and any change to the global config or to `agent-hook`.

## Capabilities

### Modified Capabilities

- `file-boundary`: a patch inside a sandbox is a broker request, and so are create, append, delete, move, and apply.

## Impact

`c3po ast patch`, `create`, `append`, `delete`, `move`, and `apply` inside a sandbox need the Session's broker. Exit codes, output, and hash rules stay the same.
