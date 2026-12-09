# c3po

c3po is a harness for CLI coding agents on Linux: it starts Claude Code, Codex, and Grok Build inside a sandbox they cannot leave, and it is the only path by which they can change a repository. It is for an operator who runs several agents at once and wants to trust the result without reading every step.

It also carries the command-line tools those agents use (`ast`, `gmail`, `slack`, and others). [r2d2](https://github.com/ryangerardwilson/r2d2) is the operator's terminal program over the same tools; agents never open a screen.

## What the harness guarantees

- **An agent cannot write a repository directly.** Each agent runs under Landlock with its worktree read-only. `sed -i` on a repo file fails in the kernel. Edits go through `c3po ast`, which a broker outside the sandbox applies after a hash check and a complexity gate.
- **Each agent works alone.** Every launch is a Session with its own git worktree, scratch directory, and build directory.
- **Secrets and escape routes are hidden.** SSH and GnuPG keys, the 1Password token, the gh login, and the tmux, D-Bus, Docker, SSH agent, and Wayland sockets are not reachable from inside.
- **Spawned agents are bound too.** When an agent starts another agent, the broker opens a child Session that is never wider than its parent, within limits the operator sets.
- **Nothing reaches the live desktop without the operator.** A change to live files is staged with a diff and a backup, and the operator applies it by hash from outside the Session.
- **Everything is recorded.** Each request to the broker is a Step with its Checks in c3po's sqlite file. On exit, any file changed without the broker is reported as a bypass.

The network is not filtered and commits are not signed. Tests and builds an agent runs are contained by the sandbox, not judged by it.

## Quick start

Requires Linux with Landlock, Go, git, and [nebula](https://github.com/ryangerardwilson/nebula).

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

Make the bare agent names go through the harness by writing the shims to a directory that comes first on `PATH`:

```sh
c3po harness shims <dir>
```

Start an agent from inside a git repository:

```sh
c3po claude
```

## Usage

### Start an agent

```sh
c3po claude [args...]
c3po codex [args...]
c3po grok [args...]
```

Arguments go to the agent unchanged. `c3po grok --resume` reopens that Grok session's worktree. When the agent exits, c3po runs the configured checks, reports bypasses, and closes the Session. The agent's work stays on the branch `c3po/<session-id>` for you to merge.

### Inside a Session

These are what an agent runs. Each is a request to the broker.

| Command | What it does |
|---|---|
| `c3po ast patch`, `create`, `append`, `delete`, `move`, `apply` | Change files in the Session's worktree, by hash |
| `claude`, `codex`, `grok` | Open a child Session |
| `c3po harness task --repo <path> [--read-only] <agent>` | Open a Session on another repository listed under `[[task]]` |
| `c3po harness merge <child-session>` | Merge a closed child and run the checks; a failed check reverses the merge |
| `c3po harness commit [-m <message>]` | Commit the Session's worktree on its branch, hooks off |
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

### gh

An agent names only a verb, a number, and which repository:

| Agent runs | Broker runs |
|---|---|
| `gh run list [--limit N]`, `gh pr list [--limit N]`, `gh pr status` | the same, in the Session's worktree |
| `gh pr view [<n>]` | `gh pr view [<n>] --json` with the broker's fixed fields: number, title, url, state, draft, base, head, head oid, merge state, merge commit, and the check rollup |
| `gh run view <id>` | `gh run view <id> --json` with id, status, conclusion, head sha, branch, event, workflow, and url |
| `gh pr checks [<n>]`, `gh pr diff [<n>]` | the same |
| `gh run watch <id>` | `gh run watch <id> --repo <slug> --exit-status`; the exit code is the run's conclusion |
| `gh pr merge <n>` | reads the pull request, then `gh pr merge <n> --repo <slug> --<method> --match-head-commit <head oid>` when its checks are green, or stages that line for `c3po harness gh apply` when they are not |
| `gh pr create --title <t> --body <b>` or `--fill`, with `--draft` and `--base <branch>` | the same, only from the Session's branch |

`-R`/`--repo <owner/name>` may follow a request that names a number. It must be the origin of the Session's worktree or of a repository under `[[task]]`, and the broker passes the origin it read from `git remote get-url origin`. Every other flag, `--json`, `--jq`, `--template`, a merge method, `--admin`, `--auto`, `--delete-branch`, and `--body` among them, is refused, and so are `pr close`, `pr comment`, `api`, and the token commands.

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

c3po keeps its records, including Sessions, Steps, Checks, and Leases, in one sqlite file that `nebula keep` backs up to `s3://backups/c3po.sqlite`. `c3po usage` lists which features have been used, counted separately for a human, an agent, and a service.

## Develop

```sh
GOWORK=off go test ./...
```

Behaviour is specified under `openspec/specs/`, and a change to it starts as a proposal under `openspec/changes/`. `AGENTS.md` holds the rules for agents working in this repository.

Part of an open-source harness for shipping the smallest inspectable system that agents and operators can run and improve. See also [nebula](https://github.com/ryangerardwilson/nebula), [r2d2](https://github.com/ryangerardwilson/r2d2), [tesseract](https://github.com/ryangerardwilson/tesseract), and [crusade](https://github.com/ryangerardwilson/crusade).
