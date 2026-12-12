## Why

Typing `claude`, `codex`, or `grok` in a plain terminal, outside tmux, makes c3po run `tesseract start session <repo>`. `/home/ryan` is a git repository, so each such start makes a detached managed session `ryan`, `ryan-2`, `ryan-3`, and so on, and the terminal becomes its tmux client. Closing the terminal only detaches the client, so the session stays and Super+T gains a tile for it.

The same path runs for a pipe. `tesseract slack refresh` runs under a systemd user service with `TMUX` unset and stdout a pipe. When it reaches c3po's `grok` shim, c3po opens a detached session, writes its notice on stderr, and returns empty stdout. The classifier fails, the pane exits, tmux destroys the session, and its name stays recorded, two names every 30 minutes.

`Launch` already starts a Session with no peer when there is no tmux pane, and `whoami` already says so. A start outside tmux should use that path.

## What Changes

- **BREAKING**: a start outside tmux runs the agent in the current process, confined in its own Session with no peer, as `Launch` runs it. It no longer calls `tesseract start session`, so it makes no tmux session and Super+T gains no tile. When the terminal closes, the agent exits with it. A pipe outside tmux does the same. This holds for `claude`, `codex`, and `grok` alike.
- Inside tmux nothing changes: root launches unconfined and recorded, an unmanaged session is managed in place, a managed session launches confined on that pane, and a bare name inside a confined Session asks the broker for a child.
- The launcher's `Attach` field goes away, since nothing becomes a tmux client any more. `tesseract start session` stays a tesseract command; c3po's desk keeps its method.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `harness-runtime`: a start outside tmux runs confined in that terminal or pipe and makes no tmux session.

## Impact

- Code: `harness/start.go`, `harness/launch.go`, `harness/command.go`, `README.md`.
- Tests: `harness/start_test.go`.
- A session already running keeps the c3po it started with until it is restarted.
- c3po 4.5.0 becomes 5.0.0: a start that used to make a Super+T session no longer does.
