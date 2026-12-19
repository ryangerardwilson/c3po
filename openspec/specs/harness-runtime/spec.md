# harness-runtime Specification

## Purpose
TBD - created by archiving change bare-agent-names-are-managed-sessions. Update Purpose after archive.
## Requirements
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

### Requirement: A start outside root is a managed, confined Session
c3po SHALL ask tesseract, which reads tmux, which session the pane named by `TMUX_PANE` is in, and SHALL NOT take a session name from the environment, a pane title, or anything an agent can set. Outside the root session the agent SHALL run confined in its own Session. In a managed work session it SHALL launch as `c3po claude` did, bound to the pane's peer. In a tmux session that is not managed, c3po SHALL first run `tesseract manage session <name>`; a name tesseract refuses SHALL stop the start with a refusal that names the session, and nothing SHALL be renamed. Outside tmux, for a terminal and a pipe alike, c3po SHALL run the agent confined in its own Session in the current process, with no peer, as `c3po claude` launches it, and SHALL NOT run `tesseract start session` or make any tmux session; the agent's stdin, stdout, and stderr SHALL be the process's own, and the agent SHALL exit when the terminal closes. Inside a confined Session, after the root check, a bare name SHALL ask the broker for a child, which stays confined. No live session SHALL be killed or rearranged except the unmanaged one a start runs in.

#### Scenario: A bare name in a work session
- **GIVEN** pane `%5` is in the unmanaged tmux session `abc`
- **WHEN** the operator types `claude` there
- **THEN** `abc` SHALL be managed and the agent SHALL run confined as the pane's peer

#### Scenario: A session tesseract cannot manage
- **GIVEN** the tmux session `a b` is not managed
- **WHEN** the operator types `claude` in it
- **THEN** the start SHALL fail naming `a b` and no Session SHALL open

#### Scenario: A bare name outside tmux
- **WHEN** the operator types `claude` in a terminal outside tmux, in a repository
- **THEN** the agent SHALL run confined in that terminal, in a Session with no peer
- **AND** no tmux session SHALL be created, and Super+T SHALL NOT gain a session

#### Scenario: A pipe outside tmux
- **GIVEN** `TMUX` is unset and stdout is a pipe
- **WHEN** a program runs `grok` with arguments
- **THEN** the agent SHALL run confined in that process and its stdout SHALL reach the pipe
- **AND** no tmux session SHALL be created

#### Scenario: A child of a confined Session
- **GIVEN** an agent confined in a Session whose environment names a tmux pane
- **WHEN** it runs `claude`
- **THEN** the broker SHALL open a confined child Session

### Requirement: The harness asks this repository's tesseract
Every tesseract question c3po asks, the placement ones included, SHALL go to the first `tesseract` on PATH, past the c3po shims, account wrappers, and dispatcher directory, whose `tesseract version` prints a plain version. The OCR program of the same name SHALL NOT be called for anything but that probe.

#### Scenario: The OCR program comes first on PATH
- **GIVEN** the OCR `tesseract` precedes this repository's on PATH
- **WHEN** c3po asks where a pane is
- **THEN** only this repository's tesseract SHALL get `resolve session`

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

### Requirement: watch reaches the broker

`c3po harness watch <message-id>` and `c3po harness watch jfdi <request>` SHALL be sent to the Session's broker as `inbox` and `read` are. Outside a Session they SHALL fail with "not inside a harness Session", never as an unknown command.

#### Scenario: watch outside a Session

- **WHEN** the operator runs `c3po harness watch jfdi 1` outside every Session
- **THEN** it SHALL exit 1 saying it is not inside a harness Session

#### Scenario: watch inside a Session

- **WHEN** an agent runs `c3po harness watch jfdi` with no request
- **THEN** the broker SHALL answer with its usage line

### Requirement: The broker applies the worktree's tesseract theme

`apply theme` SHALL be in the default `[tesseract] stage` list, so `tesseract apply theme` inside a Session SHALL go to the broker and SHALL NOT run in the sandbox. The broker MUST refuse it with any further argument, and MUST refuse it when the worktree has no `theme/` directory holding `colors.toml`, or when `theme/` holds a symlink or any file that is not regular. Otherwise it SHALL copy the worktree's `theme/`, without `.git`, into the Session's deploy directory, each file 0755 when it was executable and 0644 otherwise. It SHALL write a diff from `~/.config/omarchy/themes/tesseract` to the copy, and SHALL keep a copy of that directory and of `~/.local/state/omarchy/current/theme` unless one is already kept. Then, in the same request, it SHALL run `tesseract apply theme <that copy>` outside the sandbox with the operator's environment in the home directory, so the bytes written are the ones the agent edited and never the main checkout's. It SHALL print what was written and where the backup is kept. It SHALL NOT print an operator apply line or copy one to the clipboard, and SHALL NOT stage or replace a stage. The run Step SHALL record a sha256 over the argv and the path, mode, and sha256 of every copied file. When the apply fails, the broker SHALL put back every file of the theme under both installed themes as it was before the apply, and SHALL say that the previous theme is left. The copy SHALL be removed afterward.

Every other staged command, including the desktop, launcher, and `gh` stages, SHALL still wait for the operator. `c3po harness tesseract apply` SHALL still refuse inside a Session, and SHALL refuse a staged `apply theme` left by an older c3po.

#### Scenario: A theme edit is applied from the worktree

- **GIVEN** an agent in a Session changed `theme/alacritty.toml` in its worktree
- **WHEN** it runs `tesseract apply theme`
- **THEN** `tesseract apply theme <copy>` SHALL run outside the sandbox with the operator's environment
- **AND** both installed themes SHALL hold the edited bytes
- **AND** the deploy directory SHALL hold a diff and a copy of both themes as they were
- **AND** no operator apply line SHALL be printed

#### Scenario: A failed apply leaves the previous theme

- **GIVEN** `tesseract apply theme` fails after writing the installed theme
- **WHEN** the broker sees the failure
- **THEN** both installed themes SHALL be as they were before the apply
- **AND** the broker SHALL say that the previous theme is left

#### Scenario: A desktop stage still waits

- **GIVEN** an agent in a Session staged `tesseract apply desktop`
- **WHEN** it runs `tesseract apply theme`, and then `c3po harness tesseract apply` with the desktop hash
- **THEN** the desktop stage SHALL be unchanged
- **AND** the apply inside the Session SHALL be refused

#### Scenario: The agent names a directory

- **WHEN** an agent runs `tesseract apply theme /etc`
- **THEN** the broker SHALL refuse it and write nothing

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

### Requirement: The broker reads 1Password for a Session

Each Session's bin SHALL hold a `nebula` shim, beside the `gh` and `tesseract` shims, that runs `c3po harness nebula`. Inside a Session, `nebula crypt <args>` SHALL ask the broker with the operation `crypt`; every other `nebula` subcommand SHALL exec the real `nebula`, resolved on PATH past the shims, inside the sandbox. Outside a Session, `c3po harness nebula` SHALL exec the real `nebula` for every subcommand. `c3po pass <args>` SHALL keep running `nebula crypt <args>`, so inside a Session it SHALL reach the broker the same way.

The broker SHALL run `nebula crypt <args>`, with the harness config's `crypt` binary or `nebula`, outside the sandbox with the operator's environment in the operator's home, stdin empty and stdout a pipe, and SHALL return its stdout and exit status. Any vault and item the 1Password account can read SHALL work, not a fixed list: `<vault> <item>`, `<vault> <search...>`, `load <vault>`, `<vault> -l`, `<vault> --show <item>`, `<vault> --load`, `get`, `list`, `describe`, `vaults`, `items`, `help`, and `version` SHALL be reads. The broker MUST drop any export line for `OP_SERVICE_ACCOUNT_TOKEN` or `OP_SERVICE_ACCOUNT_TOKEN_FILE` from the output and MUST refuse a read that names either.

`create`, `put`, `delete`, `--create`, `--edit`, `--delete`, and `--template` SHALL be refused inside a Session, and so SHALL `copy`, which writes the operator's clipboard; the operator runs them outside. The broker MUST NOT start nebula for a refused request. A refusal SHALL be a refused run Step with the guard `crypt`, so an intervention can cite it. A read SHALL be an executed run Step whose lever is verified and whose detail is the command line; the Step MUST NOT hold the secret.

The Landlock policy SHALL be unchanged: the service account token file, `~/.config/op`, and the token variables SHALL stay hidden from the Session, and the token SHALL NOT be put in the Session's environment.

#### Scenario: An agent reads a vault item

- **GIVEN** an agent in a Session
- **WHEN** it runs `c3po pass Wiom GENIE_QA_ADMIN_API_TOKEN`
- **THEN** the broker SHALL run `nebula crypt Wiom GENIE_QA_ADMIN_API_TOKEN` outside the sandbox with the operator's environment
- **AND** the agent SHALL get nebula's stdout and exit status
- **AND** the service account token file SHALL stay unreadable in the Session
- **AND** the run Step SHALL be verified and SHALL NOT hold the secret

#### Scenario: An agent loads a vault

- **WHEN** an agent in a Session runs `nebula crypt load Wiom`
- **THEN** it SHALL get the vault's export lines from the broker
- **AND** no export line for `OP_SERVICE_ACCOUNT_TOKEN` SHALL reach it

#### Scenario: A write is refused

- **WHEN** an agent in a Session runs `nebula crypt Wiom --delete GENIE_QA_ADMIN_API_TOKEN`
- **THEN** the broker SHALL refuse it as a refused run Step with the guard `crypt`
- **AND** nebula SHALL NOT run

#### Scenario: Another nebula subcommand runs in the sandbox

- **WHEN** an agent in a Session runs `nebula keep status`
- **THEN** the real `nebula` SHALL run inside the sandbox and the broker SHALL record nothing

### Requirement: A confined Session saves its own login and cannot change its locked settings

A confined Session SHALL be able to create, write, rename onto, and remove its own files in its agent's state directory (Claude's `~/.claude`, Codex's `~/.codex`, Grok's `~/.grok`, or the account home that replaces one), including a file that was not there when the Session started, so a browser login can create a lock file beside its credential and replace the credential. The agent's locked settings, skills, plugins, and always-loaded instruction files in that directory SHALL stay immutable inside the Session: the Session MUST NOT write, truncate, add a file under, rename, or remove them. The Session MUST NOT be able to undo that: unsharing a mount namespace and remounting a locked path read-write SHALL fail. The operator's own copy of those files, outside every Session, SHALL stay writable while the Session runs and after it ends.

A locked path that does not exist when the Session starts SHALL be created empty and then made immutable: a name containing a dot is an empty file, and any other name is an empty directory. The Session MUST NOT be able to write that path. A locked path that exists and cannot be made immutable SHALL refuse the start: the agent SHALL NOT run, and the sandbox SHALL NOT fall back to one without that protection. The same rule SHALL hold for every agent. The 1Password token, `~/.config/c3po/pass`, `~/.config/op`, and every other hidden path SHALL stay hidden, and the worktree SHALL stay read-only.

#### Scenario: A Grok login saves the credential

- **GIVEN** `~/.grok/config.toml` and `~/.grok/skills/keep.txt` exist, and `~/.grok/auth.json` and `~/.grok/auth.json.lock` do not
- **WHEN** a Grok Session creates `auth.json.lock` and `auth.json`, writes a temporary file in `~/.grok`, and renames it onto `auth.json`
- **THEN** each step SHALL succeed and `auth.json` SHALL hold the new bytes

#### Scenario: The locked settings and skills stay as they were

- **WHEN** the same Session writes `config.toml`, creates `skills/new.txt`, or renames `skills` out of the way
- **THEN** each SHALL fail
- **AND** `config.toml` SHALL keep its bytes, `skills/new.txt` SHALL not exist, and `skills` SHALL stay in place

#### Scenario: The Session cannot undo the seal

- **WHEN** the Session runs `unshare --mount`, or remounts `config.toml` read-write
- **THEN** each SHALL fail and `config.toml` SHALL stay read-only inside the Session

#### Scenario: The operator's copy stays writable

- **WHEN** a Session has started with `config.toml` locked
- **THEN** the operator SHALL still be able to open `config.toml` for writing outside the Session

#### Scenario: Every agent gets the same seal

- **GIVEN** a Claude Session whose `~/.claude/settings.json` exists
- **WHEN** it writes `settings.json` and creates a new file in `~/.claude`
- **THEN** the write to `settings.json` SHALL fail and leave it unchanged
- **AND** the new file SHALL be created

#### Scenario: A missing locked path is created empty and sealed

- **GIVEN** `~/.claude/CLAUDE.md` and `~/.claude/rules` do not exist
- **WHEN** a Claude Session starts and tries to write either
- **THEN** the Session SHALL start
- **AND** `CLAUDE.md` SHALL exist and stay empty, and a file under `rules` SHALL not exist

#### Scenario: A locked path that cannot be sealed refuses the start

- **GIVEN** a locked path that exists but cannot be made immutable, or a sandbox that cannot keep its mounts private
- **WHEN** a Session starts
- **THEN** the agent SHALL NOT run and the start SHALL fail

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

### Requirement: A Session lists runs on its worktree's origin or a task repo

`gh run list` and `gh pr list` MAY carry `-R <owner/name>` or `--repo <owner/name>`, once, without a number. The broker SHALL resolve that slug as it does for every other `gh` shape: it MUST equal, ignoring case, the `git remote get-url origin` slug of the Session's worktree or of a repo listed under `[[task]]` in the harness config, the broker SHALL pass that origin as git spells it after `--repo`, never the agent's string, and it MUST refuse any other slug, naming the harness config, without starting `gh`. A `run list` or `pr list` without `-R` SHALL run as before, in the Session's worktree against its own origin, with no `--repo`.

`run list`, and no other shape, MAY also carry each of these once:
- `--workflow <name>`, where the name is one argument of letters, digits, `.`, `_`, and `-` that does not start with `-`.
- `--branch <name>`, where the name is one argument of letters, digits, `.`, `_`, `-`, and `/` that does not start with `-`.
- `--commit <sha>`, where the sha is 7 to 40 hexadecimal digits.

The broker SHALL put the accepted filters on the `gh` command line it composes, after `--repo` when there is one and after `--limit`. A filter on any other shape, `run view` and `run watch` among them, a filter given twice or with any other value, and every other flag, `--json`, `--jq`, `--template`, `--status`, `--event`, `--user`, and `--all` among them, MUST be refused without starting `gh`. Each list SHALL be an executed run Step whose lever is verified; each refusal SHALL be a refused run Step.

`~/.config/gh` SHALL stay hidden from the Session, and the broker SHALL keep running `gh`. The harness prompt SHALL say that `gh run list -R <owner/name>` lists runs for the worktree's origin or a `[[task]]` repo, that `--workflow`, `--branch`, and `--commit` narrow that list, and that `run view` and `run watch` take the id from that list and the same `-R`.

#### Scenario: A Session lists the deploy runs of a task repo

- **GIVEN** a Session whose worktree's origin is `self/repo`, and a repo under `[[task]]` whose origin is `git@github.com:Owner/Mono.git`
- **WHEN** it runs `gh run list -R owner/mono --workflow deploy.yml --branch release/next --commit abc1234`
- **THEN** the broker SHALL run `gh run list --repo Owner/Mono --workflow deploy.yml --branch release/next --commit abc1234` in the Session's worktree
- **AND** the run Step SHALL be verified

#### Scenario: Another repository is refused

- **WHEN** a Session runs `gh run list -R other/repo` or `gh pr list -R other/repo`, and `other/repo` is neither its worktree's origin nor a `[[task]]` repo's
- **THEN** the broker SHALL refuse it, saying it is not the origin of this Session's worktree or of a repo under `[[task]]`
- **AND** `gh` MUST NOT be started
- **AND** the run Step SHALL be refused

#### Scenario: A list without -R is unchanged

- **WHEN** a Session runs `gh run list --limit 5`
- **THEN** the broker SHALL run `gh run list --limit 5` in the Session's worktree, with no `--repo`

#### Scenario: A bad filter or another flag is refused

- **WHEN** a Session runs `gh run list --commit xyz1234`, `gh run list --commit abc12`, `gh run list --branch -x`, `gh run list --status success`, `gh pr list --branch next`, or `gh run view 9 --workflow deploy.yml`
- **THEN** the broker SHALL refuse it
- **AND** `gh` MUST NOT be started

### Requirement: A confined Claude start never runs in bypassPermissions

When the broker starts the claude agent confined, as a launch, a child, a task, or an assignment runner, it SHALL prepare its arguments before any `--` before it confines the agent, whether or not they include `-p` or `--print`:

- It SHALL remove `--dangerously-skip-permissions`.
- It SHALL remove `--permission-mode bypassPermissions`, both the flag and the `bypassPermissions` value that belongs to it, and `--permission-mode=bypassPermissions`.
- When no other `--permission-mode` remains, it SHALL add one before any `--`: `--permission-mode default` when the arguments include neither `-p` nor `--print`, so the person at the keyboard gets Claude's own prompts, and `--permission-mode dontAsk` when they include `-p` or `--print`, so a tool that is not allowed fails closed instead of waiting for nobody. A mode the requester passed, other than `bypassPermissions`, such as `acceptEdits`, `plan`, or `default`, SHALL stay, and the broker SHALL NOT add a mode on top of it.
- When the arguments include `-p` or `--print`, for each of Bash, Read, Glob, and Grep that the arguments do not already allow through `--allowedTools` or `--allowed-tools`, it SHALL add it, as one `--allowedTools=<tools>` argument before any `--`. A tool with a rule, such as `Bash(git *)`, SHALL NOT count as allowing the whole tool. Edit, Write, and every other argument SHALL stay as the requester passed them.

Claude reads a permission mode from the operator's settings only when `--permission-mode` gives none, so the added mode is what keeps a `defaultMode` of `bypassPermissions` in `~/.claude/settings.json` from reaching a confined start. The broker SHALL NOT copy or rewrite that settings file, SHALL NOT set `CLAUDE_CONFIG_DIR`, and SHALL NOT write a settings file that contains `bypassPermissions`. The user namespace, the read-only mounts, the capability drop, and the Landlock policy SHALL be unchanged, and the agent SHALL stay uid 0 inside its namespace, so the worktree stays read-only and a repo edit goes through `c3po ast`.

The root session's unconfined agent SHALL get its arguments unchanged, with no permission mode added: its uid is the operator's real uid, and the settings bypass is wanted there. Codex and Grok arguments SHALL be unchanged.

The harness prompt SHALL say that Claude inside the harness does not run in `bypassPermissions`, because the process is uid 0 and the harness is the gate, and that a bare `claude` starts in `default` mode. It SHALL say that the harness allows a headless Claude task Bash so `c3po ast`, `c3po harness`, and `aws` run, and that the sandbox and the broker decide what those commands may do. It SHALL say that a task does not read another session's scratch, that it copies an object it needs with `aws s3 sync` into its own scratch, and that it learns the profile names with `aws configure list-profiles`.

#### Scenario: A bare claude starts in default mode

- **GIVEN** the operator's `~/.claude/settings.json` has `permissions.defaultMode` set to `bypassPermissions`
- **WHEN** the operator types `claude` with no arguments in a managed tmux session
- **THEN** Claude's arguments SHALL NOT include `--dangerously-skip-permissions` or `bypassPermissions`
- **AND** they SHALL include `--permission-mode default` after the harness prompt
- **AND** Claude SHALL start instead of refusing the bypass as uid 0

#### Scenario: A headless task drops the bypass and fails closed

- **GIVEN** a Session that asks for a task with `claude -- -p "map the export" --dangerously-skip-permissions --permission-mode bypassPermissions`
- **WHEN** the broker starts the task's Claude
- **THEN** Claude's arguments SHALL NOT include `--dangerously-skip-permissions` or `bypassPermissions`
- **AND** they SHALL allow Bash, Read, Glob, and Grep
- **AND** they SHALL include `--permission-mode dontAsk`
- **AND** `-p "map the export"` SHALL be passed unchanged

#### Scenario: A requester's own permission mode is kept

- **WHEN** a confined Claude start, interactive or headless, passes `--permission-mode acceptEdits`
- **THEN** its arguments SHALL keep `--permission-mode acceptEdits`
- **AND** the broker SHALL NOT add `--permission-mode default` or `--permission-mode dontAsk`

#### Scenario: A requester's own allowed tools are kept

- **WHEN** a headless Claude start passes `--allowedTools Bash,Edit`
- **THEN** its arguments SHALL keep `--allowedTools Bash,Edit`
- **AND** the broker SHALL add only Read, Glob, and Grep

#### Scenario: The root session's Claude keeps the operator's settings

- **WHEN** the root session runs its Claude unconfined
- **THEN** Claude SHALL get its arguments unchanged after the root prompt, with no `--permission-mode` added

#### Scenario: Codex and Grok are unchanged

- **WHEN** the broker starts Codex or Grok confined
- **THEN** the agent SHALL get its arguments unchanged after the harness prompt, including `--dangerously-skip-permissions` or `--permission-mode bypassPermissions` when the requester passed them

#### Scenario: The sandbox still bounds a headless task

- **WHEN** a headless Claude task tries to read a path the sandbox hides, such as `~/.aws` or an SSH key
- **THEN** the read SHALL fail
- **AND** an `aws s3 sync` from an `s3://` source into the task's own scratch SHALL go to the broker

#### Scenario: The prompt names the confined-Claude rule

- **WHEN** any harnessed agent starts
- **THEN** its prompt SHALL say that Claude inside the harness does not run in `bypassPermissions` because the process is uid 0 and the harness is the gate, and that a bare `claude` starts in `default` mode
- **AND** it SHALL say that the harness allows a headless task Bash, that a task copies an object with `aws s3 sync` into its own scratch, and that `aws configure list-profiles` names the profiles

### Requirement: Inside a Session aws is the shim

The Session's bin SHALL be first on its agent's PATH. The bin SHALL also hold `path.sh`, a file that is not executable and that puts the bin first on PATH when it is not already first, and the agent's environment SHALL set `BASH_ENV` and `ENV` to it, in place of any inherited value. A bash script, or an `sh` that reads `ENV`, SHALL then find the bin's `aws` before `~/.local/bin/aws` even when the PATH it inherits has `~/.local/bin` first. `~/.local/bin/aws` SHALL NOT be changed. The harness prompt SHALL say that inside a Session `aws` is the shim even when `~/.local/bin` is also on PATH.

#### Scenario: A script finds the shim after a shell prepends ~/.local/bin

- **GIVEN** a Session and a PATH whose first directory holds the real `aws`, followed by the Session's PATH
- **WHEN** bash starts a script with the Session's `BASH_ENV`
- **THEN** `command -v aws` in the script SHALL be the Session's `aws` shim

### Requirement: The broker runs the operator's aws for a Session

Each Session's bin SHALL hold an `aws` shim, beside the `nebula`, `gh`, and `tesseract` shims, that runs `c3po harness aws`. Inside a Session, `aws <args>` SHALL ask the broker with the operation `aws`. Outside a Session, `c3po harness aws` SHALL exec the real `aws`, resolved on PATH past the shims.

The broker SHALL run the real `aws` from the operator's PATH with the Session's arguments, in the request's working directory or else the Session's worktree, with the operator's environment and home, stdin empty, and no pager, so the CLI reads the operator's `~/.aws` there. It SHALL return aws's stdout, stderr, and exit status to the Session. It SHALL run aws as the operator, the way a terminal would, with no Landlock fence or namespace of its own.

The broker SHALL NOT judge the command. It SHALL NOT refuse a subcommand, an operation, a flag, a bucket, a cluster, an instance, a role, a policy document, or a local path, and it SHALL NOT run an account check first. The request SHALL carry only the arguments and the working directory, so no session-supplied credential reaches the broker's aws. `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `AWS_SESSION_TOKEN`, and `AWS_SHARED_CREDENTIALS_FILE` SHALL NOT be in any Session's environment.

The broker SHALL NOT read an `[aws]` table in the harness config. A config that still holds `[[aws.upload]]`, `[[aws.task]]`, `[[aws.command]]`, or `[[aws.policy]]` entries SHALL load, and no new key SHALL be required.

Each request SHALL be an executed run Step whose detail is the command line, with an `aws` check, the exit, and a reversible lever: the broker ran the operator's CLI and did not judge it. When the broker cannot find or start aws, the request SHALL be a refused run Step with the guard `aws`. The Step SHALL NOT hold aws's output.

The Session's Landlock policy SHALL be unchanged: `~/.aws` SHALL stay hidden from the Session. Beside the `c3po pass` sentence, the harness prompt SHALL say in one sentence that `aws` in a session is the operator's AWS CLI, that the broker runs it, and that the session does not read `~/.aws`. The prompt SHALL NOT describe uploads, ECS tasks, SSM commands, IAM policies, or read-only aws.

#### Scenario: An agent runs the operator's aws

- **WHEN** an agent in a Session runs `aws s3 sync <scratch>/out s3://b/p --profile p`, `aws ecs run-task --cluster c --task-definition f --profile p`, `aws ssm send-command --instance-ids i-1 --document-name d --profile p`, `aws iam put-role-policy --role-name r --policy-name n --policy-document <json> --profile p`, `aws secretsmanager get-secret-value --secret-id s --profile p`, or `aws logs get-log-events --log-group-name g --log-stream-name s --start-from-head`
- **THEN** the broker SHALL run that aws command line unchanged with the operator's environment and home
- **AND** aws's stdout and exit status SHALL reach the Session
- **AND** each SHALL be an executed run Step with a reversible lever

#### Scenario: ~/.aws stays hidden from the Session

- **WHEN** a Session reads `~/.aws/config` or lists `~/.aws`
- **THEN** the read SHALL fail
- **AND** the Session's environment SHALL hold no AWS credential variable, even when the operator's does

#### Scenario: An old aws table still loads

- **GIVEN** a harness config that holds `[[aws.upload]]`, `[[aws.task]]`, `[[aws.command]]`, and `[[aws.policy]]` entries with `[[aws.policy.allow]]` rows
- **WHEN** the broker loads it
- **THEN** it SHALL load
- **AND** an `ecs run-task` on a cluster no entry names SHALL run all the same

#### Scenario: The prompt names aws

- **WHEN** any harnessed agent starts
- **THEN** its prompt SHALL say that `aws` in a session is the operator's AWS CLI, that the broker runs it, and that the session does not read `~/.aws`
- **AND** it SHALL NOT say that an upload, `ecs run-task`, `ssm send-command`, or `iam put-role-policy` needs the harness config

### Requirement: A read-only agent command opens no Session

Inside a confined Session, `claude`, `codex`, or `grok` with exactly one of `--help`, `-h`, `help`, `--version`, or `version`, and `grok export` with its arguments, SHALL go to the broker as the operation `agentread` and SHALL NOT open a child Session. The broker SHALL run the agent's real binary with the operator's environment and the agent's account home, under `c3po __confine` with a policy whose only writable path is the calling Session's scratch and whose Hidden paths are the Host's, in the scratch, and SHALL return its stdout, stderr, and exit status. The agent's state SHALL be readable to it and SHALL NOT be writable. For `grok export`, an output path or a `--debug-file` outside the calling Session's scratch, `--clipboard`, `-c`, `--leader-socket`, and any other flag SHALL be refused, and grok SHALL NOT start. A relative path SHALL be read from the request's directory. Each request SHALL be a run Step with a verified lever. A refusal SHALL be a refused run Step with the guard `agentread`. Every other argument list, a prompt among them, SHALL still open a confined child Session.

#### Scenario: grok --help and grok export open no Session

- **GIVEN** a confined Session
- **WHEN** its agent runs `grok --help`, `grok version`, and `grok export <id> <scratch>/t.md`
- **THEN** each SHALL print what the real grok printed
- **AND** the number of Sessions SHALL be unchanged

#### Scenario: An export outside the scratch is refused

- **WHEN** a Session runs `grok export <id> <worktree>/t.md` or `grok export <id> --clipboard`
- **THEN** the broker SHALL refuse it with the guard `agentread`
- **AND** grok SHALL NOT run

#### Scenario: A prompt still starts a child

- **WHEN** a Claude Session runs `grok "fix the build"`
- **THEN** the broker SHALL open a confined Grok child Session

### Requirement: The broker runs the operator's container CLIs

Each Session's bin SHALL hold `docker`, `podman`, and `supabase` shims that run `c3po harness docker`, `c3po harness podman`, and `c3po harness supabase`. Inside a Session each SHALL ask the broker with the operation `container`, the program name first. Outside a Session each SHALL exec the real program on PATH past the shims. The broker SHALL run the real program from the operator's PATH with the Session's arguments, with the operator's environment, home, and groups, stdin empty, outside any namespace and Landlock, for at most 30 minutes, in the request's directory when it is inside the Session's worktree, scratch, or build directory and otherwise in the worktree. It SHALL NOT judge the command. It SHALL return stdout, stderr, and the exit status. Each request SHALL be an executed run Step with a reversible lever. A missing program SHALL be a refused run Step with the guard `container` and exit 127. `/run/docker.sock` and `$XDG_RUNTIME_DIR/docker.sock` SHALL stay hidden from the Session, and the broker SHALL NOT proxy the socket.

#### Scenario: docker runs as the operator

- **WHEN** a Session runs `docker ps -a`, `podman run --rm alpine true`, or `supabase status`
- **THEN** the broker SHALL run the operator's program with those arguments and its output SHALL reach the Session
- **AND** each SHALL be an executed run Step with a reversible lever

#### Scenario: The socket stays hidden

- **WHEN** a Session connects to or reads the docker socket itself
- **THEN** it SHALL fail

#### Scenario: A missing program is exit 127

- **WHEN** the operator's PATH has no podman and a Session runs `podman ps`
- **THEN** the exit status SHALL be 127 and the Step SHALL be refused with the guard `container`

### Requirement: gh api runs a GET

The broker SHALL run `gh api <endpoint>` for a Session, with at most one `-X GET` or `--method GET`, as `gh api --method GET <endpoint>` with the operator's keyring, in the Session's worktree. The endpoint SHALL be one argument that does not start with `-` and MAY hold `?`, `&`, and `=`. It SHALL NOT hold `!`, `$`, a backtick, `;`, `|`, `<`, `>`, or a newline. Any other method, `-f`, `-F`, `--field`, `--raw-field`, `--input`, `--jq`, `--template`, `--paginate`, any other flag, and a second positional SHALL be refused. Every other gh shape SHALL keep its metacharacter ban. A gh request SHALL be taken from the Session's worktree, scratch, or build directory. `~/.config/gh` SHALL stay hidden and `GH_TOKEN` SHALL stay out of the Session. A `gh api` read SHALL be a verified run Step.

#### Scenario: A GET with a query string runs

- **WHEN** a Session runs `gh api 'orgs/wiom-tech/repos?sort=pushed&per_page=15'` or `gh api -X GET user`
- **THEN** the broker SHALL run gh with `api --method GET` and that endpoint

#### Scenario: A write is refused

- **WHEN** a Session runs `gh api -X POST repos/o/r/issues`, `gh api repos/o/r/issues -f title=x`, or `gh api user extra`
- **THEN** the broker SHALL refuse it and gh SHALL NOT run

### Requirement: c3po pass map names what each credential reaches

`c3po pass map` SHALL read `~/.config/c3po/github.toml` (`$XDG_CONFIG_HOME/c3po/github.toml` when that is absolute), a list of `[[credential]]` tables each with `name`, `orgs`, and `repos`, and print one line per credential: the name, then the orgs, then the repos. It SHALL NOT read a token or run nebula. A missing file SHALL exit 0 and print one line saying no map has been written and naming the path. A file that does not parse, a credential with no name, or a key other than `name`, `orgs`, and `repos` SHALL exit 1. Inside a Session the command SHALL go to the broker as the operation `passmap`, which reads the operator's file outside the sandbox and records a verified run Step. `~/.config/c3po/pass` SHALL stay hidden.

#### Scenario: The map prints names only

- **GIVEN** a map naming `GH_PERSONAL_PAT` with org `wiom-labs` and repo `wiom-labs/monorepo`
- **WHEN** a Session runs `c3po pass map`
- **THEN** it SHALL print `GH_PERSONAL_PAT`, `wiom-labs`, and `wiom-labs/monorepo` and no secret

#### Scenario: No map

- **WHEN** the file is missing
- **THEN** `c3po pass map` SHALL exit 0 and print that no map has been written, with the path

#### Scenario: A malformed map

- **WHEN** the file holds a `token` key or does not parse
- **THEN** `c3po pass map` SHALL exit 1

### Requirement: A [[task]] repo takes a task from every agent

A Session SHALL open a task on a repo listed under `[[task]]` with claude, codex, or grok. The `agents` field SHALL still parse and SHALL NOT grant or refuse. A repo not listed under `[[task]]` SHALL still be refused with the guard `task_scope`. The prompt SHALL say that a repo not listed under `[[task]]` is read-only.

#### Scenario: Claude opens a task on a repo listed for grok

- **GIVEN** `[[task]] repo = R` with `agents = ["grok"]`
- **WHEN** a Claude Session asks for a task on R with claude
- **THEN** the broker SHALL open the task Session

### Requirement: A Session's environment names its directories

`agentEnv` SHALL export `C3PO_SCRATCH` and `C3PO_WORKTREE` as absolute paths, `MISE_STATE_DIR` as `<build>/mise-state`, and `BUN_INSTALL_CACHE_DIR` as `<build>/bun-cache`. It SHALL NOT change `HOME` or `XDG_STATE_HOME`.

#### Scenario: The variables are set

- **WHEN** an agent starts in a Session
- **THEN** its environment SHALL hold those four variables and the operator's `HOME`

### Requirement: The home directory is searchable and Hidden paths stay hidden

Inside a Session, a directory owned by the operator with mode `0700` SHALL be searchable, so `getcwd` SHALL work when the working directory is under it. Every Hidden path SHALL stay `EACCES`. The Session's worktree and scratch SHALL be readable. A directory that holds a Hidden path SHALL NOT be granted `READ_DIR`, so `ls ~` SHALL fail.

#### Scenario: A cwd under a 0700 directory

- **GIVEN** a `0700` directory the operator owns, with a directory beneath it
- **WHEN** a confined process changes into that directory and calls `getcwd`
- **THEN** it SHALL get the path
- **AND** reading a Hidden file SHALL fail with `EACCES`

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

