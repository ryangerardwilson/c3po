## ADDED Requirements

### Requirement: A requester applies a task's finished patch in the task's worktree

Inside a Session, `c3po harness apply --session <id> <diff>` SHALL ask the broker to apply `<diff>` in the worktree of a task the caller requested with `c3po harness task`, ended or open. `<diff>` SHALL be a unified diff or a `c3po ast apply` manifest. A relative `<diff>` SHALL be resolved from the caller's working directory. Any other shape SHALL be a usage error. The broker SHALL run `c3po ast apply` on the diff from outside the sandbox, in the task's worktree and nowhere else. The caller's sandbox SHALL NOT gain write access to that worktree.

The broker MUST refuse, recording a refused Step and writing nothing, when:

- the caller is read-only, did not request the task, or is the task itself;
- the task is read-only: it never held a `job` Lease;
- a Session holds the writer Lease on the task's repo;
- `<diff>` is not a regular file inside the task's scratch directory, with symlinks resolved;
- the diff names a path outside the task's worktree, or the worktree's `.git`.

When none of these refuses, the broker SHALL take the repo's writer Lease for the caller, run the apply, and release that Lease before it returns, whether the apply succeeded or failed. The broker MUST NOT commit, push, land, or open a Session for an apply. The task's branch SHALL stay where it was.

The apply SHALL be a Step with action `edit` on the task and, with the task's id in its detail, on the caller. An executed apply SHALL record the task's worktree, the diff, the writer Lease, and a reversible lever: the broker wrote the task's worktree and did not judge the content. The files it wrote SHALL be recorded as the broker's writes in the task, so a resumed task does not report them as a bypass.

When the broker refuses a write because its path is outside the Session's worktree, and that path is inside the worktree of a task this Session requested, the refusal SHALL name `c3po harness apply --session <id> <diff>` for that task. A path in any other repository SHALL still name `c3po harness task --repo <root> <agent>`.

#### Scenario: The requester applies the task's diff

- **GIVEN** a Session requested a writable task, the task's worktree is clean, its scratch holds a diff that changes one file, and no Session holds the repo's writer Lease
- **WHEN** the requester runs `c3po harness apply --session <task> <diff>`
- **THEN** the file SHALL hold the diff's change in the task's worktree
- **AND** the requester's own worktree SHALL be unchanged
- **AND** nothing SHALL be committed, and the task's branch SHALL stay at its commit
- **AND** the writer Lease SHALL be free again
- **AND** the apply SHALL be a Step on the task and on the requester with a reversible lever

#### Scenario: A Session that did not request the task is refused

- **WHEN** a Session that did not request the task runs `c3po harness apply --session <task> <diff>`
- **THEN** the apply SHALL be refused and the task's worktree SHALL be unchanged

#### Scenario: A diff outside the task's scratch is refused

- **WHEN** the requester names a diff in its own scratch, a symlink, or a directory
- **THEN** the apply SHALL be refused and the task's worktree SHALL be unchanged

#### Scenario: A diff that names a path outside the task's worktree is refused

- **GIVEN** the task's scratch holds a diff that changes a file in the task's worktree and a file outside it
- **WHEN** the requester applies it
- **THEN** the apply SHALL be refused
- **AND** neither file SHALL change

#### Scenario: A held writer Lease is refused

- **GIVEN** a Session holds the writer Lease on the task's repo
- **WHEN** the requester applies the task's diff
- **THEN** the apply SHALL be refused, naming the Session that holds the Lease
- **AND** the task's worktree SHALL be unchanged, and the Lease SHALL stay with that Session

#### Scenario: A read-only task is refused

- **GIVEN** the requester asked for a task with `--read-only`
- **WHEN** it applies a diff in that task's scratch
- **THEN** the apply SHALL be refused and the task's worktree SHALL be unchanged

#### Scenario: A refused write into a requested task names the apply

- **GIVEN** a Session requested a task
- **WHEN** it runs `c3po ast` on a file in that task's worktree
- **THEN** the refusal SHALL name `c3po harness apply --session <task> <diff>`
- **AND** a refused write into a repository that is not such a task SHALL still name `c3po harness task --repo`
