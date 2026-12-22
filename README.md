# c3po

c3po is the tooling CLI for agents and operators on Linux. It runs `ast`, `gmail`, `slack`, `skills`, and the other command-line tools. [k2so](https://github.com/ryangerardwilson/k2so) is the harness that starts Claude Code, Codex, and Grok Build. [r2d2](https://github.com/ryangerardwilson/r2d2) is the operator's terminal program over the same tools; agents never open a screen.

## Quick start

Requires Go, git, and [nebula](https://github.com/ryangerardwilson/nebula).

```sh
git clone https://github.com/ryangerardwilson/c3po
cd c3po
./install.sh
```

This installs `c3po` to `$C3PO_INSTALL_DIR` or `~/.local/bin`, with an `rgw-ast` link to the same binary. When reinstalling from a checkout whose version has not moved, run `c3po version bump patch|minor|major` and commit first.

## Usage

### Tools

```sh
c3po ast [args...]
c3po clippy [text...]
c3po deport list|<port>
c3po dirt [<path>]
c3po gcal [args...]
c3po gmail [args...]
c3po idealake add|list|search|contains|show|remove|topics
c3po looptab [args...]
c3po mess [tidy [add <path> [-b <branch>]]]
c3po notify [--urgency low|normal|critical] heading "<title>" body "<message>"
c3po pass <vault> <item> [args...]
c3po pass map
c3po slack [args...]
c3po tunnel add|remove|list|start|stop|status|logs|run
c3po usage [prefix]
```

`ast` traces a symbol's callers and impact, then creates, patches, and applies files by hash; new code above a complexity limit is refused. Inside a k2so Session the worktree is read-only and Wayland is hidden, so `c3po ast` writes and `c3po clippy` copies go to the broker named by `C3PO_BROKER`. `pass` and `tunnel` run `nebula crypt` and `nebula tunnel`.

### Skills

```sh
c3po skills save|remove|rename --tier public|private ...
c3po skills list|get --tier private ...
c3po skills promote --name <name> --repo <checkout> --path <dir> [--apply]
c3po skills sync --repo <checkout>
```

A public skill is committed to the skills git checkout and pushed. A private skill is one `SKILL.md` in `nebula s3`. A save requires YAML frontmatter with a non-empty `name` and `description`. `promote` prints the diff that publishing a private skill would make and writes only with `--apply`. Each write, and `sync`, publishes a derived copy into `~/.agents/skills` so an agent can discover the skill. The checkout and the s3 object stay the source of truth. An agent is refused every skills command.

### Help and records

`c3po help` lists every tool, and `c3po help -f <category> [feature]` explains one.

c3po keeps its records in one sqlite file that `nebula keep` backs up to `s3://backups/c3po.sqlite`. k2so still records Sessions, Steps, Checks, Leases, peers, links, and messages in that file. `c3po usage` lists which features have been used, counted separately for a human, an agent, and a service.

## Develop

```sh
GOWORK=off go test ./...
```

Behaviour is specified under `openspec/specs/`, and a change to it starts as a proposal under `openspec/changes/`. `AGENTS.md` holds the rules for agents working in this repository.

See also [k2so](https://github.com/ryangerardwilson/k2so), [nebula](https://github.com/ryangerardwilson/nebula), [r2d2](https://github.com/ryangerardwilson/r2d2), [tesseract](https://github.com/ryangerardwilson/tesseract), and [crusade](https://github.com/ryangerardwilson/crusade).
