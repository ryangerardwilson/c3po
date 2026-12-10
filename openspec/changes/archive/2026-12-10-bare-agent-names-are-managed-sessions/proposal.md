## Why

A managed agent started only when the operator typed `c3po claude` and had run `tesseract manage session` first. Typing `claude`, `codex`, or `grok` ran Omarchy's account dispatcher, which started the real program with the operator's privileges, outside the harness, in a session that might not be managed. The operator's rule is that an agent started with a bare name is a tesseract managed session controlled by the harness, confined everywhere except the root session, where it is still recorded but has the operator's full privileges.

## What Changes

- **BREAKING** A bare `claude`, `codex`, or `grok` runs `c3po claude`, `c3po codex`, or `c3po grok`. The install writes Omarchy's account dispatchers (`~/.local/state/omarchy/agent-accounts/bin`) so each selects its account, as Omarchy's does, and then runs c3po. c3po selects the account itself (`omarchy-agent-account-home`) when the account variable is unset, before it looks up the agent's program, and skips that dispatcher directory as it skips its shims.
- c3po asks tesseract where the pane is (`tesseract resolve session <pane>`), which reads tmux. A process that tmux places in the root session must run under that pane's process.
- In the root session the agent is not confined and keeps the operator's environment. c3po stamps the pane's root peer when it has none (`tesseract stamp pane`), records a Session on it (a child of the root Session already running in that pane, if any), and keeps its broker for whoami, inbox, read, watch, links, tasks, send, and reply. The broker refuses everything else for it, because the agent does those things itself. Its prompt says that it is the operator's agent outside the sandbox and that the harness guarantees nothing about it. It is not a jfdi request. This check comes before the child-spawn branch.
- Anywhere else the agent is confined. A tmux session that is not managed is managed first (`tesseract manage session <name>`), and a refusal names the session. Outside tmux, tesseract makes a detached managed work session named from the repository (`tesseract start session`), and the agent runs there. When stdout is a terminal, the process becomes its tmux client. A child of a confined Session stays a confined child.
- Store migration 23 lets a top-level Session name a root peer.

## Impact

- `harness/start.go` (new: `Launcher.Start`), `harness/rootsession.go` (new), `harness/account.go` (new: account selection, `c3po harness dispatchers`), `harness/launch.go`, `harness/desk.go`, `harness/broker.go`, `harness/session.go`, `harness/peer.go`, `harness/rootrun.go`, `harness/command.go`, `internal/brokerwire/wire.go` (`C3PO_ROOT_BROKER`), `internal/sqlxdb/migrate.go` (23), `install.sh`, `README.md`.
- Specs: `harness-runtime` ADDED; `harness-root` ADDED and MODIFIED "A root agent is told what root is"; `harness-peers` MODIFIED "A top-level Session records its peer".
- Needs tesseract with `resolve session`, `stamp pane`, and `start session` (tesseract change `agent-start-manages-its-session`).
- Version: major. A bare `claude`, `codex`, or `grok` outside root used to be the agent itself and is now a confined managed session, so a caller that had the operator's privileges there no longer does.
