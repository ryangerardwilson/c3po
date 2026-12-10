## ADDED Requirements

### Requirement: The launcher is the only way an agent starts

`c3po claude`, `c3po codex`, and `c3po grok` SHALL be the only way an agent starts. PATH shims SHALL make the bare names `claude`, `codex`, and `grok` resolve to `c3po claude`, `c3po codex`, and `c3po grok`, with the remaining arguments unchanged. Outside the root tmux session the agent starts confined in a managed session; in the root session it is recorded and unconfined (requirements "A start outside root is a managed, confined Session" and, in harness-root, "An agent started in the root session is recorded and unconfined"). The launcher SHALL fetch the agent's credentials through nebula crypt on the broker side and SHALL place them only in the environment of the agent it starts. An agent started outside the launcher MUST NOT receive credentials. The 1Password service account token and the git signing key MUST NOT be visible inside a sandbox.

#### Scenario: A bare name goes through the launcher

- **GIVEN** the PATH shims are installed
- **AND** the shell is not in the root tmux session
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

### Requirement: Grok resume reopens its worktree

`c3po grok --resume`, `c3po grok -r`, `c3po grok --continue`, and `c3po grok -c` SHALL start Grok in the worktree of the Grok session being resumed. The arguments SHALL still be passed to Grok. With an id or a title, that session is resumed. With no name, or with `--resume=-N`, the Nth newest harness session of this repo is resumed, and a missing N is the newest. A session whose directory is not a harness worktree of this repo SHALL be refused. A worktree a Session still has open SHALL be refused.

#### Scenario: Resume by id reopens that worktree

- **GIVEN** a Grok session started in a harness worktree
- **WHEN** the operator runs `c3po grok --resume <id>`
- **THEN** Grok SHALL start in that same worktree
- **AND** no new worktree SHALL be created

#### Scenario: A session outside the harness is refused

- **GIVEN** a Grok session whose directory is the main checkout
- **WHEN** the operator runs `c3po grok --resume <id>` for it
- **THEN** the command SHALL fail
- **AND** that checkout SHALL NOT become the Session worktree

### Requirement: The broker is the only writer of a session worktree

The broker SHALL run outside the sandbox and SHALL be the only writer of a Session's worktree. Inside the sandbox the worktree SHALL be read-only. The agent and every process it spawns SHALL stay under a confinement that a process inside cannot drop. Inside the sandbox the scratch directory, the build directory, and the agent's own state directory SHALL be writable; the agent's settings files, its always-loaded instruction files (Claude's `~/.claude/CLAUDE.md` and `~/.claude/rules`, Codex's `~/.codex/AGENTS.md`), and the harness rules SHALL be read-only, while folder trust and the agent's own session data stay writable; other repos and other Sessions' worktrees SHALL be read-only or hidden; and the broker socket SHALL be reachable. A direct edit of a repo file from inside the sandbox MUST fail and MUST leave the file unchanged. This MUST hold whether or not a native hook ran. `c3po ast patch`, `create`, `append`, `delete`, `move`, and `apply` inside the sandbox SHALL be requests to the broker, which SHALL run each in the Session's worktree outside the sandbox, SHALL refuse a path outside that worktree, and SHALL record each request as a Step with its Checks. When a request writes, the broker SHALL record each file it names with its new hash, and with the empty hash for a file it removed.

#### Scenario: sed on a repo file fails

- **GIVEN** an agent running inside a sandbox
- **WHEN** it runs `sed -i` on a file in its Session's worktree
- **THEN** the command MUST fail
- **AND** the file MUST be unchanged

#### Scenario: An always-loaded instruction file is read-only

- **GIVEN** a Claude agent running inside a sandbox
- **WHEN** it writes `~/.claude/CLAUDE.md`
- **THEN** the write MUST fail and the file MUST be unchanged
- **AND** a write of another file in `~/.claude` SHALL succeed

#### Scenario: A spawned process stays confined

- **GIVEN** an agent running inside a sandbox
- **WHEN** a process it starts tries to write a file in the worktree or in another repo
- **THEN** the write MUST fail

#### Scenario: A patch still lands through the broker

- **GIVEN** an agent running inside a sandbox and a worktree file with hash H
- **WHEN** it runs `c3po ast patch` on that file with `--expect-hash H`
- **THEN** the broker SHALL write the file
- **AND** the broker SHALL record a Step for the request

#### Scenario: A new file lands through the broker

- **GIVEN** an agent running inside a sandbox and no file at a worktree path P
- **WHEN** it runs `c3po ast create P --expect-absent`
- **THEN** the broker SHALL write P
- **AND** the broker SHALL record a Step for the request and P's new hash

#### Scenario: A create outside the worktree is refused

- **GIVEN** an agent running inside a sandbox
- **WHEN** it runs `c3po ast create` on a path outside its Session's worktree
- **THEN** the broker MUST NOT write the file
- **AND** the broker SHALL record a refused Step

### Requirement: Escape sockets are not visible inside a sandbox

The tmux socket, the systemd user bus, D-Bus, the Docker socket, the SSH agent, and the Wayland socket MUST NOT be visible inside a sandbox. Nor MUST `~/.aws`, `~/.netrc`, `~/.config/chromium`, `~/.config/google-chrome`, `~/.mozilla`, or c3po's sqlite file `$XDG_RUNTIME_DIR/c3po/c3po.sqlite` with its `-wal` and `-shm` files be readable inside a sandbox. They are hidden from the sandbox only: the broker's git and gh still run with the operator's environment. A tmux window for a child Session SHALL be opened by the broker from outside the sandbox.

#### Scenario: tmux cannot run a command as the operator

- **GIVEN** an agent running inside a sandbox
- **WHEN** it runs `tmux new-window '<command>'`
- **THEN** the command MUST fail
- **AND** no window SHALL open

#### Scenario: Cloud and netrc credentials are out of reach

- **GIVEN** `~/.aws/credentials` and `~/.netrc` exist
- **WHEN** an agent inside a sandbox tries to read them
- **THEN** the reads MUST fail

#### Scenario: The SSH agent is out of reach

- **GIVEN** an agent running inside a sandbox
- **WHEN** it looks for `SSH_AUTH_SOCK`, the systemd user bus, D-Bus, or the Docker socket
- **THEN** none SHALL be reachable

### Requirement: Tesseract desktop commands are broker requests

Inside a Session, `tesseract set`, `register`, `unregister`, `list desktop`, `apply desktop`, `snapshot desktop`, and `restore desktop` SHALL be requests to the broker. These are the defaults of the harness config's `[tesseract]` table: `run` names the commands the broker runs at once and MAY hold only `list desktop`, and `stage` names the commands it stages and MUST NOT hold a `list` command; with the file or the keys absent the split is as written here. No config SHALL make `list desktop` a staged writer or make any other command run at once from a Session. Each Session SHALL have a `tesseract` shim first on its agent's PATH, in a directory the agent cannot write, so the agent types the same `tesseract` command. `list desktop` only prints: the broker SHALL run it at once outside the sandbox with the operator's environment, including HOME, XDG_RUNTIME_DIR, and the SSH agent, in the operator's home, and SHALL return its output and exit status. `set`, `register`, `unregister`, `apply desktop`, `snapshot desktop`, and `restore desktop` can write the live files under the operator's `~/.config/hypr` or the desktop record, and `register bind` can store a command line that `apply desktop` renders, so the broker MUST NOT run them from a Session. It SHALL record the exact argv as the one pending deployment in the Session's deploy directory, beside the worktree and unwritable by the sandbox, replacing any earlier pending argv, and SHALL print `staged tesseract <args>, sha256 <hex>; operator applies with: c3po harness tesseract apply --session <id> --expect-hash <hex>`, where `<hex>` is the SHA-256 of the staged argv file. The live Hypr files and the desktop record SHALL stay unchanged. Outside every Session, `c3po harness tesseract apply --session <id> --expect-hash <hex>` SHALL hash the staged argv file and MUST refuse, running nothing and leaving the stage pending, when the flag is missing, is not 64 lowercase hex digits, or differs from that hash; on a mismatch it SHALL print the current hash. When the hash matches it SHALL print the staged command, the argv joined with spaces, on stdout, copy `~/.config/hypr` into the deploy directory when that copy is absent, then run the staged argv with the operator's environment in the operator's home, never a directory a request named, and return its exit status; a run that exits 0 consumes the stage and a failed run stays staged. Nothing staged MUST be refused. Inside a Session the apply MUST be refused. The broker SHALL record each request, stage, and apply as a run Step and MUST refuse, and record as refused, any other tesseract command. Any other tesseract command SHALL run inside the sandbox. A desktop command with no broker MUST be refused without running tesseract. `~/.config/hypr`, the runtime directory, `.ssh`, and the SSH agent MUST stay unwritable or hidden inside the sandbox.

#### Scenario: apply desktop is staged

- **GIVEN** an agent running inside a sandbox
- **WHEN** it runs `tesseract apply desktop`
- **THEN** the broker MUST NOT run tesseract
- **AND** the Session's deploy directory SHALL hold the argv `apply desktop`
- **AND** the command SHALL print `staged tesseract apply desktop, sha256 <hex>; operator applies with: c3po harness tesseract apply --session <id> --expect-hash <hex>`
- **AND** the live Hypr files and the Session's worktree SHALL be unchanged
- **AND** the broker SHALL record a run Step

#### Scenario: The operator applies the staged command

- **GIVEN** a Session that staged `tesseract apply desktop`
- **WHEN** the operator runs `c3po harness tesseract apply --session <id> --expect-hash <hex>` outside every Session with the hash the stage printed
- **THEN** the command SHALL print `apply desktop`
- **AND** `~/.config/hypr` SHALL be copied into the deploy directory first
- **AND** tesseract SHALL run `apply desktop` with the operator's HOME, XDG_RUNTIME_DIR, and SSH agent, in the operator's home
- **AND** the operator SHALL get its output and exit status
- **AND** the broker SHALL record a run Step

#### Scenario: A command staged after the review is not run

- **GIVEN** a Session that staged `tesseract set theme ember` and printed hash H1
- **AND** the Session then staged `tesseract register bind <keys> <command>`
- **WHEN** the operator runs `c3po harness tesseract apply --session <id> --expect-hash H1`
- **THEN** tesseract MUST NOT run
- **AND** the command MUST fail and print the current hash
- **AND** the register command SHALL stay staged

#### Scenario: list desktop runs at once

- **GIVEN** an agent running inside a sandbox
- **WHEN** it runs `tesseract list desktop`
- **THEN** the broker SHALL run it outside the sandbox and return its output
- **AND** nothing SHALL be staged

#### Scenario: A later stage replaces the pending command

- **GIVEN** a Session that staged `tesseract set theme ember`
- **WHEN** it runs `tesseract register bind <keys> <command>`
- **THEN** the pending argv SHALL be the register command alone
- **AND** tesseract MUST NOT run

#### Scenario: A direct write of the live Hypr files still fails

- **GIVEN** an agent running inside a sandbox
- **WHEN** it writes `~/.config/hypr/hyprland.lua` or runs the tesseract binary by its path
- **THEN** the write MUST fail
- **AND** the file MUST be unchanged

#### Scenario: Another tesseract command stays inside

- **GIVEN** an agent running inside a sandbox
- **WHEN** it runs `tesseract space list`
- **THEN** tesseract SHALL run inside the sandbox
- **AND** the broker SHALL record no Step

#### Scenario: No broker, no desktop command

- **GIVEN** an agent running inside a sandbox without `C3PO_BROKER`
- **WHEN** it runs `tesseract apply desktop`
- **THEN** the command MUST fail without running tesseract

### Requirement: The broker stages the live launcher script

Inside a Session, `c3po harness launcher` SHALL be a request to the broker. The launcher path is `.config/hypr/launch-chromium-devtools.sh`, or `[launcher] path` in the harness config, a clean relative path that MUST NOT be absolute or hold `..`; the agent MUST NOT be able to name it. Below, the paths are the default. The broker SHALL read only `<session worktree>/.config/hypr/launch-chromium-devtools.sh`, which MUST be a regular file reached without a symlink, and MUST NOT write the live `$HOME/.config/hypr/launch-chromium-devtools.sh`. It SHALL write, in the Session's deploy directory, a sibling of the worktree with mode 0700 that the sandbox cannot write, the staged bytes, a unified diff against the current live file, and a backup of the current live file when it exists, and SHALL print `staged <pending-path>, sha256 <hex>; operator applies with: c3po harness launcher apply --session <id> --expect-hash <hex>`, where `<hex>` is the SHA-256 of the staged bytes. A request naming any other source or any argument, a missing source, or a source that is a symlink or not a regular file MUST be refused, recorded as a refused run Step, and MUST write nothing. A stage SHALL be recorded as a run Step. Outside a Session, `c3po harness launcher` with no subcommand MUST fail and say to run it inside one. `c3po harness launcher apply --session <id> --expect-hash <hex>` is the operator's: it SHALL take no file path, SHALL read only the bytes the broker staged for that Session, MUST be refused when nothing is staged, and MUST be refused, writing nothing and leaving the stage pending, when the flag is missing, is not 64 lowercase hex digits, or differs from the SHA-256 of the staged bytes, printing the current hash on a mismatch. It MUST be refused inside a Session. When the hash matches it SHALL keep a backup of the live file, and SHALL write the stage onto `$HOME/.config/hypr/launch-chromium-devtools.sh`, creating the directory when it is missing, with mode 0755 even when the file already exists, and print the live path. The apply SHALL be recorded as a run Step on that Session. `~/.config/hypr` MUST stay unwritable inside the sandbox; the broker writes nothing live outside the worktree for a Session.

#### Scenario: The Session's script is staged and the live file is unchanged

- **GIVEN** an agent running inside a sandbox whose worktree has `.config/hypr/launch-chromium-devtools.sh`
- **WHEN** it runs `c3po harness launcher`
- **THEN** the deploy directory SHALL hold the worktree file's bytes, a diff against the live file, and a backup of the live file
- **AND** `$HOME/.config/hypr/launch-chromium-devtools.sh` SHALL be unchanged
- **AND** the command SHALL print `staged <pending-path>, sha256 <hex>; operator applies with: c3po harness launcher apply --session <id> --expect-hash <hex>`
- **AND** the broker SHALL record a run Step

#### Scenario: The operator applies the stage

- **GIVEN** a Session that staged the launcher script
- **WHEN** the operator runs `c3po harness launcher apply --session <id> --expect-hash <hex>` outside every Session with the hash the stage printed
- **THEN** `$HOME/.config/hypr/launch-chromium-devtools.sh` SHALL hold the staged bytes with mode 0755
- **AND** the command SHALL print that path
- **AND** the broker SHALL record a run Step

#### Scenario: Bytes staged after the review are not applied

- **GIVEN** a Session that staged the launcher script and printed hash H1
- **AND** the Session staged different bytes afterwards
- **WHEN** the operator runs `c3po harness launcher apply --session <id> --expect-hash H1`
- **THEN** the live file MUST be unchanged
- **AND** the command MUST fail and print the current hash
- **AND** the second stage SHALL stay pending

#### Scenario: The launcher path comes from the config

- **GIVEN** `[launcher] path` names another relative path
- **WHEN** a Session runs `c3po harness launcher`
- **THEN** the broker SHALL stage that path from the worktree and no other
- **AND** the apply SHALL write that path under the home

#### Scenario: A direct write of the live script still fails

- **GIVEN** an agent running inside a sandbox
- **WHEN** it copies the worktree script onto `$HOME/.config/hypr/launch-chromium-devtools.sh`
- **THEN** the write MUST fail
- **AND** the live file MUST be unchanged

#### Scenario: A missing source writes nothing

- **GIVEN** an agent running inside a sandbox whose worktree has no `.config/hypr/launch-chromium-devtools.sh`
- **WHEN** it runs `c3po harness launcher`
- **THEN** the command MUST fail
- **AND** the live file MUST NOT be created

#### Scenario: Nothing staged, nothing applied

- **GIVEN** a Session that staged nothing
- **WHEN** the operator runs `c3po harness launcher apply --session <id> --expect-hash <hex>`
- **THEN** the command MUST fail
- **AND** the live file MUST NOT be created

#### Scenario: Outside a Session

- **GIVEN** a shell with no harness Session
- **WHEN** it runs `c3po harness launcher`
- **THEN** the command MUST fail and say to run it inside a Session

### Requirement: The broker reconciles a Session on exit

When the agent exits, the broker SHALL compare the hash of each file in the Session's worktree with the last hash the broker recorded for it. A file whose hash differs from the last hash the broker recorded SHALL be reported as a bypass. The broker SHALL then run the Session's closing checks and close the Session.

#### Scenario: A file the broker did not write is a bypass

- **GIVEN** the broker recorded hash H for a worktree file
- **AND** the file's hash at exit is not H
- **WHEN** the Session closes
- **THEN** the broker SHALL report that file as a bypass

#### Scenario: A file the broker did not create is a bypass

- **GIVEN** a file that is not in the worktree's index and has no hash the broker recorded
- **WHEN** the Session closes with that file present
- **THEN** the broker SHALL report that file as a bypass

#### Scenario: A broker delete is not a bypass

- **GIVEN** the broker deleted or moved away a worktree file and recorded the empty hash for it
- **WHEN** the Session closes
- **THEN** that file SHALL NOT be reported as a bypass

#### Scenario: A clean exit has no bypass

- **GIVEN** every worktree file matches the last hash the broker recorded
- **WHEN** the Session closes
- **THEN** no bypass SHALL be reported

### Requirement: Child sessions are created by the broker

A child Session SHALL be created by the broker, not by a process inside the sandbox. Inside a sandbox the shim SHALL detect that it runs in a Session and SHALL ask the broker for a child Session. The child SHALL have `parent_id` set to the requesting Session and SHALL have the same Task as its parent. The writable paths and leases its parent grants it SHALL fall inside the parent's, and the broker MUST refuse a child that would be wider in them. The child's own agent state is not a grant from its parent and need not fall inside the parent's, and another agent's state stays hidden from both (requirement "A child's own agent state is not its parent's grant"). Limits on depth, fan-out, and budget SHALL be the three numbers the operator sets under `[spawn]` in the harness config; none is built in, a missing `[spawn]` or a zero limit MUST refuse every spawn, and the broker MUST refuse a spawn past them. The spawn SHALL be a recorded Step. When a child closes, the broker SHALL reconcile it and run its checks and SHALL give that result to the parent alongside the child's own summary. Merging a child's branch into its parent's worktree SHALL be a Step through the broker, verified on the merged result.

#### Scenario: A worker inherits its parent's task

- **GIVEN** an orchestrator agent in a Session
- **WHEN** it runs `claude`
- **THEN** the broker SHALL create a Session whose `parent_id` is the orchestrator's Session and whose Task is the orchestrator's Task
- **AND** the spawn SHALL be recorded as a Step

#### Scenario: A wider child is refused

- **WHEN** a Session asks for a child with a `--writable` path or a lease outside its own
- **THEN** the broker MUST refuse the child
- **AND** a child of another agent, whose own agent state the parent cannot write, SHALL NOT be refused for that state alone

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
- **AND** a merge whose checks pass SHALL have the lever `verified`, and a merge whose checks fail SHALL be reversed and have the lever `reversible`

### Requirement: A Session on another repo is opened by the broker

A Session SHALL change another repo only by asking the broker with `c3po harness task --repo <path> [--base <rev>] [--read-only] <agent> [-- args...]`. The broker SHALL check the spawn limits first. Fan-out SHALL be the number of the requester's live children and live tasks: child Sessions whose `ended_at` is unset and Tasks it requested whose `ended_at` is unset. Budget SHALL be live in the same way: child Sessions of the requester's Task whose `ended_at` is unset and Tasks a Session of it requested whose `ended_at` is unset; an ended Session or Task SHALL NOT count. A task SHALL count as one child of the requester for fan-out and as one child Session of the requester's Task for budget while it is open. The repo, after its git root and symlinks are resolved, and the agent SHALL be listed under `[[task]]` in the harness config, which no sandbox can write. The broker SHALL open a top-level Session on that repo with its own Task whose `requested_by` is the requester, its own worktree cut from `--base` or that repo's HEAD, its own scratch and build directories, and its own broker socket, at one depth below the requester and with no `parent_id`. The new Session MUST NOT inherit a writable path or a Lease from the requester, and the request MUST NOT take `--writable` or `--lease`. The requester's writable set SHALL NOT change. A writable task SHALL hold the repo's writer Lease, kind `job`, from before its agent starts until its Session closes. A `--read-only` task SHALL take no Lease, and the broker MUST refuse its patch, create, append, delete, move, apply, and merge. The request SHALL be a spawn Step on the requester with the new Session's id. The requester SHALL get the agent's output, the new Session's id, worktree, and branch, and its reconcile and checks.

#### Scenario: A task opens a Session on the listed repo

- **GIVEN** the other repo and the agent are listed under `[[task]]` and the spawn limits are set
- **WHEN** a Session runs `c3po harness task --repo <other> --base <rev> claude -- <args>`
- **THEN** the broker SHALL open a Session whose worktree is in the other repo at `<rev>`, whose Task has `requested_by` set to the requesting Session, and whose `parent_id` is empty
- **AND** the requesting Session SHALL have a spawn Step whose detail is the new Session's id
- **AND** the requesting Session's writable set SHALL NOT change

#### Scenario: A task without limits is refused

- **GIVEN** the harness config has no `[spawn]` table
- **WHEN** a Session asks for a task
- **THEN** the broker MUST refuse it with the guard `spawn_limit`

#### Scenario: A task past the limit is refused

- **GIVEN** a Session whose children and tasks reach the fan-out limit, whose Task reaches the budget, or whose depth is at the limit
- **WHEN** it asks for a task
- **THEN** the broker MUST refuse it with the guard `spawn_limit`

#### Scenario: An ended task frees its fan-out and budget

- **GIVEN** a Session whose fan-out limit is 1 and whose one requested task has ended
- **WHEN** it asks for another task
- **THEN** neither fan-out nor the budget SHALL refuse it
- **AND** while that task is open, a further task SHALL be refused for fan-out, and the ended task SHALL NOT count toward the budget

#### Scenario: An unlisted repo or agent is refused

- **WHEN** a Session asks for a task on a repo, or for an agent, not listed under `[[task]]`
- **THEN** the broker MUST refuse it with the guard `task_scope`
- **AND** no Session and no worktree SHALL be created

#### Scenario: A second writer is refused

- **GIVEN** a writable task Session on a repo is open and holds its writer Lease
- **WHEN** a Session asks for another writable task on that repo
- **THEN** the broker MUST refuse it with the guard `writer` and create no Session
- **AND** after the first Session closes, a writable task on that repo SHALL be allowed

#### Scenario: A read-only task cannot write

- **GIVEN** a task Session opened with `--read-only`
- **WHEN** it asks the broker to patch, create, append, delete, move, apply, or merge
- **THEN** the broker MUST refuse each with the guard `read_only`
- **AND** several read-only tasks on one repo SHALL run at once

#### Scenario: A task takes nothing from its requester

- **WHEN** a Session passes `--writable` or `--lease` to `c3po harness task`
- **THEN** the request MUST be refused as a usage error

#### Scenario: A write of another repo names the task command

- **GIVEN** a Session on one repo
- **WHEN** it asks the broker to write a path inside a different git repository
- **THEN** the broker MUST refuse the path as outside the Session's worktree
- **AND** the refusal SHALL say `to change <root>, run c3po harness task --repo <root> <agent>`

### Requirement: A Session commits its own branch through the broker

A Session SHALL commit a worktree only by asking the broker with `c3po harness commit [-m <message>] [--session <id>]`. Inside a Session `--session` MAY be omitted, and the target SHALL be the caller. With `--session` the target SHALL be the caller or a Session whose Task the caller requested with `c3po harness task`, ended or open; the broker MUST refuse any other id, a read-only caller, and a task Session that never held a `job` Lease, as publish does. Outside a Session `--session` SHALL be required and its absence SHALL be a usage error; there the c3po process SHALL run the same checks and the same git itself. git SHALL run, from outside the sandbox, only in the target's worktree: it SHALL stage the worktree and commit it unsigned, with hooks off, on the target's branch `c3po/<id>`, with the message `Session <id>` or the `-m` message. A clean worktree SHALL be nothing to commit, exit 0, and create no commit. The request MUST NOT take a path, a repo, a branch, or a force, and the broker MUST NOT merge, rebase, fetch, or push for it; the branch stays for the operator to merge. The commit SHALL be a Step with action `commit` on the target, and, when the caller is another Session, on the caller with the target's id in its detail. This holds for a task Session and for any other Session, and `c3po harness merge` is unchanged.

#### Scenario: A task Session commits its own branch

- **GIVEN** a writable task Session on another repo whose worktree has a change
- **WHEN** it runs `c3po harness commit -m ship`
- **THEN** the broker SHALL commit the change on the task Session's branch with the subject `ship`
- **AND** the requester's repo and the other repo's checked-out branch SHALL NOT change
- **AND** `c3po harness merge` of the task Session from the requester MUST still be refused

#### Scenario: A requester commits an ended task it asked for

- **GIVEN** an ended writable task Session whose worktree has an uncommitted change
- **WHEN** the Session that requested it runs `c3po harness commit --session <task id>`
- **THEN** the change SHALL be committed on the task Session's branch, as a commit Step on the task Session and on the requester
- **AND** the same command naming an ended task another Session requested MUST be refused and commit nothing

### Requirement: A Session publishes a branch through the broker

A Session SHALL fetch, rebase, and push a branch only by asking the broker with `c3po harness fetch [--session <id>] <remote> <branch>`, `c3po harness rebase [--session <id>] <upstream>`, or `c3po harness push [--session <id>] <remote> <branch>`. Inside a Session `--session` MAY be omitted, and the target SHALL be the caller. With `--session` the target SHALL be the caller or a Session whose Task the caller requested with `c3po harness task`, ended or open; the broker MUST refuse any other id. Outside a Session `--session` SHALL be required and its absence SHALL be a usage error; there the c3po process SHALL run the same checks and the same git itself. The broker MUST refuse a read-only caller and a task Session that never held a `job` Lease. No agent SHALL be spawned and fan-out SHALL NOT change.

The worktree and branch SHALL come from the target's `harness_session` row. git SHALL run only in that worktree, and only while its HEAD is `refs/heads/<branch>` of that row; the command MUST NOT check out, merge into the parent repo, or take extra arguments. A remote SHALL be one name from `git remote` of that worktree and MUST NOT be a URL; a remote, branch, or upstream SHALL be one token of letters, digits, `.`, `_`, `-`, and for a branch or upstream `/`, with no leading `-`, `..`, `:`, `+`, `*`, or space. Every git the broker runs SHALL have `GIT_DIR`, `GIT_WORK_TREE`, `GIT_INDEX_FILE`, `GIT_PREFIX`, `GIT_OBJECT_DIRECTORY`, `GIT_COMMON_DIR`, `GIT_NAMESPACE`, and `GIT_ALTERNATE_OBJECT_DIRECTORIES` cleared and `GIT_TERMINAL_PROMPT=0`, and SHALL otherwise keep the broker's environment, its credential helper and `SSH_AUTH_SOCK` included.

fetch SHALL update only `refs/remotes/<remote>/<branch>`, without tags. rebase SHALL refuse, and leave alone, a rebase already in progress; it SHALL run with hooks off and the unsigned identity commit uses, SHALL print `already on <upstream>` and not rebase when the branch already contains the upstream, and SHALL otherwise print `rebased <old>..<new> onto <upstream>`. push SHALL send HEAD to `refs/heads/<branch>` without a force and without the pre-push hook; a non-fast-forward MUST be refused. When the remote branch already is HEAD it SHALL print `already on <remote>/<branch>` and not push, and otherwise `pushed <sha> to <remote> <branch>`. Each success or refusal SHALL be a Step with action `fetch`, `rebase`, or `push` on the target, and, when the caller is another Session, on the caller with the target's id in its detail. A refusal SHALL name the guard `publish` for a target it may not use, `usage` for a bad argument, and `git` for a git failure.

#### Scenario: A Session pushes its own branch as a fast-forward

- **GIVEN** a Session whose branch has a commit the remote branch does not
- **WHEN** it runs `c3po harness push origin feature`
- **THEN** the remote `feature` SHALL be the Session's HEAD and the output SHALL be `pushed <sha> to origin feature`
- **AND** the push SHALL be a Step with action `push` on the Session

#### Scenario: A non-fast-forward push is refused

- **GIVEN** a remote branch with a commit the Session's HEAD does not contain
- **WHEN** the Session pushes to it
- **THEN** the broker MUST refuse the push with the guard `git` and nothing SHALL be forced

#### Scenario: Another Session's task is refused

- **GIVEN** a task Session another Session requested
- **WHEN** a Session that is not its requester runs `c3po harness push --session <that id> origin x`
- **THEN** the broker MUST refuse it with the guard `publish`

#### Scenario: An ended task the caller requested is allowed

- **GIVEN** a writable task Session the caller requested, committed and ended
- **WHEN** the caller runs `c3po harness push --session <task id> origin task`
- **THEN** the broker SHALL push the task Session's branch
- **AND** the push SHALL be a Step on the task Session and on the caller, whose detail names the task Session

#### Scenario: Outside a Session without --session fails

- **WHEN** `c3po harness push origin main` runs outside a Session
- **THEN** it MUST exit 2 and say `--session <id>` is required

#### Scenario: A rebase does not run while one is in progress

- **GIVEN** a target worktree with `rebase-merge` or `rebase-apply` present
- **WHEN** `c3po harness rebase up` runs for it
- **THEN** the broker MUST refuse it with the guard `git`
- **AND** the rebase in progress SHALL NOT be aborted

#### Scenario: A fetch updates only the remote-tracking ref

- **GIVEN** a remote with branches `one` and `two`
- **WHEN** a Session runs `c3po harness fetch origin one`
- **THEN** `refs/remotes/origin/one` SHALL exist, `refs/remotes/origin/two` and every tag SHALL NOT, and HEAD SHALL NOT change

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

Inside a sandbox the skills directory SHALL be read-only. A skill write requested by an agent caller MUST be refused, for either tier, and every `c3po skills` subcommand MUST refuse an agent caller. A private skill SHALL be one file in nebula s3, never in git or sql: the object `s3://skills/private/<name>/SKILL.md` in bucket `skills`, and no other object. `c3po skills save --tier private --name <name> --path <dir>` SHALL accept only a directory whose one file is SKILL.md; any other file MUST be an error before anything is put. It SHALL run `nebula s3 make bucket skills` first when the bucket is missing, put the file with the existing `nebula s3 put <dir>/SKILL.md s3://skills/private/<name>/SKILL.md`, and delete any other object under `private/<name>/`. `c3po skills remove --tier private --name <name>` SHALL delete that object with `nebula s3 delete`. `c3po skills rename --tier private --from <name> --to <new>` SHALL copy it to `private/<new>/SKILL.md` with `nebula s3 copy` and then delete the old object, and MUST refuse a name already taken. `c3po skills list --tier private` SHALL print one private skill name per line. `c3po skills get --tier private --name <name> --path <file>` SHALL write that one SKILL.md to the file. A private command MUST NOT read or write the skills git checkout and does not take `--repo`. nebula MUST NOT gain a command for skills. Public commands SHALL stay on the git checkout. The same operations SHALL be exported functions of the `skills` package, which r2d2 calls in process.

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

#### Scenario: A private skill refuses a second file

- **GIVEN** the operator has a skill directory holding SKILL.md and one other file
- **WHEN** the operator runs `c3po skills save --tier private --name <name> --path <dir>`
- **THEN** c3po MUST exit with an error that names the other file
- **AND** nebula MUST NOT run and no object SHALL be put

#### Scenario: A save removes a former file of the skill

- **GIVEN** `s3://skills/private/<name>/` holds SKILL.md and `runbooks/a.md` from before a private skill was one file
- **WHEN** the operator saves a directory holding only SKILL.md as `<name>`
- **THEN** c3po SHALL put SKILL.md and delete `private/<name>/runbooks/a.md`
- **AND** another skill's objects SHALL stay

#### Scenario: The operator lists and reads private skills

- **GIVEN** the private skills `alpha` and `beta`
- **WHEN** the operator runs `c3po skills list --tier private`
- **THEN** c3po SHALL print `alpha` and `beta`, one per line
- **WHEN** the operator runs `c3po skills get --tier private --name alpha --path <file>`
- **THEN** c3po SHALL write `s3://skills/private/alpha/SKILL.md` to the file

#### Scenario: The operator renames and removes a private skill

- **GIVEN** the private skills `alpha` and `beta`
- **WHEN** the operator renames `alpha` to `beta`
- **THEN** c3po MUST refuse because `beta` exists
- **WHEN** the operator renames `alpha` to `gamma`
- **THEN** c3po SHALL copy the object to `private/gamma/SKILL.md` and delete `private/alpha/SKILL.md`
- **WHEN** the operator removes `beta`
- **THEN** c3po SHALL delete `private/beta/SKILL.md`
- **AND** the skills git checkout MUST be unchanged

#### Scenario: An agent cannot read or change a private skill

- **GIVEN** a caller with `C3PO_ACTOR=agent`
- **WHEN** it runs `c3po skills list`, `get`, `remove`, or `rename` with `--tier private`
- **THEN** c3po MUST refuse before nebula runs

### Requirement: gh runs through the broker

Inside a Session the `gh` on PATH SHALL be a shim that asks the broker with `c3po harness gh <args...>`. The broker SHALL run the real `gh` outside the sandbox, with the operator's environment, so the keyring login is visible and the session marker variables are not, and always in the Session's worktree; it MUST ignore the directory a request names. The broker MUST NOT place `GH_TOKEN` in the session. `~/.config/gh` SHALL be hidden from the sandbox. The agent names only a verb, a number, and a repository; the broker SHALL compose every flag it passes to `gh` and MUST NOT pass the agent's argv through, except for `pr create`. The agent's request SHALL be one of these shapes: `run list` with an optional `--limit N`, `run view <run-id>`, `run watch <run-id>`, `pr list` with an optional `--limit N`, `pr view`, `pr checks`, and `pr diff` each with an optional number, `pr status`, and `pr merge <number>`, where a number or run id is all digits. `-R <owner/name>` or `--repo <owner/name>`, once, MAY follow `run view`, `run watch`, `pr view`, `pr checks`, `pr diff`, and `pr merge`, and then a number MUST be given, since a branch-relative form means nothing in another checkout. The slug MUST equal, ignoring case, the origin of the Session's worktree or of a repo listed under `[[task]]` in the harness config, each derived by `git remote get-url origin`; the broker SHALL pass that origin as git spells it, never the agent's string, and MUST refuse any other slug without running `gh`. An argument MUST NOT hold `!`, `$`, a backquote, `;`, `|`, `&`, `<`, `>`, or a newline, and an argument MUST NOT start with `-` except `--limit` followed by a positive integer and `-R` or `--repo` followed by a slug; `--json`, `--jq`, `--template`, `--squash`, `--merge`, `--rebase`, `--admin`, `--auto`, `--delete-branch`, `--body`, `--match-head-commit`, and every other flag MUST be refused. `pr view` SHALL run with `--json number,title,url,state,isDraft,baseRefName,headRefName,headRefOid,mergeStateStatus,mergeCommit,statusCheckRollup` and `run view` with `--json databaseId,status,conclusion,headSha,headBranch,event,workflowName,url`, field lists the broker owns, so each prints JSON and not gh's text. `run watch <id>` SHALL run `gh run watch <id> --repo <slug> --exit-status`, with the worktree's origin when no slug is given, and SHALL return once, when the run finishes, with the run's conclusion as its exit status. `pr merge <number>` SHALL first read the pull request with `gh pr view <number> --repo <slug> --json` and the fixed fields, with the worktree's origin when no slug is given. It MUST be refused, merging nothing, when the pull request is not open, is a draft, or matches no promotion rule of a `[[task]]` entry whose origin is the slug; the refusal SHALL name the harness config. A promotion rule is a `[[task.promote]]` entry with `base`, an optional `head`, and `method` `squash`, `merge`, or `rebase`; a rule naming the head wins over one naming only the base, there is no default method, and the config MUST be refused at load when a rule has no base, a branch that is not one plain name, another method, or the same base and head as an earlier rule. When `mergeStateStatus` is `CLEAN` and the check rollup has at least one entry and every entry concluded `SUCCESS`, `NEUTRAL`, or `SKIPPED`, the broker SHALL run `gh pr merge <number> --repo <slug> --<method> --match-head-commit <headRefOid>`, SHALL re-read the pull request, and SHALL require `state` `MERGED`; the Step SHALL record the merge commit oid in a Check `merged`. Otherwise the broker MUST NOT merge: it SHALL write that exact argv as JSON as the one pending gh command in the Session's deploy directory, replacing any earlier one, and SHALL print `staged gh <argv>, sha256 <hex>; operator applies with: c3po harness gh apply --session <id> --expect-hash <hex>`, where `<hex>` is the SHA-256 of the staged file. Outside every Session, `c3po harness gh apply --session <id> --expect-hash <hex>` SHALL refuse, running nothing and leaving the stage pending, when the flag is missing, is not 64 lowercase hex digits, or differs from the staged file's hash, or when the staged argv is not a merge of that composed shape; otherwise it SHALL print the command, run it with the operator's environment, re-read the pull request, and consume the stage only when it is `MERGED`. Inside a Session the apply MUST be refused. The broker SHALL also run `gh pr create --title <text> --body <text>` or `gh pr create --fill`, either with an optional `--draft` and an optional `--base <branch>`, each flag once, only when `git rev-parse --abbrev-ref HEAD` in the worktree is the Session's own branch; a detached HEAD or any other branch MUST be refused. `--title` and `--body` SHALL each take the next argument, MUST NOT be empty or hold a newline, and MAY hold any other punctuation, since gh runs by exec and not a shell; `--title=<text>` MUST be refused. Every other pr create argument keeps the metacharacter ban, `--base` MUST pass the broker's branch-name check, and `--repo`, `-R`, `--head`, `--body-file`, `--web`, and any other flag MUST be refused. The broker MUST NOT pass `--head`, so gh uses the checked-out Session branch. `pr close` and `pr comment` MUST be refused. Any other command MUST be refused without running `gh`, among them `alias`, `gist`, `repo`, `ssh-key`, `api`, `auth token`, `auth login`, `auth logout`, `auth refresh`, `auth switch`, and `-t` or `--show-token`, and so MUST a request made from a directory outside the worktree. Each request, stage, and apply SHALL be a run Step. Outside a Session, `c3po harness gh` SHALL exec the real `gh`.

#### Scenario: A session lists workflow runs through the broker

- **GIVEN** a Session
- **WHEN** it runs `gh run list`
- **THEN** the broker SHALL run `gh` outside the sandbox where the operator's keyring is visible
- **AND** the session environment SHALL NOT contain `GH_TOKEN`

#### Scenario: gh runs in the worktree

- **GIVEN** a Session whose agent is in a subdirectory of its worktree
- **WHEN** it runs `gh run list`
- **THEN** `gh` SHALL run in the Session's worktree

#### Scenario: A request from outside the worktree is refused

- **WHEN** a request for `gh run list` names a directory outside the Session's worktree
- **THEN** the broker MUST refuse it
- **AND** `gh` MUST NOT be executed

#### Scenario: Printing the token is refused

- **WHEN** a Session runs `gh auth token` or `gh auth status -t`
- **THEN** the broker MUST refuse the command
- **AND** `gh` MUST NOT be executed

#### Scenario: Commands outside the allowlist are refused

- **WHEN** a Session runs `gh alias set x '!id'`, `gh gist create`, `gh repo delete`, or `gh ssh-key add`
- **THEN** the broker MUST refuse the command
- **AND** `gh` MUST NOT be executed

#### Scenario: A pull request opens from the Session's branch

- **GIVEN** a Session whose worktree is on its own branch
- **WHEN** it runs `gh pr create --title <text> --body <text>`
- **THEN** the broker SHALL run `gh` in the worktree with those arguments and no `--head`
- **AND** its run Step SHALL have a Check `lever`, `passed`, `reversible`

#### Scenario: A pull request off the Session's branch is refused

- **WHEN** a Session runs `gh pr create` with `--repo` or `--head`, with a title holding a newline, or from a worktree on another branch or a detached HEAD
- **THEN** the broker MUST refuse it
- **AND** `gh` MUST NOT be executed

#### Scenario: A merge flag from the agent is refused

- **WHEN** a Session runs `gh pr merge 12 --squash`, `--admin`, `--auto`, `--delete-branch`, or `--body <text>`, or `gh pr view 12 --json title`
- **THEN** the broker MUST refuse the command
- **AND** `gh` MUST NOT be executed

#### Scenario: A green pull request merges by the promotion rule

- **GIVEN** a `[[task]]` entry whose origin is `Owner/Mono` with the rules base `next` squash, and base `main` from head `next` merge
- **AND** pull request 12 on `Owner/Mono` is open, not a draft, from `next` into `main`, `CLEAN`, and every check succeeded
- **WHEN** a Session runs `gh pr merge 12 -R owner/mono`
- **THEN** the broker SHALL run `gh pr merge 12 --repo Owner/Mono --merge --match-head-commit <head oid>`
- **AND** its run Step SHALL have a Check `merged`, `passed`, with the merge commit oid, and a Check `lever`, `passed`, `verified`

#### Scenario: A pull request no rule matches is refused

- **GIVEN** pull request 13 on `Owner/Mono` from `feature` into `main`
- **WHEN** a Session runs `gh pr merge 13 -R Owner/Mono`
- **THEN** the broker MUST refuse it, naming the harness config
- **AND** `gh pr merge` MUST NOT be executed

#### Scenario: A repository outside the config is refused

- **WHEN** a Session runs `gh pr merge 12 -R other/repo` and `other/repo` is neither its worktree's origin nor a `[[task]]` repo's
- **THEN** the broker MUST refuse it
- **AND** `gh` MUST NOT be executed

#### Scenario: A pull request whose checks are not green is staged

- **GIVEN** pull request 14 on `Owner/Mono` from `next` into `main` whose merge state is `BLOCKED` or whose check is pending
- **WHEN** a Session runs `gh pr merge 14 -R Owner/Mono`
- **THEN** the broker MUST NOT merge it
- **AND** the Session's deploy directory SHALL hold `["pr","merge","14","--repo","Owner/Mono","--merge","--match-head-commit","<head oid>"]`
- **AND** the command SHALL print `staged gh pr merge 14 --repo Owner/Mono --merge --match-head-commit <head oid>, sha256 <hex>; operator applies with: c3po harness gh apply --session <id> --expect-hash <hex>`
- **AND** its run Step SHALL have a Check `lever`, `passed`, `reversible`

#### Scenario: The operator applies the staged merge

- **GIVEN** a Session that staged a merge and printed hash H
- **WHEN** the operator runs `c3po harness gh apply --session <id> --expect-hash H` outside every Session
- **THEN** the staged argv SHALL run with the operator's environment
- **AND** the stage SHALL be consumed once the pull request re-reads as `MERGED`
- **AND** with any other hash, or inside a Session, nothing SHALL run

#### Scenario: A read prints the broker's fields

- **WHEN** a Session runs `gh pr view 7` or `gh run view 9 -R Owner/Mono`
- **THEN** the broker SHALL run `gh pr view 7 --json <the fixed pull request fields>` or `gh run view 9 --repo Owner/Mono --json <the fixed run fields>`
- **AND** its run Step SHALL have a Check `lever`, `passed`, `verified`

#### Scenario: A session waits for a run

- **WHEN** a Session runs `gh run watch 9`
- **THEN** the broker SHALL run `gh run watch 9 --repo <the worktree's origin> --exit-status`
- **AND** the request SHALL exit with that command's exit status

#### Scenario: The saved gh login is not readable

- **GIVEN** `~/.config/gh/hosts.yml` exists
- **WHEN** a Session tries to read it
- **THEN** the read MUST fail

### Requirement: A kernel that cannot enforce the policy refuses the launch

Before an agent starts, the launcher SHALL ask Landlock what this kernel cannot enforce, the list `c3po harness gaps` prints. When that list is not empty and the operator did not pass `--allow-kernel-gaps`, the launcher MUST print each gap on stderr, exit 1, and open no Session. `--allow-kernel-gaps` MUST be removed from the arguments the agent sees, including a Grok resume. `c3po __confine` MUST refuse to exec on such a kernel unless it is given `--allow-kernel-gaps` as an argument, and the broker SHALL pass that argument only when the operator's launch had the flag. The override MUST NOT be an environment variable, so an agent cannot set it for the launch that confines it. An empty list SHALL NOT refuse.

#### Scenario: A kernel with gaps refuses

- **GIVEN** a kernel whose Landlock cannot refuse a pathname UNIX socket
- **WHEN** the operator runs `c3po grok` without `--allow-kernel-gaps`
- **THEN** the launcher MUST print the gap and exit 1
- **AND** no agent SHALL start

#### Scenario: The operator accepts the gaps

- **GIVEN** a kernel with gaps
- **WHEN** the operator runs `c3po grok --allow-kernel-gaps`
- **THEN** the agent SHALL start without seeing `--allow-kernel-gaps`

#### Scenario: No gaps, no refusal

- **GIVEN** a kernel for which `c3po harness gaps` names nothing
- **WHEN** the operator runs `c3po grok`
- **THEN** the agent SHALL start as before

### Requirement: Every broker operation names its lever

An operation the broker executes for a Session SHALL name its lever: `verified`, when the broker checked the outcome or the effect is a fixed read-only command, or `reversible`, when it is a content-bearing change the broker did not judge and that can be undone. Matching a fixed rule before running is a refusal check and SHALL NOT by itself make an operation `verified`. An operation with no lever is not executed; it is staged for the operator. The executed Step SHALL carry a Check named `lever` with result `passed` and detail exactly `verified` or `reversible`: a merge whose checks passed on the merged result, a `gh pr merge` or `c3po harness gh apply` that re-read the pull request, a gh read on the allowlist, `gh run watch`, and `tesseract list desktop` are `verified`; a commit on the Session's branch, including nothing to commit, a merge whose checks failed and that was reversed, a launcher, tesseract, or gh stage, a launcher or tesseract apply that kept a backup, and `gh pr create` are `reversible`. A refused Step keeps its one refused Check. The store's Check results stay `allowed`, `refused`, `passed`, and `failed`, and Step outcomes stay `refused` and `executed`. A new broker operation that names neither lever MUST be staged rather than executed.

#### Scenario: A gh run names its lever

- **WHEN** a Session runs `gh run list` through the broker
- **THEN** its run Step SHALL have a Check `lever`, `passed`, `verified`

#### Scenario: A commit names its lever

- **WHEN** a Session runs `c3po harness commit`, with changes or with nothing to commit
- **THEN** its commit Step SHALL have a Check `lever`, `passed`, `reversible`

#### Scenario: A stage names its lever

- **WHEN** a Session runs `c3po harness launcher` or `tesseract apply desktop`
- **THEN** its run Step SHALL have a Check `lever`, `passed`, `reversible`

### Requirement: The broker copies a stage's apply line to the operator's clipboard

After a launcher, tesseract, or gh stage, the broker SHALL run `wl-copy` outside the sandbox, with the operator's environment and so its `WAYLAND_DISPLAY`, and SHALL put on the clipboard only the apply line it printed, `c3po harness <launcher|tesseract|gh> apply --session <id> --expect-hash <hex>`, never text the agent wrote. It SHALL say on stderr whether the line was copied. Without a `WAYLAND_DISPLAY` it SHALL copy nothing and say nothing. A failed copy MUST NOT fail the stage, and the stage's stdout SHALL be unchanged. `c3po clippy` inside a Session SHALL still be unable to reach the clipboard, since the Wayland socket stays hidden.

#### Scenario: A stage puts its apply line on the clipboard

- **GIVEN** a broker whose environment has `WAYLAND_DISPLAY`
- **WHEN** a Session stages a merge with `gh pr merge`
- **THEN** `wl-copy` SHALL receive exactly `c3po harness gh apply --session <id> --expect-hash <hex>` on stdin

#### Scenario: A failed copy does not fail the stage

- **GIVEN** a `wl-copy` that exits 1
- **WHEN** a Session runs `tesseract apply desktop`
- **THEN** the stage SHALL succeed
- **AND** stderr SHALL say the apply line was not copied

### Requirement: The broker commits and merges with hooks off

The broker's `c3po harness commit` and `c3po harness merge` SHALL run git with `core.hooksPath=/dev/null`, as rebase does, so a hook in the repository runs nothing outside the sandbox. Push is unchanged.

#### Scenario: A failing pre-commit hook does not stop a commit

- **GIVEN** a repository whose pre-commit hook exits 1
- **WHEN** a Session runs `c3po harness commit`
- **THEN** the commit SHALL land on the Session's branch
- **AND** its Step SHALL have a Check `lever`, `passed`, `reversible`

### Requirement: The broker does not write the worktree's git pointer

A broker write MUST be refused, and MUST write nothing, when a named file's path relative to the Session's worktree is `.git` or begins with `.git/`. The worktree's `.git` file SHALL be unchanged. Other files in the worktree SHALL be written as before.

#### Scenario: A patch of .git is refused

- **GIVEN** a Session
- **WHEN** it runs `c3po ast patch .git` or creates `.git/hooks/pre-commit`
- **THEN** the broker MUST refuse it
- **AND** the worktree's `.git` file MUST be unchanged

#### Scenario: A source edit still lands

- **WHEN** a Session patches `a.txt` through the broker
- **THEN** the broker SHALL write it
