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
