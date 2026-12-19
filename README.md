# c3po

c3po is a harness for CLI coding agents on Linux: it starts Claude Code, Codex, and Grok Build inside a sandbox they cannot leave, and it is the only path by which they can change a repository. It is for an operator who runs several agents at once and wants to trust the result without reading every step.

It also carries the command-line tools those agents use (`ast`, `gmail`, `slack`, and others). [r2d2](https://github.com/ryangerardwilson/r2d2) is the operator's terminal program over the same tools; agents never open a screen.

## What the harness guarantees

- **An agent cannot write a repository directly.** Each agent runs under Landlock with its worktree read-only. `sed -i` on a repo file fails in the kernel. Edits go through `c3po ast`, which a broker outside the sandbox applies after a hash check and a complexity gate.
- **Each agent works alone.** Every launch is a Session with its own git worktree, scratch directory, and build directory.
- **Secrets and escape routes are hidden.** SSH and GnuPG keys, the 1Password token, the gh login, and the tmux, D-Bus, Docker, SSH agent, and Wayland sockets are not reachable from inside.
- **An agent cannot change what its next session loads.** Its settings, skills, and plugins are read-only mounts in the sandbox's own mount namespace, and the sandbox holds no capability to remount or unshare them. A locked path that is missing is created empty and sealed, so a session cannot plant one. The rest of its state directory stays writable, so a browser login can save its credential. The operator's existing files stay writable.
- **Spawned agents are bound too.** When an agent starts another agent, the broker opens a child Session that is never wider than its parent, within limits the operator sets.
- **Nothing reaches the live desktop without the operator.** A change to live files is staged with a diff and a backup, and the operator applies it by hash from outside the Session.
- **Everything is recorded.** Each request to the broker is a Step with its Checks in c3po's sqlite file. On exit, any file changed without the broker is reported as a bypass.

The network is not filtered and commits are not signed. Tests and builds an agent runs are contained by the sandbox, not judged by it.

## Quick start

Requires Linux with Landlock and unprivileged user namespaces, Go, git, and [nebula](https://github.com/ryangerardwilson/nebula).

```sh
git clone https://github.com/ryangerardwilson/c3po
cd c3po
./install.sh
```

This installs `c3po` to `$C3PO_INSTALL_DIR` or `~/.local/bin`, with an `rgw-ast` link to the same binary. When reinstalling from a checkout whose version has not moved, run `c3po version bump patch|minor|major` and commit first.

Check what this kernel can enforce:

```sh
c3po harness gaps
```

If it names a gap, the launcher refuses to start an agent unless you pass `--allow-kernel-gaps`.

Write the harness config at `~/.config/c3po/harness/config.toml`. Every field is optional, but with no `[spawn]` section every spawn is refused, and with no vault an agent starts without credentials.

```toml
checks = ["<command run in the worktree when a Session closes and after a merge>"]

[spawn]
depth = 2
fanout = 8
budget = 16

[agents.claude]
vault = "<1Password vault read with nebula crypt load>"

[[task]]
repo = "<another repository a Session may ask to work on>"
agents = ["claude"]
```

`install.sh` makes the bare agent names go through the harness: it writes Omarchy's account dispatchers in `~/.local/state/omarchy/agent-accounts/bin`, which lead `PATH`. Each selects the Omarchy account, as Omarchy's own dispatcher does, and then runs `c3po claude`, `c3po codex`, or `c3po grok`. Omarchy writes its own dispatchers back when it installs or removes an agent; the next c3po install writes these again. Without Omarchy, write plain shims to a directory that comes first on `PATH`:

```sh
c3po harness dispatchers
c3po harness shims <dir>
```

Start an agent from inside a git repository by its name:

```sh
claude
```

## Usage

### Start an agent

```sh
c3po claude [args...]
c3po codex [args...]
c3po grok [args...]
c3po fork <session> <position>
```

`claude`, `codex`, and `grok` are these commands. `c3po fork genie 1`, typed in a shell pane, starts the agent of `genie 1` there, forked into a new Session. Where the agent runs depends on the tmux session, which c3po asks tesseract about:

- In a managed work session, the agent runs confined in its own Session, as the pane's peer.
- In a tmux session that is not managed, c3po first runs `tesseract manage session <name>` for it. A name tesseract refuses stops the start, and nothing is renamed.
- Outside tmux, from a terminal or a pipe, the agent runs confined in that process, in a Session with no peer. No tmux session is made, so Super+T gains no tile and the agent ends when the terminal closes. `c3po harness whoami` says it has no peer.
- In the `root` session, the agent is the operator's own. It is not confined: it has your files, network, clipboard, credentials, and Wayland, and the harness guarantees nothing about what it does. c3po still records it as a Session on the pane's root peer, and `c3po harness whoami` and `inbox` work. It is not a jfdi request and waits for no release. An agent it starts in that pane is root again.

Inside a confined Session, the same names open a child Session; `--help`, `version`, and `grok export` open none.

Arguments go to the agent unchanged, but a confined Claude never runs in `bypassPermissions`: it is uid 0 there, and the harness is the gate. c3po drops `--dangerously-skip-permissions` and `--permission-mode bypassPermissions`, and when no other `--permission-mode` is left it adds `default`, or `dontAsk` for a `-p` run, so a `defaultMode` of `bypassPermissions` in `~/.claude/settings.json` applies only to Claude outside the harness and in `root`. `c3po grok --resume` reopens that Grok session's worktree. When the agent exits, c3po runs the configured checks, reports bypasses, and closes the Session. The agent's work stays on the branch `c3po/<session-id>` for you to merge.

When an agent starts, c3po removes what ended and went unused for 30 days under `~/.local/state/c3po/harness`: an ended Session's scratch and build directories, its worktree through `git worktree remove` (never forced, so a worktree with uncommitted work stays) and then its directory, ended root runs, and finished task logs. Open Sessions and their directories are never touched, and the branch stays.

### Inside a Session

These are what an agent runs. Each is a request to the broker.

| Command | What it does |
|---|---|
| `c3po ast patch`, `create`, `append`, `delete`, `move`, `apply` | Change files in the Session's worktree, by hash |
| `claude`, `codex`, `grok` | Open a child Session; `--help`, `version`, and `grok export` print through the broker and open none |
| `c3po harness task --repo <path> [--read-only] <agent>` | Open a Session on another repository listed under `[[task]]`, with any agent |
| `docker`, `podman`, `supabase` | Run the operator's CLI outside the sandbox; the docker socket stays hidden |
| `c3po pass map` | Print which credential name reaches which org and repo, from `~/.config/c3po/github.toml`; no secret |
| `c3po harness merge <child-session>` | Merge a closed child and run the checks; a failed check reverses the merge |
| `c3po harness commit [-m <message>]` | Commit the Session's worktree on its branch, hooks off |
| `c3po harness apply --session <id> <diff>` | Apply a diff from a requested task's scratch or from this Session's scratch, in that task's worktree only, while no Session holds the repo's writer lease; nothing is committed |
| `c3po harness land --session <id>` | Fast-forward the `[[task]]` checkout to a task branch this Session requested; when the checkout is dirty, detached, or diverged, fast-forward the branch the task was cut from with `--base` instead, leave the checkout's HEAD alone, and fast-forward push that branch to its upstream |
| `c3po harness install [--session <id>]` | Install the `[[task]]` checkout of this Session or of a writable task it requested, after land, when that checkout is clean and `HEAD` is `origin/main`; the broker runs `install.sh` outside the sandbox |
| `c3po harness fetch`, `rebase`, `push` | Publish the Session's branch; push is fast-forward only |
| `c3po harness lease <kind> <name>`, `release` | Take or give back a port range, database, tunnel, or job |
| `gh` | Read runs and pull requests as the broker's fixed JSON, wait on a run, open a pull request for the Session's branch, and merge a pull request by the operator's promotion rules; the broker composes every flag, and everything else is refused |
| `c3po harness launcher`, `tesseract <desktop command>` | Stage a change to the live desktop for the operator |

### Approve a staged change

A stage prints its sha256. Review the diff in the Session's deploy directory, then apply from outside any Session with the hash you reviewed:

```sh
c3po harness launcher apply --session <id> --expect-hash <sha256>
c3po harness tesseract apply --session <id> --expect-hash <sha256>
c3po harness gh apply --session <id> --expect-hash <sha256>
```

If the stage changed since you reviewed it, nothing is applied. On a desktop the broker also copies the apply line it printed to your clipboard, and never anything the agent wrote.

`tesseract apply theme` in a Session on tesseract applies the Session's own `theme/` in the same request, with no operator apply. The broker copies it into the deploy directory, writes `theme.diff` against `~/.config/omarchy/themes/tesseract`, and keeps a copy of that and of `~/.local/state/omarchy/current/theme`. Then it runs `tesseract apply theme` on that copy outside the sandbox. That writes both installed themes and reloads the background on screen, without `install.sh` or `omarchy theme set`. A failed apply puts the previous theme back. The step records a sha256 over every copied file. Desktop, launcher, and `gh` stages still wait for the operator.

### gh

An agent names only a verb, a number, and which repository:

| Agent runs | Broker runs |
|---|---|
| `gh run list [--limit N]`, `gh pr list [--limit N]`, `gh pr status` | the same, in the Session's worktree |
| `gh run list -R <owner/name> [--workflow <name>] [--branch <name>] [--commit <sha>]`, `gh pr list -R <owner/name>` | the same with `--repo <slug>`, the filters after it |
| `gh api <endpoint> [-X GET]` | `gh api --method GET <endpoint>`; the endpoint may hold `?`, `&`, and `=` |
| `gh pr view [<n>]` | `gh pr view [<n>] --json` with the broker's fixed fields: number, title, url, state, draft, base, head, head oid, merge state, merge commit, and the check rollup |
| `gh run view <id>` | `gh run view <id> --json` with id, status, conclusion, head sha, branch, event, workflow, and url |
| `gh pr checks [<n>]`, `gh pr diff [<n>]` | the same |
| `gh run watch <id>` | `gh run watch <id> --repo <slug> --exit-status`; the exit code is the run's conclusion |
| `gh pr merge <n>` | reads the pull request, then `gh pr merge <n> --repo <slug> --<method> --match-head-commit <head oid>` when its checks are green, or stages that line for `c3po harness gh apply` when they are not |
| `gh pr create --title <t> --body <b>` or `--fill`, with `--draft` and `--base <branch>` | the same, only from the Session's branch |

`-R`/`--repo <owner/name>` may follow `run list`, `pr list`, or a request that names a number. It must be the origin of the Session's worktree or of a repository under `[[task]]`, and the broker passes the origin it read from `git remote get-url origin`. `run list` alone may also take `--workflow <name>` (letters, digits, `.`, `_`, `-`), `--branch <name>` (the same and `/`), and `--commit <sha>` (7 to 40 hex digits), so a Session finds a deploy run on a `[[task]]` repository with `gh run list -R <owner/name> --workflow deploy.yml` and then views or watches it by id with the same `-R`. Every other flag, `--json`, `--jq`, `--template`, a merge method, `--admin`, `--auto`, `--delete-branch`, and `--body` among them, is refused, and so are `pr close`, `pr comment`, `api`, and the token commands.

The merge method comes from promotion rules on the `[[task]]` entry:

```toml
[[task]]
repo = "~/Work/mono_repo"
agents = ["claude"]

[[task.promote]]
base = "next"
method = "squash"

[[task.promote]]
base = "main"
head = "next"
method = "merge"
```

A pull request no rule matches is refused. There is no default method. The broker merges only an open, non-draft pull request whose merge state is `CLEAN` and whose checks, at least one, all succeeded, were neutral, or were skipped, then re-reads it and requires `MERGED`.

### Peers

A peer is a pane in a tesseract-managed session. Its address is two words, the session name and the pane's position from the left: `abc 3`, or `r2d2 1`. The name has no spaces and may end in a digit, and `root` is reserved. Closing a pane renumbers the panes to its right, so tesseract stamps a stable peer id when the pane is created and resolves the address only at send time. A shell pane counts in the numbering. A message to a pane with no harness Session is refused.

There are three kinds of message:

| Kind | What the recipient gets | What comes back |
|---|---|---|
| report | The message waits in its inbox | Nothing |
| task | A headless child under the recipient does the work; the pane it names never answers | A report when the child exits |
| ask | The message waits in its inbox, and one line naming it goes into the recipient's own conversation | That agent's answer, as a report |

Only the operator grants or revokes a link, from outside any Session. A link allows one kind, report, task, or ask, and it stands until revoked. A link never has a root peer on either end. With no link, every send is refused.

```sh
c3po harness link grant <from-peer> <to-peer> report|task|ask
c3po harness link revoke <id>
c3po harness link list
c3po harness whoami
c3po harness links
c3po harness send <session> <position> report|task|ask
c3po harness inbox
c3po harness read <message-id>
c3po harness reply <ask-id>
c3po harness tasks [<task-id>]
```

`whoami` prints who the agent is: `session <id>, peer <peer> at r2d2 1`, or `session <id>, no peer:` and the reason, with who fixes it. The launcher prints the same line when the Session starts. `links` lists each address this peer holds a link to and what the links there allow, such as `report, task, ask`. It lists only what a send from there would get through now, so it shows no ids, no recipient without an open Session, and no task or ask link inside a task's Session.

A Session that started in a pane no managed session held has no peer. When it sends, reads its inbox, answers an ask, or runs `tasks`, `whoami`, or `links`, the broker asks tesseract again which peer owns its pane, so after `tesseract manage session r2d2` the agent sends without a restart. A Session whose peer the store already records keeps it, and a Session never counts as the other open Session of its own peer. Every command reads the Session's peer from the store.

A refused send names what is missing and who fixes it, for example `session r2d2 is not managed; the operator runs tesseract manage session r2d2`, or `no link lets r2d2 2 send r2d2 1 a report; the operator runs tesseract grant link r2d2 2 r2d2 1 report`. The refusal is still a refused `message` Step.

Every harnessed agent is told at start that its own agent-messaging tool reaches only its own subagents. It is told that other agents are peers, reached with `c3po harness send <session> <position> report|task|ask`. It is told that a task is not answered by the pane it names, and that an ask is how it gets that pane's own answer, given with `c3po harness reply`. It is told that root cannot be messaged and that an ask to root is refused. Finally, it is told that `c3po harness jfdi` is for when the operator says jfdi and `c3po harness intervene` is for when the harness refuses it. Claude gets it with `--append-system-prompt`, Codex as `developer_instructions`, and Grok with `--rules`. `prompt_args` under `[agents.<name>]` replaces those flags, and an agent whose `binary` is another program gets the prompt only through `prompt_args`.

The body is stdin, or `--body`, and at most 32768 bytes. A report waits in the recipient's inbox. The pane shows one line when its agent is idle, and the agent reads the report with `c3po harness read`.

A task does not enter the recipient's conversation, and the agent in that pane never answers it. The broker opens a child Session under the recipient, branched from that peer's worktree, and runs the recipient's agent there headless. A Grok child's worktree is trusted before it starts. The child may send reports and may not send tasks or asks. When the child closes, the sender gets a reply report with the checks and the child's summary. The recipient merges that branch with `c3po harness merge` when it wants the work. A child that exits without the broker doing anything for it, non-zero or with no summary, sends a report that starts `task <id> failed:` instead. A runner that cannot start does the same. `c3po harness tasks` lists the tasks this peer sent and where each one is: waiting for its runner, running, finished, or failed. `c3po harness tasks <id>` adds the runner's output so far. The broker waits for each runner in the background, so none is left a zombie and no send waits for a child.

An ask is how an agent gets the answer of the agent in the named pane. It waits in the recipient's inbox, and tesseract types one line into that pane once its agent is idle: `ask 4 from abc 3: read it with c3po harness read 4 and answer with c3po harness reply 4`. The line never holds the body. tesseract types only into a pane that runs an agent, and waits while the pane is in copy mode. When tesseract cannot type the line, it goes on the pane's border instead. The asked agent answers once with `c3po harness reply 4 --body <answer>`, or the answer on stdin, from its own Session. The answer comes back to the asker's inbox as a report, with no link needed back. The asker then runs `c3po harness watch 4`, which waits for that report, prints it, and is how the asker tells the operator the answer before the turn ends. After `c3po harness jfdi`, the same agent runs `c3po harness watch jfdi <id>` and tells the operator what the root agent did. The watch returns once the root agent has written its one-line summary, which can be long before its pane closes, or once the run has ended or the request was declined or abandoned. The run's end, the request's resolution, and the repos it changed are still recorded when the root agent's process exits. While the request is only released and there is no summary, the agent says the root agent is still in its pane and keeps watching. It stops the watch when the operator says the job is finished or to stop, and it does not watch a request again after reporting it. An ask to a root pane is refused.

### Root

`tesseract ensure root` makes a permanent session named `root`. Tesseract restores it, and it cannot be renamed or closed. Its panes are root agents.

A harnessed agent does not talk to root, and it cannot ask root a question: an ask is answered by a peer's own confined agent, and an ask to root is refused. When the operator wants root to do something, they say jfdi and the agent files the request with `c3po harness jfdi`. The pane shows that request, and the operator releases or declines it with one tmux key, prefix `g` or prefix `G`, outside every sandbox.

```sh
c3po harness intervene [--step <id>] <what the harness should allow>
c3po harness jfdi <what needs doing>
c3po harness root release <request>
c3po harness root decline <request>
c3po harness root resolve <request> --repo <checkout> --commit <sha> --change <name>
c3po harness root explain <run> <text>
c3po harness root usage
```

A root agent is told what root is, that other root peers may be running in the root session, and that nothing reaches it with `c3po harness send`.

An intervention runs a root agent in a wide sandbox: the harness repositories and the harness config are writable, and the rest is read-only. `root resolve` closes it only when an OpenSpec change exists at the reviewed commit, the installed c3po was built from that commit, and the harness checks pass. The operator installs that binary. The root agent does not. The blocked Session keeps the harness it started with until the operator restarts it.

jfdi is unconfined. The harness records who asked, what for, when the run started and ended, and which repositories changed. It does not claim the work was verified. The run stays unexplained until `root explain` names the harness change that would have made it unnecessary. `root usage` counts interventionist runs and jfdi runs by week.

### Tools

```sh
c3po ast [args...]
c3po clippy [text...]
c3po deport list|<port>
c3po dirt [<path>]
c3po gcal [args...]
c3po gdrive [args...]
c3po gmail [args...]
c3po idealake add|list|search|contains|show|remove|topics
c3po looptab [args...]
c3po notify [--urgency low|normal|critical] heading "<title>" body "<message>"
c3po pass <vault> <item> [args...]
c3po pass map
c3po slack [args...]
c3po tunnel add|remove|list|start|stop|status|logs|run
c3po usage [prefix]
```

`ast` traces a symbol's callers and impact, then creates, patches, and applies files by hash; new code above a complexity limit is refused. `pass` and `tunnel` run `nebula crypt` and `nebula tunnel`.

### Skills

```sh
c3po skills save|remove|rename --tier public|private ...
c3po skills list|get --tier private ...
c3po skills promote --name <name> --repo <checkout> --path <dir> [--apply]
```

A public skill is committed to the skills git checkout and pushed. A private skill is one `SKILL.md` in `nebula s3`. `promote` prints the diff that publishing a private skill would make and writes only with `--apply`. An agent is refused every skills command.

### Help and records

`c3po help` lists every tool, `c3po help -f <category> [feature]` explains one, and `c3po harness help` covers the harness commands in full.

c3po keeps its records, including Sessions, Steps, Checks, Leases, peers, links, and messages, in one sqlite file that `nebula keep` backs up to `s3://backups/c3po.sqlite`. `c3po usage` lists which features have been used, counted separately for a human, an agent, and a service.

## Develop

```sh
GOWORK=off go test ./...
```

Behaviour is specified under `openspec/specs/`, and a change to it starts as a proposal under `openspec/changes/`. `AGENTS.md` holds the rules for agents working in this repository.

Part of an open-source harness for shipping the smallest inspectable system that agents and operators can run and improve. See also [nebula](https://github.com/ryangerardwilson/nebula), [r2d2](https://github.com/ryangerardwilson/r2d2), [tesseract](https://github.com/ryangerardwilson/tesseract), and [crusade](https://github.com/ryangerardwilson/crusade).
