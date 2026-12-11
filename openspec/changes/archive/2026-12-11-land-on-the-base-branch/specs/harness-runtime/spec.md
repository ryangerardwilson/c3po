## MODIFIED Requirements

### Requirement: A requester lands a committed task branch on the repo's checkout

Inside a Session, `c3po harness land --session <id>` SHALL ask the broker to fast-forward the checkout of a task's repo to that task's branch. `--session` SHALL be required and SHALL be the only argument; any other shape SHALL be a usage error. The target SHALL be a writable task Session whose Task the caller requested with `c3po harness task`, ended or open; the broker MUST refuse a read-only caller, a task that never held a `job` Lease, any Session the caller did not request, and the caller itself. The checkout SHALL be the repo listed under `[[task]]` whose git root, with symlinks resolved, is the task's repo. The broker SHALL run git there from outside the sandbox: `git merge --ff-only` to the commit at the head of the task's branch, unsigned and with hooks off. It SHALL print the checkout and the commit it moved to, or that the checkout is already at that commit.

When the checkout cannot fast-forward, because its HEAD is detached, it has uncommitted changes or untracked files, or its HEAD is not an ancestor of the task's branch, and the task was cut from a local branch, the broker SHALL fast-forward that branch instead. A task is cut from a branch when `c3po harness task --base <rev>` names a local branch, `<name>` or `refs/heads/<name>`, that is at the commit the worktree was cut from; the Task SHALL record that branch. A commit, a tag, a remote-tracking ref, an expression such as `main~1`, or no `--base` SHALL record none. The broker SHALL move the branch with `git update-ref`, with the branch's old commit as the expected value and hooks off, and SHALL NOT touch the checkout's HEAD, index, or files. It MUST refuse, writing nothing, when the branch is missing, when it is checked out in the checkout or in another worktree whose directory is still there, or when it is not an ancestor of the task's branch. The output SHALL name the branch, the checkout, the commit, and why the checkout did not move.

After the base branch is at the head of the task's branch, when it has an upstream on a remote, the broker SHALL read the upstream's head on the remote and, when that head is an ancestor of the new tip, push the tip to that one branch without a force and with hooks off. When the upstream is not on the remote, the remote cannot be read, its head is not an ancestor, or the push fails, the broker SHALL leave the remote alone and say so; the local branch SHALL stay moved. When the branch has no upstream, the broker SHALL say that nothing was pushed.

The broker MUST refuse, writing nothing, when the checkout is the task's own worktree, or when the checkout cannot fast-forward and the task was cut from no branch or its branch cannot fast-forward. A dirty checkout's refusal SHALL name the checkout and say that the operator has uncommitted work there. The broker MUST NOT rebase, reset, stash, or force for a land, MUST NOT push anything but the base branch's fast-forward, and the task's branch SHALL stay. The sandbox SHALL NOT gain write access to the checkout or its `.git`, so a git command that writes there from inside a Session SHALL still fail. `c3po harness merge` SHALL still merge a child only into its parent's worktree, and `c3po harness push` SHALL stay the only way to publish a branch.

The land SHALL be a Step with action `land` on the task Session and, with the task's id in its detail, on the caller. An executed land SHALL record the checkout, or the checkout and the base branch, and a reversible lever: nothing checked the content, and the reflog holds the commit it left.

#### Scenario: A clean checkout fast-forwards

- **GIVEN** a Session requested a writable task on a repo listed under `[[task]]`, and the task's branch is committed and contains the checkout's HEAD
- **WHEN** the Session runs `c3po harness land --session <task>`
- **THEN** the checkout's branch SHALL be at the head of the task's branch
- **AND** the output SHALL name the checkout and that commit
- **AND** the task's branch SHALL stay
- **AND** the land SHALL be a Step on the task and on the requester with a reversible lever

#### Scenario: A dirty checkout is refused and left as it is

- **GIVEN** the checkout has a modified tracked file or an untracked file, and the task was cut from no branch
- **WHEN** the requester runs `c3po harness land --session <task>`
- **THEN** the land SHALL be refused, naming the checkout and saying the operator has uncommitted work there
- **AND** the checkout's HEAD and files SHALL be unchanged

#### Scenario: A checkout that moved on is not fast-forwarded

- **GIVEN** the checkout's branch has a commit the task's branch does not contain, and the task was cut from no branch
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

#### Scenario: A checkout on another branch stays while the base branch moves

- **GIVEN** a task cut with `--base feat`, and the checkout on another branch that has a commit the task's branch does not contain
- **WHEN** the requester runs `c3po harness land --session <task>`
- **THEN** `feat` SHALL be at the head of the task's branch
- **AND** the checkout SHALL stay on its branch at its commit, with its files unchanged
- **AND** with no upstream, the output SHALL say that nothing was pushed

#### Scenario: A checkout that can fast-forward still moves

- **GIVEN** a task cut with `--base feat`, and a clean checkout whose HEAD the task's branch contains
- **WHEN** the requester runs `c3po harness land --session <task>`
- **THEN** the checkout SHALL fast-forward to the head of the task's branch, as before
- **AND** `feat` SHALL stay

#### Scenario: A dirty checkout that cannot fast-forward keeps its branch

- **GIVEN** a task cut with `--base feat`, and a checkout on another branch with the operator's uncommitted work
- **WHEN** the requester runs `c3po harness land --session <task>`
- **THEN** the checkout's branch, HEAD, and uncommitted work SHALL be unchanged
- **AND** `feat` SHALL be at the head of the task's branch

#### Scenario: A base branch that moved on is refused

- **GIVEN** `feat` has a commit the task's branch does not contain
- **WHEN** the requester runs `c3po harness land --session <task>`
- **THEN** the land SHALL be refused as not a fast-forward
- **AND** `feat`, the checkout, and the task's branch SHALL not move

#### Scenario: A checked-out base branch is refused

- **GIVEN** the task's base branch is checked out in the checkout or in another worktree whose directory is still there
- **WHEN** the requester runs `c3po harness land --session <task>`
- **THEN** the land SHALL be refused and the branch SHALL not move
- **AND** a worktree whose directory is gone SHALL not stop the land

#### Scenario: A task cut from a commit moves no branch

- **GIVEN** a task cut with `--base` naming a commit or an expression, not a branch
- **WHEN** the checkout cannot fast-forward
- **THEN** the land SHALL be refused, saying the task was not cut from a branch

#### Scenario: The base branch is pushed only as a fast-forward

- **GIVEN** the base branch has an upstream on a remote
- **WHEN** the land moves the base branch
- **THEN** the broker SHALL push the new tip to the upstream when the remote's head is an ancestor of it
- **AND** when it is not, the remote SHALL be left alone, the output SHALL say so, and the local branch SHALL stay moved

#### Scenario: The sandbox still cannot move the base branch

- **WHEN** an agent in the requester's Session runs `git -C <checkout> update-ref refs/heads/<base> <commit>` itself
- **THEN** it SHALL fail with permission denied and the branch SHALL not move
