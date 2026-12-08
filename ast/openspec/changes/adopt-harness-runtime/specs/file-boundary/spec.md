## ADDED Requirements

### Requirement: Patch inside a sandbox is a broker request

When `c3po ast patch` runs inside a harness sandbox it SHALL be a client request to the Session's broker and MUST NOT write the file itself. The broker SHALL perform the hash check, the cyclomatic gate, and the write, under the same rules as the hash-guarded exact patch and the cyclomatic gate on a plain Go patch, and SHALL return the same output and exit status the command would give outside a sandbox. The broker SHALL write only inside the requesting Session's worktree and SHALL record the request as a Step with its Checks. When the broker cannot be reached, the command SHALL fail without writing. Outside a sandbox, `c3po ast patch` SHALL behave as it does today.

#### Scenario: A matching hash is written by the broker

- **GIVEN** an agent inside a sandbox and a worktree file with hash H
- **WHEN** it runs `c3po ast patch <file> --expect-hash H --old <a> --new <b>`
- **THEN** the broker SHALL write the replacement
- **AND** stdout SHALL report the new SHA-256
- **AND** the broker SHALL record a Step for the request

#### Scenario: A stale hash is refused by the broker

- **GIVEN** an agent inside a sandbox and a worktree file whose hash is not H
- **WHEN** it runs `c3po ast patch <file> --expect-hash H`
- **THEN** the file MUST remain unchanged
- **AND** the process SHALL exit 1
- **AND** the broker SHALL record a refused Step with one refused Check

#### Scenario: A gated patch is refused by the broker

- **GIVEN** an agent inside a sandbox
- **WHEN** a patch would raise a Go function to or above `max_cc`
- **THEN** the broker MUST NOT write the file
- **AND** the process SHALL exit 1

#### Scenario: A path outside the Session's worktree is refused

- **GIVEN** an agent inside a sandbox
- **WHEN** it asks to patch a file outside its Session's worktree
- **THEN** the broker MUST NOT write the file
- **AND** the process SHALL exit 1

#### Scenario: No broker, no write

- **GIVEN** an agent inside a sandbox whose broker cannot be reached
- **WHEN** it runs `c3po ast patch`
- **THEN** the command SHALL fail
- **AND** the file MUST remain unchanged

### Requirement: Every write command inside a sandbox is a broker request

When `c3po ast create`, `append`, `delete`, `move`, or `apply` runs inside a harness sandbox it SHALL be a client request to the Session's broker, on the same path as patch, and MUST NOT write any file itself, not even a temporary file beside the destination. The request SHALL name its operation, and the broker SHALL run only that operation: a request for one command whose arguments name another SHALL be refused without writing. Every flag that names a file the command reads, including `--from-file`, SHALL reach the broker as an absolute path resolved from the caller's directory, and standard input SHALL travel in the request when the command reads `--stdin`. The broker SHALL perform the `--expect-absent` and `--expect-hash` checks, the cyclomatic gate, and the write under the same rules as outside a sandbox, and SHALL return the same output and exit status. Each file the command names SHALL be inside the requesting Session's worktree; otherwise the broker SHALL refuse the request and MUST NOT write. The broker SHALL record each request as a Step with its Checks. When the broker cannot be reached, the command SHALL fail without writing. Outside a sandbox these commands SHALL behave as they do today.

#### Scenario: A create is written by the broker

- **GIVEN** an agent inside a sandbox and no file at a worktree path P
- **WHEN** it runs `c3po ast create P --expect-absent --from-file <src>` with a relative `<src>`
- **THEN** the broker SHALL write P with the bytes of `<src>` read from the caller's directory
- **AND** stdout SHALL report the new SHA-256
- **AND** the broker SHALL record a Step for the request

#### Scenario: A create over an existing file is refused by the broker

- **GIVEN** an agent inside a sandbox and an existing worktree file P
- **WHEN** it runs `c3po ast create P --expect-absent`
- **THEN** the file MUST remain unchanged
- **AND** the process SHALL exit 1
- **AND** the broker SHALL record a refused Step with one refused Check

#### Scenario: Append, move, delete, and apply are written by the broker

- **GIVEN** an agent inside a sandbox
- **WHEN** it runs `c3po ast append --stdin`, `move`, `delete`, or `apply --from-file` on worktree files with matching hashes
- **THEN** the broker SHALL perform the write
- **AND** the process SHALL exit 0 with the output the command gives outside a sandbox

#### Scenario: A write outside the Session's worktree is refused

- **GIVEN** an agent inside a sandbox
- **WHEN** it asks to create a file, or to apply a manifest that names a file, outside its Session's worktree
- **THEN** the broker MUST NOT write any file the request names
- **AND** the process SHALL exit 1

#### Scenario: A request runs only its own operation

- **GIVEN** a broker request whose operation is patch
- **WHEN** its arguments begin with `create`
- **THEN** the broker MUST NOT create the file
- **AND** the request SHALL exit 2

#### Scenario: No broker, no create

- **GIVEN** an agent inside a sandbox whose broker cannot be reached
- **WHEN** it runs `c3po ast create`
- **THEN** the command SHALL fail
- **AND** no file SHALL be written
