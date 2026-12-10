## ADDED Requirements

### Requirement: A child's own agent state is not its parent's grant
A child Session MUST NOT be wider than its parent in anything the parent grants. Each `--writable` path SHALL fall inside the parent's writable set and each `--lease` SHALL be one the parent holds; otherwise the broker MUST refuse the spawn as `spawn_scope`, record it as a refused Step, and open no child. The child's own agent state (Claude's `~/.claude` and `~/.claude.json`, Codex's `~/.codex`, Grok's `~/.grok`) is not a grant from the parent: it SHALL be writable in the child's sandbox, as for any Session of that agent, whether or not the parent can write it, so a Session of one agent MAY spawn another agent. Another agent's state SHALL stay hidden: a child MUST NOT read or write the state of an agent other than its own, its parent's included, a `--writable` path that reaches another agent's state MUST be refused as `spawn_scope`, and the parent MUST NOT become able to read or write the child's agent state. The child's worktree SHALL stay read-only in its sandbox, and depth, fan-out, and budget SHALL apply as to any child.

#### Scenario: A Grok Session spawns Claude
- **GIVEN** an agent confined in a Grok Session within its spawn limits
- **WHEN** it runs `claude`
- **THEN** the broker SHALL open a Claude child Session and record the spawn as an executed Step
- **AND** the child SHALL be able to write `~/.claude`
- **AND** the child MUST NOT be able to read or write `~/.grok`
- **AND** the Grok parent MUST NOT be able to read `~/.claude`

#### Scenario: A Claude Session spawns Grok
- **GIVEN** an agent confined in a Claude Session within its spawn limits
- **WHEN** it runs `grok`
- **THEN** the broker SHALL open a Grok child Session that can write `~/.grok` and MUST NOT be able to write `~/.claude`

#### Scenario: A grant outside the parent is refused
- **WHEN** a Session asks for a child with `--writable /etc`, `--writable` of another repo, or a lease it does not hold
- **THEN** the broker MUST refuse the spawn as `spawn_scope`
- **AND** no child Session SHALL open

#### Scenario: A grant of another agent's state is refused
- **GIVEN** a Grok Session, which can write `~/.grok`
- **WHEN** it asks for a Claude child with `--writable ~/.grok`
- **THEN** the broker MUST refuse the spawn as `spawn_scope`
