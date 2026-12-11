## ADDED Requirements

### Requirement: A requester lands a committed task branch on the repo's checkout

Inside a Session, `c3po harness land --session <id>` SHALL ask the broker to fast-forward the checkout of a task's repo to that task's branch. `--session` SHALL be required and SHALL be the only argument; any other shape SHALL be a usage error. The target SHALL be a writable task Session whose Task the caller requested with `c3po harness task`, ended or open; the broker MUST refuse a read-only caller, a task that never held a `job` Lease, any Session the caller did not request, and the caller itself. The checkout SHALL be the repo listed under `[[task]]` whose git root, with symlinks resolved, is the task's repo. The broker SHALL run git there from outside the sandbox: `git merge --ff-only` to the commit at the head of the task's branch, unsigned and with hooks off. It SHALL print the checkout and the commit it moved to, or that the checkout is already at that commit.

The broker MUST refuse, writing nothing in the checkout, when the checkout is the task's own worktree, when its HEAD is detached, when it has uncommitted changes or untracked files, or when its HEAD is not an ancestor of the task's branch. A dirty checkout's refusal SHALL name the checkout and say that the operator has uncommitted work there. The broker MUST NOT rebase, reset, stash, force, or push for a land, and the task's branch SHALL stay. The sandbox SHALL NOT gain write access to the checkout or its `.git`, so a git command that writes there from inside a Session SHALL still fail. `c3po harness merge` SHALL still merge a child only into its parent's worktree, and `c3po harness push` SHALL stay the only way to publish a branch.

The land SHALL be a Step with action `land` on the task Session and, with the task's id in its detail, on the caller. An executed land SHALL record the checkout and a reversible lever: nothing checked the content, and the checkout's reflog holds the commit it left.

#### Scenario: A clean checkout fast-forwards

- **GIVEN** a Session requested a writable task on a repo listed under `[[task]]`, and the task's branch is committed and contains the checkout's HEAD
- **WHEN** the Session runs `c3po harness land --session <task>`
- **THEN** the checkout's branch SHALL be at the head of the task's branch
- **AND** the output SHALL name the checkout and that commit
- **AND** the task's branch SHALL stay
- **AND** the land SHALL be a Step on the task and on the requester with a reversible lever

#### Scenario: A dirty checkout is refused and left as it is

- **GIVEN** the checkout has a modified tracked file or an untracked file
- **WHEN** the requester runs `c3po harness land --session <task>`
- **THEN** the land SHALL be refused, naming the checkout and saying the operator has uncommitted work there
- **AND** the checkout's HEAD and files SHALL be unchanged

#### Scenario: A checkout that moved on is not fast-forwarded

- **GIVEN** the checkout's branch has a commit the task's branch does not contain
- **WHEN** the requester runs `c3po harness land --session <task>`
- **THEN** the land SHALL be refused as not a fast-forward
- **AND** neither the checkout nor the task's branch SHALL move

#### Scenario: Only the requester lands a task

- **WHEN** another Session, or the task Session itself, runs `c3po harness land --session <task>`
- **THEN** the land SHALL be refused and the checkout SHALL be unchanged

#### Scenario: A detached checkout or the task's own worktree is refused

- **WHEN** the checkout's HEAD is detached, or the checkout resolves to the task's own worktree
- **THEN** the land SHALL be refused and nothing SHALL be written

#### Scenario: The sandbox still cannot write the checkout

- **WHEN** an agent in the requester's Session runs `git -C <checkout> merge --ff-only <task branch>` itself
- **THEN** it SHALL fail with permission denied and the checkout SHALL be unchanged

#### Scenario: A child merge still targets the parent worktree

- **GIVEN** a Session landed its task and then spawned a child that changed a file
- **WHEN** it runs `c3po harness merge <child>`
- **THEN** the child SHALL be merged into the Session's own worktree
- **AND** the task's checkout SHALL stay at the commit the land moved it to
