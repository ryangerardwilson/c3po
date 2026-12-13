# harness-runtime Specification

## Purpose
TBD - created by archiving change bare-agent-names-are-managed-sessions. Update Purpose after archive.
## Requirements
### Requirement: A bare agent name is the launcher
`c3po claude`, `c3po codex`, and `c3po grok` SHALL remain the only way an agent starts, and the bare names `claude`, `codex`, and `grok` SHALL be that way. The install SHALL write Omarchy's account dispatchers (`~/.local/state/omarchy/agent-accounts/bin/claude`, `codex`, `grok`, for each installed agent) so each sets `CLAUDE_CONFIG_DIR`, `CODEX_HOME`, or `GROK_HOME` and its `OMARCHY_AGENT_<AGENT>_HOME` pin from `omarchy-agent-account-home` when the variable is unset, as Omarchy's dispatcher does, and then runs `c3po <agent>` with its arguments unchanged. When the variable is unset as c3po starts, c3po SHALL set it the same way before it looks up the agent's program. The program SHALL be the first on PATH that is not a c3po shim, an account wrapper, or in that dispatcher directory. An account home other than the default SHALL be the agent's writable state inside a sandbox, with the settings files the default state locks locked there too.

#### Scenario: A bare name selects its account and reaches c3po
- **GIVEN** the dispatchers c3po wrote lead PATH and `omarchy-agent-account-home claude` prints `/accounts/claude`
- **WHEN** the operator types `claude --resume a`
- **THEN** `c3po claude --resume a` SHALL run with `CLAUDE_CONFIG_DIR=/accounts/claude`

#### Scenario: The account is set before the program is chosen
- **GIVEN** `CLAUDE_CONFIG_DIR` is unset and a `claude` sits in the dispatcher directory ahead of the real one
- **WHEN** `c3po claude` starts the agent
- **THEN** the real `claude` SHALL run with `CLAUDE_CONFIG_DIR` set from `omarchy-agent-account-home`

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

### Requirement: The broker runs AWS reads for a Session

Each Session's bin SHALL hold an `aws` shim, beside the `nebula`, `gh`, and `tesseract` shims, that runs `c3po harness aws`. Inside a Session, `aws <args>` SHALL ask the broker with the operation `aws`. Outside a Session, `c3po harness aws` SHALL exec the real `aws`, resolved on PATH past the shims.

The broker SHALL run the real `aws <args>` outside the Session's sandbox with the operator's environment and home, so the CLI reads the operator's `~/.aws` there, with stdin empty, and SHALL return its stdout, stderr, and exit status. It SHALL run it under a Landlock fence that lets it write only the Session's scratch, build, and worktree directories and `~/.aws`. The request SHALL carry only the arguments and the working directory, so no session-supplied credential reaches it, and `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `AWS_SESSION_TOKEN`, and `AWS_SHARED_CREDENTIALS_FILE` SHALL NOT be in any Session's environment. The broker SHALL NOT choose a profile: the Session passes `--profile`.

These SHALL be reads: `help`, `--version`, `sts` operations other than those that issue a credential, `configure list-profiles`, `configure get <name>` for a name other than `aws_access_key_id`, `aws_secret_access_key`, and `aws_session_token`, `sso list-accounts`, `sso list-account-roles`, `cloudtrail lookup-events`, a service operation whose name starts with `get`, `list`, `describe`, or `head` and that does not issue a credential or return a secret, and `s3 ls`, `s3 cp`, and `s3 sync` from an `s3://` source to a local destination or, for `s3 cp`, to `-`. A flag whose name starts with a change word, such as `--start-from-head` or `--start-time`, SHALL NOT make a read a change. A read needs no entry in the harness config.

The broker MUST refuse, without starting aws:
- `login`, `logout`, `history`, `sso` other than `sso list-accounts` and `sso list-account-roles`, and `configure` other than `configure list-profiles` and `configure get`, saying that the operator runs `aws login` in their own terminal because the Session has no desktop. The refusal MUST NOT say that the config is root-owned.
- An operation whose name starts with the word `create`, `delete`, `put`, `update`, `modify`, `terminate`, `stop`, `start`, `upload`, `deploy`, `invoke`, or `run`, other than an `ecs run-task` or an `iam put-role-policy` the harness config names; the flag `--delete`; `s3 mb`, `s3 rb`, `s3 rm`, and `s3 mv`; `iam attach-role-policy`, which is not a read; `ssm start-session`, which is a shell on the operator's machines; and `ssm send-command` and `ssm get-command-invocation` other than those an `[[aws.command]]` entry names.
- An operation that issues a credential or token or returns a secret, such as `sts assume-role`, `sts get-session-token`, `ecr get-login-password`, `rds generate-db-auth-token`, and `secretsmanager get-secret-value`, and the flags `--endpoint-url` and `--debug`, which would send or print the operator's session token.
- An `s3 cp` or `s3 sync` to an `s3://` destination that the harness config does not name, and a local path in the arguments, resolved from the Session's working directory with symlinks followed, that is not inside the Session's scratch, build, or worktree directory.
- Any other operation, because the broker cannot tell that it only reads.

A refusal SHALL be a refused run Step with the guard `aws`. A read SHALL be an executed run Step whose lever is verified and whose detail is the command line; the Step MUST NOT hold secret material.

The Session's Landlock policy SHALL be unchanged: `~/.aws` SHALL stay hidden from the Session. The harness prompt SHALL say, beside the `c3po pass` sentence, that the agent reads AWS with `aws`, which the broker runs against the operator's profiles, that the agent does not read `~/.aws`, and that the operator runs `aws login` in their own terminal.

#### Scenario: An agent reads AWS

- **GIVEN** an agent in a Session
- **WHEN** it runs `aws s3 ls --profile ade`, `aws logs get-log-events --start-from-head ...`, a read with `--start-time`, `aws cloudtrail lookup-events`, `aws sso list-account-roles`, or `aws configure get sso_role_name`
- **THEN** the broker SHALL run the real command outside the sandbox with the operator's environment and home
- **AND** the agent SHALL get its stdout and exit status
- **AND** `~/.aws` SHALL stay unreadable in the Session
- **AND** the run Step SHALL be verified

#### Scenario: aws login is the operator's

- **WHEN** an agent in a Session runs `aws login`, `aws sso login --profile ade`, or `aws configure set region x`
- **THEN** the broker SHALL refuse it as a refused run Step with the guard `aws`, saying the operator runs `aws login` in their own terminal
- **AND** aws SHALL NOT run

#### Scenario: A change to the account is refused

- **WHEN** an agent in a Session runs `aws ec2 terminate-instances --instance-ids i-1`, `aws s3 rm s3://b/k`, `aws s3 sync s3://b/p . --delete`, `aws logs start-export-task ...`, or `aws ssm start-session --target i-1`
- **THEN** the broker SHALL refuse it and aws SHALL NOT run

#### Scenario: A download lands only in the Session

- **WHEN** an agent in a Session runs `aws s3 cp s3://b/k <path>`
- **THEN** the broker SHALL run it when `<path>` is inside the Session's scratch, build, or worktree directory, with no `[[aws.upload]]` entry in the harness config
- **AND** SHALL refuse it, without starting aws, when `<path>` is anywhere else or is a symlink that leads anywhere else

#### Scenario: The prompt names aws

- **WHEN** any harnessed agent starts
- **THEN** its prompt SHALL say that the agent reads AWS with `aws`, that the broker runs it against the operator's profiles, that the agent does not read `~/.aws`, and that the operator runs `aws login` in their own terminal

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

### Requirement: The broker runs an upload or an ECS task the operator's config names

The harness config MAY hold `[[aws.upload]]` entries, each with `profile`, `account`, `bucket`, and `prefix`, and `[[aws.task]]` entries, each with `profile`, `account`, `cluster`, and `family`. The config loader SHALL refuse an entry with an empty field, an `account` that is not twelve digits, a `bucket` that is not an S3 bucket name, a `prefix` that does not end in `/` or holds an empty, `.`, or `..` segment, or a `family` that holds `:`. The c3po repository SHALL NOT name a bucket, cluster, family, or account.

The broker SHALL run `aws s3 cp` or `aws s3 sync`, `--dryrun` included, to an `s3://` destination only when all of these hold:
- the source is a local path, resolved from the Session's working directory with symlinks followed, inside the Session's scratch, build, or worktree directory, and no symlink under it leads out of those directories
- the destination is `s3://<bucket>/<prefix>` followed by a key with no `.` or `..` segment, for one `[[aws.upload]]` entry
- `--profile` is given once and is that entry's profile

The broker SHALL run `aws ecs run-task` only when all of these hold:
- `--cluster` is given once and is an `[[aws.task]]` entry's cluster
- `--task-definition` is given once and is that entry's family or `<family>:<revision>` with a numeric revision
- `--profile` is given once and is that entry's profile

Other flags, such as `--region`, `--launch-type`, `--network-configuration`, and `--overrides`, MAY be present, and a `file://` input among them SHALL stay inside the Session. The broker SHALL NOT keep a second list of subnets or security groups.

Before it runs an allowed upload or task, the broker SHALL run `aws sts get-caller-identity --profile <profile> --output json` with the operator's environment and SHALL refuse, without running the upload or task, unless that command succeeds and its `Account` is exactly the entry's `account`. The broker SHALL run the upload or task with every path the Host hides from a sandbox, other than `~/.aws`, hidden from aws as well.

Every other upload, `ecs start-task`, `ecs stop-task`, `ec2 run-instances`, `ssm start-session`, and every other operation that starts with `run` SHALL stay refused. With no `[[aws.upload]]` or `[[aws.task]]` entry, the broker SHALL refuse every upload and every `run` as it does a change.

An allowed upload or task SHALL be an executed run Step whose detail is the command line, with an `account` check, and whose lever is reversible: the broker uploaded objects or started a task and did not judge them. A refusal SHALL be a refused run Step with the guard `aws`.

The harness prompt SHALL say that an upload and `ecs run-task` run only when the operator's harness config names that bucket prefix or that cluster and task family, and the profile's account matches, and that every other upload and every other `run` stay refused.

#### Scenario: An upload to a configured prefix runs

- **GIVEN** an `[[aws.upload]]` entry with profile `rebuild`, account `490164024017`, bucket `rebuild-uploads-386c363`, and prefix `legacy-import/`, and the profile `rebuild` is account `490164024017`
- **WHEN** an agent in a Session runs `aws s3 sync <scratch>/legacy s3://rebuild-uploads-386c363/legacy-import/ --profile rebuild`, with or without `--dryrun`
- **THEN** the broker SHALL run `aws sts get-caller-identity --profile rebuild` and then the sync
- **AND** the run Step SHALL be executed with a reversible lever

#### Scenario: An upload anywhere else is refused

- **GIVEN** the same entry
- **WHEN** an agent uploads to another bucket, to `s3://rebuild-uploads-386c363/other/`, from a source outside the Session, from a source holding a symlink that leads outside it, or with another profile
- **THEN** the broker SHALL refuse it with the guard `aws`
- **AND** aws SHALL NOT start

#### Scenario: A configured ECS task runs

- **GIVEN** an `[[aws.task]]` entry with profile `rebuild`, account `490164024017`, cluster `ade-rebuild`, and family `ade-rebuild-api`, and the profile `rebuild` is account `490164024017`
- **WHEN** an agent in a Session runs `aws ecs run-task --cluster ade-rebuild --task-definition ade-rebuild-api:7 --launch-type FARGATE --network-configuration <json> --overrides <json> --profile rebuild`
- **THEN** the broker SHALL run it after the identity check, as an executed run Step with a reversible lever

#### Scenario: Any other task or shell is refused

- **GIVEN** the same entry
- **WHEN** an agent runs `ecs run-task` on another cluster or another family, `ecs start-task`, `ecs stop-task`, `ec2 run-instances`, or `ssm start-session`
- **THEN** the broker SHALL refuse it and aws SHALL NOT start

#### Scenario: Another account is refused

- **GIVEN** an entry whose account is `490164024017`
- **WHEN** `aws sts get-caller-identity --profile rebuild` reports another account, or fails
- **THEN** the broker SHALL refuse the upload or task with the guard `aws`
- **AND** the upload or task SHALL NOT run

#### Scenario: No entry, no upload or task

- **GIVEN** a harness config with no `[[aws.upload]]` and no `[[aws.task]]`
- **WHEN** an agent uploads to any `s3://` destination or runs `ecs run-task`
- **THEN** the broker SHALL refuse it as before and aws SHALL NOT start

### Requirement: Inside a Session aws is the shim

The Session's bin SHALL be first on its agent's PATH. The bin SHALL also hold `path.sh`, a file that is not executable and that puts the bin first on PATH when it is not already first, and the agent's environment SHALL set `BASH_ENV` and `ENV` to it, in place of any inherited value. A bash script, or an `sh` that reads `ENV`, SHALL then find the bin's `aws` before `~/.local/bin/aws` even when the PATH it inherits has `~/.local/bin` first. `~/.local/bin/aws` SHALL NOT be changed. The harness prompt SHALL say that inside a Session `aws` is the shim even when `~/.local/bin` is also on PATH.

#### Scenario: A script finds the shim after a shell prepends ~/.local/bin

- **GIVEN** a Session and a PATH whose first directory holds the real `aws`, followed by the Session's PATH
- **WHEN** bash starts a script with the Session's `BASH_ENV`
- **THEN** `command -v aws` in the script SHALL be the Session's `aws` shim

### Requirement: The broker runs an SSM command the operator's config names

The harness config MAY hold `[[aws.command]]` entries, each with `profile`, `account`, `instance`, and `document`. The config loader SHALL refuse an entry with an empty field, an `account` that is not twelve digits, an `instance` that is not `i-` followed by 8 to 17 hexadecimal digits, or a `document` that holds a space. The c3po repository SHALL NOT name an account or an instance.

The broker SHALL run `aws ssm send-command` only when all of these hold, for one `[[aws.command]]` entry:
- `--profile` is given once and is the entry's profile
- `--instance-ids` is given once with one value, the entry's instance, and no other instance id follows it
- `--document-name` is given once and is the entry's document
- every other flag is `--parameters`, `--comment`, or a global flag such as `--region` or `--output`, so the command names no target, no other instance, and no other document

The broker SHALL run `aws ssm get-command-invocation` only when `--profile` is given once and is an `[[aws.command]]` entry's profile, `--instance-id` is given once and is that entry's instance, `--command-id` is given once, and every other flag is `--plugin-name` or a global flag.

`--cli-input-json` and `--cli-input-yaml` SHALL be refused for both. A `file://` input among the flags SHALL stay inside the Session.

Before it runs an allowed command, the broker SHALL run `aws sts get-caller-identity --profile <profile> --output json` with the operator's environment and SHALL refuse, without running the command, unless that command succeeds and its `Account` is exactly the entry's `account`.

`ssm start-session` SHALL stay refused by name, whether or not an entry exists. With no `[[aws.command]]` entry, the broker SHALL refuse `ssm send-command` and `ssm get-command-invocation` as it does a change. An `[[aws.command]]` entry SHALL NOT let the broker add an IAM policy; only an `[[aws.policy]]` entry names one.

An allowed command SHALL be an executed run Step whose detail is the command line, with an `account` check, and whose lever is reversible. A refusal SHALL be a refused run Step with the guard `aws`.

The harness prompt SHALL say that `ssm send-command` runs only when the harness config names that instance and document and the profile's account matches, and that `ssm start-session` stays refused. It SHALL say that `get-secret-value` stays refused.

#### Scenario: A configured SSM command runs

- **GIVEN** an `[[aws.command]]` entry with profile `prod-admin`, account `123456789012`, instance `i-0123456789abcdef0`, and document `AWS-RunShellScript`, and the profile `prod-admin` is account `123456789012`
- **WHEN** an agent in a Session runs `aws ssm send-command --instance-ids i-0123456789abcdef0 --document-name AWS-RunShellScript --parameters <commands> --comment export --profile prod-admin`
- **THEN** the broker SHALL run `aws sts get-caller-identity --profile prod-admin` and then the command
- **AND** the run Step SHALL be executed with a reversible lever

#### Scenario: The configured instance's invocation is read

- **GIVEN** the same entry
- **WHEN** an agent runs `aws ssm get-command-invocation --command-id <id> --instance-id i-0123456789abcdef0 --profile prod-admin`
- **THEN** the broker SHALL run it after the identity check

#### Scenario: Another instance, document, or target is refused

- **GIVEN** the same entry
- **WHEN** an agent runs `ssm send-command` with another instance, a second instance id, another document, `--targets`, `--cli-input-json`, or another profile, or `ssm get-command-invocation` for another instance
- **THEN** the broker SHALL refuse it with the guard `aws`
- **AND** aws SHALL NOT start

#### Scenario: start-session stays refused

- **GIVEN** the same entry
- **WHEN** an agent runs `aws ssm start-session --target i-0123456789abcdef0 --profile prod-admin`
- **THEN** the broker SHALL refuse it and aws SHALL NOT start

#### Scenario: No entry, no SSM command

- **GIVEN** a harness config with no `[[aws.command]]`
- **WHEN** an agent runs `ssm send-command`
- **THEN** the broker SHALL refuse it as before and aws SHALL NOT start

#### Scenario: A secret stays with the broker

- **WHEN** an agent in a Session runs `aws secretsmanager get-secret-value --secret-id <id>`
- **THEN** the broker SHALL refuse it as a credential operation and aws SHALL NOT start

### Requirement: The broker attaches an IAM role policy the operator's config names

The harness config MAY hold `[[aws.policy]]` entries, each with `profile`, `account`, and `role`, and one or more `[[aws.policy.allow]]` rows, each with `action` and `resource`. The config loader SHALL refuse an entry with an empty field or no `allow` row, an `account` that is not twelve digits, an `action` that is not `service:Action` with no wildcard, or a `resource` that is empty, is `*` alone, holds a space, or holds `*` anywhere but as its last character. A `resource` that ends in `*` SHALL name the prefix before the `*`. The c3po repository SHALL NOT name an account, role, bucket, or secret.

The broker SHALL run `aws iam put-role-policy` only when all of these hold, for one `[[aws.policy]]` entry:
- `--role-name` is given once and is the entry's role
- `--profile` is given once and is the entry's profile
- `--policy-name` is given once and is one token of letters, digits, and `+=,.@_-`
- `--policy-document` is given once and is a JSON document, or `file://` followed by a regular file inside the Session's scratch, build, or worktree directory, resolved from the Session's working directory with symlinks followed
- every other flag is a global flag, and no word follows the operation that is not a flag's value
- the document is one JSON object whose keys are only `Version`, `Id`, and `Statement`, and `Statement` is a non-empty list of objects
- every statement has `Effect` `Allow`, an `Action` and a `Resource` that are each a string or a non-empty list of strings, and no key but `Sid`, `Effect`, `Action`, and `Resource`
- for every statement, every pair of one of its actions and one of its resources is one `allow` row of that entry: the action is the row's action exactly, and the resource is the row's resource exactly or, when the row's resource ends in `*`, starts with the text before that `*`

The broker SHALL refuse, without starting aws, a document with `NotAction`, `NotResource`, `Principal`, `Condition`, an `Effect` other than `Allow`, an action with a wildcard, `*` among them, a resource the entry does not cover, a pair of action and resource that no one row names, a symlink out of the Session, or a file that is not regular. The broker SHALL read a `file://` document itself and SHALL pass aws the document it judged, encoded again as JSON, in place of the argument, so a file changed after the broker read it, or a key repeated in the JSON, cannot change what aws sends.

Before it runs an allowed policy, the broker SHALL run `aws sts get-caller-identity --profile <profile> --output json` with the operator's environment and SHALL refuse, without running the policy, unless that command succeeds and its `Account` is exactly the entry's `account`.

`iam attach-role-policy`, `iam put-user-policy`, `iam put-group-policy`, `iam delete-role-policy`, and every other operation that starts with `put` SHALL stay refused. With no `[[aws.policy]]` entry, the broker SHALL refuse `iam put-role-policy` as it does a change. `secretsmanager get-secret-value` SHALL stay refused whether or not a policy names it.

An allowed policy SHALL be an executed run Step whose detail is the command line, with an `account` check, and whose lever is reversible. A refusal SHALL be a refused run Step with the guard `aws`.

The harness prompt SHALL say that `iam put-role-policy` runs only when the harness config names that role and every action and resource in the document, and that `get-secret-value` stays refused.

#### Scenario: A configured role policy runs

- **GIVEN** an `[[aws.policy]]` entry with profile `prod-admin`, account `123456789012`, role `export-role`, and `allow` rows `secretsmanager:GetSecretValue` on a secret ARN and `s3:PutObject` on `arn:aws:s3:::export-bucket/dumps/*`, and the profile `prod-admin` is account `123456789012`
- **WHEN** an agent in a Session runs `aws iam put-role-policy --role-name export-role --policy-name export --policy-document file://<scratch>/policy.json --profile prod-admin`, and the document allows only those two rows
- **THEN** the broker SHALL run `aws sts get-caller-identity --profile prod-admin` and then the policy, with the document inline
- **AND** the run Step SHALL be executed with a reversible lever

#### Scenario: A document wider than the config is refused

- **GIVEN** the same entry
- **WHEN** the document adds `s3:GetObject`, `*`, another resource, `NotAction`, `Principal`, `Condition`, or `Deny`, or pairs an action with a resource that no one row names
- **THEN** the broker SHALL refuse it with the guard `aws`
- **AND** aws SHALL NOT start

#### Scenario: Another role or another policy operation is refused

- **GIVEN** the same entry
- **WHEN** an agent runs `iam put-role-policy` for another role or profile, or `iam put-user-policy`, `iam attach-role-policy`, or `iam delete-role-policy`
- **THEN** the broker SHALL refuse it and aws SHALL NOT start

#### Scenario: A document outside the Session is refused

- **GIVEN** the same entry
- **WHEN** `--policy-document` is `file://` a path outside the Session or a symlink in scratch that leads out of it
- **THEN** the broker SHALL refuse it and aws SHALL NOT start

#### Scenario: No entry, no role policy

- **GIVEN** a harness config with no `[[aws.policy]]`
- **WHEN** an agent runs `iam put-role-policy`
- **THEN** the broker SHALL refuse it as before and aws SHALL NOT start

#### Scenario: The secret stays refused

- **GIVEN** the same entry, whose rows name `secretsmanager:GetSecretValue`
- **WHEN** an agent in a Session runs `aws secretsmanager get-secret-value --secret-id <id>`
- **THEN** the broker SHALL refuse it as a credential operation and aws SHALL NOT start

