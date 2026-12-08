## ADDED Requirements

### Requirement: The launcher is the only way an agent starts

`c3po claude`, `c3po codex`, and `c3po grok` SHALL be the only way an agent starts. PATH shims SHALL make the bare names `claude`, `codex`, and `grok` resolve to `c3po claude`, `c3po codex`, and `c3po grok`, with the remaining arguments unchanged. The launcher SHALL fetch the agent's credentials through nebula crypt on the broker side and SHALL place them only in the environment of the agent it starts. An agent started outside the launcher MUST NOT receive credentials. The 1Password service account token and the git signing key MUST NOT be visible inside a sandbox.

#### Scenario: A bare name goes through the launcher

- **GIVEN** the PATH shims are installed
- **WHEN** the operator runs `codex resume <thread_id>` in a shell
- **THEN** `c3po codex resume <thread_id>` SHALL run
- **AND** the agent SHALL start inside a sandbox with its credentials

#### Scenario: An agent started outside the launcher is logged out

- **GIVEN** the agent binary is run by its full path, not through the shim
- **WHEN** it starts
- **THEN** it MUST NOT receive the credentials the launcher injects

#### Scenario: The token stays outside

- **GIVEN** an agent running inside a sandbox
- **WHEN** it reads its environment and the files it can reach
- **THEN** it MUST NOT find the 1Password service account token
- **AND** it MUST NOT find the git signing key

### Requirement: A launch opens one Session

Each launch SHALL open one Session and SHALL record the agent, the repo, the parent Session if any, and the tmux pane. The Session SHALL get its own git worktree, scratch directory, and build directory before the agent starts. Only that Session's scratch and build directories SHALL be bound into its sandbox. The broker SHALL write only that Session's worktree. Two Sessions MUST NOT share a worktree.

#### Scenario: Two agents in one repo do not share a tree

- **GIVEN** an agent already runs in a Session on a repo
- **WHEN** the operator launches a second agent on the same repo
- **THEN** the second Session SHALL get its own worktree, scratch directory, and build directory
- **AND** an edit in one worktree SHALL NOT appear in the other

### Requirement: The broker is the only writer of a session worktree

The broker SHALL run outside the sandbox and SHALL be the only writer of a Session's worktree. Inside the sandbox the worktree SHALL be read-only. The agent and every process it spawns SHALL stay under a confinement that a process inside cannot drop. Inside the sandbox the scratch directory, the build directory, and the agent's own state directory SHALL be writable; the agent's settings files and the harness rules SHALL be read-only; other repos and other Sessions' worktrees SHALL be read-only or hidden; and the broker socket SHALL be reachable. A direct edit of a repo file from inside the sandbox MUST fail and MUST leave the file unchanged. This MUST hold whether or not a native hook ran.

#### Scenario: sed on a repo file fails

- **GIVEN** an agent running inside a sandbox
- **WHEN** it runs `sed -i` on a file in its Session's worktree
- **THEN** the command MUST fail
- **AND** the file MUST be unchanged

#### Scenario: A spawned process stays confined

- **GIVEN** an agent running inside a sandbox
- **WHEN** a process it starts tries to write a file in the worktree or in another repo
- **THEN** the write MUST fail

#### Scenario: A patch still lands through the broker

- **GIVEN** an agent running inside a sandbox and a worktree file with hash H
- **WHEN** it runs `c3po ast patch` on that file with `--expect-hash H`
- **THEN** the broker SHALL write the file
- **AND** the broker SHALL record a Step for the request

### Requirement: Escape sockets are not visible inside a sandbox

The tmux socket, the systemd user bus, D-Bus, the Docker socket, the SSH agent, and the Wayland socket MUST NOT be visible inside a sandbox. A tmux window for a child Session SHALL be opened by the broker from outside the sandbox.

#### Scenario: tmux cannot run a command as the operator

- **GIVEN** an agent running inside a sandbox
- **WHEN** it runs `tmux new-window '<command>'`
- **THEN** the command MUST fail
- **AND** no window SHALL open

#### Scenario: The SSH agent is out of reach

- **GIVEN** an agent running inside a sandbox
- **WHEN** it looks for `SSH_AUTH_SOCK`, the systemd user bus, D-Bus, or the Docker socket
- **THEN** none SHALL be reachable

### Requirement: The broker reconciles a Session on exit

When the agent exits, the broker SHALL compare the hash of each file in the Session's worktree with the last hash the broker recorded for it. A file whose hash differs from the last hash the broker recorded SHALL be reported as a bypass. The broker SHALL then run the Session's closing checks and close the Session.

#### Scenario: A file the broker did not write is a bypass

- **GIVEN** the broker recorded hash H for a worktree file
- **AND** the file's hash at exit is not H
- **WHEN** the Session closes
- **THEN** the broker SHALL report that file as a bypass

#### Scenario: A clean exit has no bypass

- **GIVEN** every worktree file matches the last hash the broker recorded
- **WHEN** the Session closes
- **THEN** no bypass SHALL be reported

### Requirement: Child sessions are created by the broker

A child Session SHALL be created by the broker, not by a process inside the sandbox. Inside a sandbox the shim SHALL detect that it runs in a Session and SHALL ask the broker for a child Session. The child SHALL have `parent_id` set to the requesting Session and SHALL have the same Task as its parent. Its writable paths and leases SHALL fall inside its parent's, and the broker MUST refuse a child that would be wider. Limits on depth, fan-out, and budget SHALL exist, and the broker MUST refuse a spawn past them. The spawn SHALL be a recorded Step. When a child closes, the broker SHALL reconcile it and run its checks and SHALL give that result to the parent alongside the child's own summary. Merging a child's branch into its parent's worktree SHALL be a Step through the broker, verified on the merged result.

#### Scenario: A worker inherits its parent's task

- **GIVEN** an orchestrator agent in a Session
- **WHEN** it runs `claude`
- **THEN** the broker SHALL create a Session whose `parent_id` is the orchestrator's Session and whose Task is the orchestrator's Task
- **AND** the spawn SHALL be recorded as a Step

#### Scenario: A wider child is refused

- **WHEN** a Session asks for a child with a writable path or a lease outside its own
- **THEN** the broker MUST refuse the child

#### Scenario: A spawn past the limit is refused

- **GIVEN** a Session at its spawn limit
- **WHEN** it asks for another child
- **THEN** the broker MUST refuse the spawn
- **AND** the refusal SHALL be a recorded Step with outcome refused

#### Scenario: A merge is verified on the merged result

- **GIVEN** two children whose branches each pass alone
- **WHEN** the broker merges them into the parent's worktree
- **THEN** the merge SHALL be a Step
- **AND** its checks SHALL run on the merged result

### Requirement: The broker grants and refuses Leases

The broker SHALL grant a Session a Lease on a named resource of a kind: a port range, a database, a tunnel, or a job. A Lease name SHALL be unique among unreleased Leases of the same kind, and the broker MUST refuse a second claim of a name that is held and unreleased. A child Session's Leases SHALL fall inside its parent's.

#### Scenario: A second claim is refused

- **GIVEN** Session A holds an unreleased database Lease named N
- **WHEN** Session B claims a database Lease named N
- **THEN** the broker MUST refuse the claim

#### Scenario: A released name can be claimed again

- **GIVEN** Session A's database Lease named N is released
- **WHEN** Session B claims a database Lease named N
- **THEN** the broker SHALL grant it

### Requirement: Native hooks fail early and are not the enforcement

A native hook or permission rule for an agent SHALL be used only to fail early with a message that names the c3po command to use. A hook MUST NOT be the enforcement: removing or editing it MUST NOT let an agent write a repo file, reach a hidden socket, or read a secret.

#### Scenario: A hook names the command

- **GIVEN** an agent's native hook is installed
- **WHEN** the agent tries a direct file edit
- **THEN** the hook SHALL deny it with a message that names the `c3po ast` command to use

#### Scenario: No hook is no hole

- **GIVEN** an agent whose native hook is missing
- **WHEN** it tries a direct edit of a repo file from inside the sandbox
- **THEN** the edit MUST still fail

### Requirement: Session, Step, Check, and Lease rows live in c3po's store

The broker SHALL record Session, Step, Check, and Lease rows in c3po's sqlite store, the file it already backs up with `nebula keep mark c3po <path>`, and every row SHALL be tagged by its Session. nebula keep SHALL continue to back up that same file. A Session row SHALL hold `id`, `task_id`, `parent_id` (empty for a top-level Session), `worktree`, `scratch_dir`, `tmux_pane`, `started_at`, and `ended_at`. A Step row SHALL hold `session_id` and an `outcome` of refused or executed. A Check row SHALL hold `step_id` and a `result` of allowed, refused, passed, or failed. A Lease row SHALL hold `session_id`, `kind`, `name`, and `released_at`. Probability and trust MUST NOT be stored; they SHALL be derived.

#### Scenario: A broker write is recorded

- **WHEN** the broker applies a patch for a Session
- **THEN** a Step row with that Session's id SHALL be written to c3po's store
- **AND** the store SHALL be marked with `nebula keep mark c3po <path>`

#### Scenario: Trust is not a column

- **WHEN** the store is inspected
- **THEN** no table SHALL hold a stored probability or trust value

### Requirement: Refused Steps and Guards keep their invariants

A refused Step SHALL have exactly one Check, and that Check's result SHALL be refused. No Error SHALL point at a refused Step. A Guard MUST NOT exist without evidence and a removal condition.

#### Scenario: A refusal has one Check

- **WHEN** the broker refuses a Step
- **THEN** that Step SHALL have exactly one Check with result refused
- **AND** no Error SHALL reference that Step

#### Scenario: A Guard without a removal condition is rejected

- **WHEN** a Guard is recorded with evidence and no removal condition
- **THEN** the record MUST be refused

### Requirement: Skills are out of an agent's reach

Inside a sandbox the skills directory SHALL be read-only. A skill write requested by an agent caller MUST be refused, for either tier. A private skill SHALL be stored as files in nebula s3, never in git or sql: bucket `skills`, key `private/<name>/SKILL.md`, and `private/<name>/<relative path>` for each other file in the skill directory. `c3po skills save --tier private` SHALL put each file with the existing `nebula s3 put <file> s3://skills/private/<name>/<file>`, and SHALL run `nebula s3 make bucket skills` first when the bucket is missing. It MUST NOT read or write the skills git checkout and does not take `--repo`. nebula MUST NOT gain a command for skills. A public save SHALL stay on the git checkout.

#### Scenario: An agent cannot save a skill

- **GIVEN** an agent running inside a sandbox
- **WHEN** it asks c3po to save a skill
- **THEN** c3po MUST refuse the write
- **AND** the skill MUST be unchanged

#### Scenario: The operator saves a private skill to nebula s3

- **GIVEN** the operator, not an agent, has a skill directory holding SKILL.md
- **AND** the bucket `skills` is missing
- **WHEN** the operator runs `c3po skills save --tier private --name <name> --path <dir>`
- **THEN** c3po SHALL run `nebula s3 make bucket skills`
- **AND** c3po SHALL put SKILL.md at `s3://skills/private/<name>/SKILL.md` with `nebula s3 put`
- **AND** the skills git checkout MUST be unchanged

#### Scenario: An agent cannot save a private skill

- **GIVEN** a caller with `C3PO_ACTOR=agent`
- **WHEN** it runs `c3po skills save --tier private`
- **THEN** c3po MUST refuse before nebula runs
- **AND** no object SHALL be put
