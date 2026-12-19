## ADDED Requirements

### Requirement: A Session installs a clean pushed task checkout through the broker

Inside a Session, `c3po harness install [--session <id>]` SHALL ask the broker to install a `[[task]]` checkout. With no `--session`, the target SHALL be this Session. With `--session`, the target SHALL be this Session or a writable task it requested, ended or open. Any other shape SHALL be a usage error. The broker MUST refuse a read-only caller, a read-only task, and any Session the caller is not and did not request.

The checkout SHALL be the repo listed under `[[task]]` whose git root, with symlinks resolved, is the target's repo. The broker MUST refuse, writing nothing, when that checkout is missing, when it has no regular `install.sh`, when it has uncommitted changes or untracked files, or when its `HEAD` is not the commit `origin/main` names. When the target is a task, the broker MUST also refuse unless that task's branch is at that same commit.

The broker SHALL run `bash <checkout>/install.sh from <checkout>` outside the sandbox, in the checkout, with the operator's environment and home, and without the variables that mark a process as inside a Session. It SHALL set `TM_INSTALL_ACTIVATE_SYSTEMD=0` and `TESSERACT_INSTALL_LOGIN_THEME=0`. It SHALL print `install.sh`'s output and, when `~/.local/bin/<checkout name> version` succeeds, that version. The Session's sandbox SHALL NOT gain write access to `~/.local/bin`, `~/.tesseract`, `~/.config/quickshell`, or `~/.config/mise`.

The install SHALL be a Step with action `run` on the target and, when the caller is another Session, on the caller. An executed install SHALL record the checkout and a reversible lever: the broker ran the checkout's installer and did not judge the installed files.

The Session SHALL still not be given the tmux socket. A confined Session MUST NOT run `tesseract resolve` or `tesseract ensure root` against the live tmux server.

#### Scenario: A landed pushed checkout is installed

- **GIVEN** a Session requested a writable task on a repo listed under `[[task]]`, the task was landed and pushed, the checkout is clean, and `HEAD` is `origin/main`
- **WHEN** the requester runs `c3po harness install --session <task>`
- **THEN** the broker SHALL run that checkout's `install.sh from <checkout>` outside the sandbox
- **AND** the output SHALL name the installed version
- **AND** the install SHALL be a run Step on the task and on the requester with a reversible lever

#### Scenario: A dirty or unpushed checkout is refused

- **WHEN** the checkout has an uncommitted file, or its `HEAD` is not `origin/main`
- **THEN** the install SHALL be refused and `install.sh` SHALL NOT run

#### Scenario: A Session that did not request the task is refused

- **WHEN** a Session that did not request the task runs `c3po harness install --session <task>`
- **THEN** the install SHALL be refused and `install.sh` SHALL NOT run

#### Scenario: The live install paths stay unwritable

- **GIVEN** a confined Session
- **WHEN** its agent writes `~/.local/bin`, `~/.tesseract`, or `~/.config/quickshell`
- **THEN** the write SHALL fail

## MODIFIED Requirements

### Requirement: A bare agent name is the launcher
`c3po claude`, `c3po codex`, and `c3po grok` SHALL remain the only way an agent starts, and the bare names `claude`, `codex`, and `grok` SHALL be that way. The install SHALL write Omarchy's account dispatchers (`~/.local/state/omarchy/agent-accounts/bin/claude`, `codex`, `grok`, for each installed agent) so each sets `CLAUDE_CONFIG_DIR`, `CODEX_HOME`, or `GROK_HOME` and its `OMARCHY_AGENT_<AGENT>_HOME` pin from `omarchy-agent-account-home` when the variable is unset, as Omarchy's dispatcher does, and then runs `c3po <agent>` with its arguments unchanged. When the variable is unset as c3po starts, c3po SHALL set it the same way before it looks up the agent's program. The program SHALL be the first on PATH that is not a c3po shim, an account wrapper, a mise shim, a mise wrapper, or in that dispatcher directory. An account home other than the default SHALL be the agent's writable state inside a sandbox, with the settings files the default state locks locked there too.

#### Scenario: A bare name selects its account and reaches c3po
- **GIVEN** the dispatchers c3po wrote lead PATH and `omarchy-agent-account-home claude` prints `/accounts/claude`
- **WHEN** the operator types `claude --resume a`
- **THEN** `c3po claude --resume a` SHALL run with `CLAUDE_CONFIG_DIR=/accounts/claude`

#### Scenario: The account is set before the program is chosen
- **GIVEN** `CLAUDE_CONFIG_DIR` is unset and a `claude` sits in the dispatcher directory ahead of the real one
- **WHEN** `c3po claude` starts the agent
- **THEN** the real `claude` SHALL run with `CLAUDE_CONFIG_DIR` set from `omarchy-agent-account-home`

#### Scenario: A mise shim is not the agent
- **GIVEN** a `claude` mise shim sits on PATH ahead of the real `claude`
- **WHEN** `c3po claude` starts the agent
- **THEN** the real `claude` SHALL run
- **AND** mise SHALL NOT start

### Requirement: A requester applies a task's finished patch in the task's worktree

Inside a Session, `c3po harness apply --session <id> <diff>` SHALL ask the broker to apply `<diff>` in the worktree of a task the caller requested with `c3po harness task`, ended or open. `<diff>` SHALL be a unified diff or a `c3po ast apply` manifest. A relative `<diff>` SHALL be resolved from the caller's working directory. Any other shape SHALL be a usage error. The broker SHALL run `c3po ast apply` on the diff from outside the sandbox, in the task's worktree and nowhere else. The caller's sandbox SHALL NOT gain write access to that worktree.

The broker MUST refuse, recording a refused Step and writing nothing, when:

- the caller is read-only, did not request the task, or is the task itself;
- the task is read-only: it never held a `job` Lease;
- a Session holds the writer Lease on the task's repo;
- `<diff>` is not a regular file inside the task's scratch directory or the caller's scratch directory, with symlinks resolved;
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

#### Scenario: The requester applies a diff from its own scratch

- **GIVEN** a Session requested a writable task, the task's worktree is clean, the requester's scratch holds a diff that changes one file, and no Session holds the repo's writer Lease
- **WHEN** the requester runs `c3po harness apply --session <task> <diff>`
- **THEN** the file SHALL hold the diff's change in the task's worktree

#### Scenario: A Session that did not request the task is refused

- **WHEN** a Session that did not request the task runs `c3po harness apply --session <task> <diff>`
- **THEN** the apply SHALL be refused and the task's worktree SHALL be unchanged

#### Scenario: A diff outside the task's scratch is refused

- **WHEN** the requester names a diff that is in neither the task's scratch nor its own, a symlink, or a directory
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
