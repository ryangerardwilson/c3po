## Why

Commit, land, and push already run through the broker. Install does not. A confined Session cannot write `~/.local/bin`, `~/.tesseract`, `~/.config/quickshell`, or `~/.config/mise`, and it is not given the tmux socket. After a task is landed and pushed, the live machine still waits for the operator to run `install.sh` from a normal shell. That is the missing loop: the sandbox is doing its job, and the broker has no install of its own.

Three related failures stopped the last install from inside a Session:

- The launcher skipped c3po shims and account dispatchers, then started `~/.local/share/mise/shims/claude`. That shim is mise, and mise writes `~/.config/mise`.
- `c3po harness apply` accepted a diff only from the task's scratch. The requester cannot write that directory, so a failed launch left a worktree the requester could read and could not patch.
- A running tesseract binary made `install.sh from` fail with `text file busy`, because the installer built onto the live `~/.tesseract/bin/tesseract`. That installer fix lives in tesseract.

## What Changes

- Add `c3po harness install [--session <id>]`. Inside a Session the broker installs the `[[task]]` checkout of this Session, or of a writable task it requested, after land, when that checkout is clean and `HEAD` is `origin/main`. It runs that checkout's `install.sh from <checkout>` outside the sandbox as the operator, with `TM_INSTALL_ACTIVATE_SYSTEMD=0` and `TESSERACT_INSTALL_LOGIN_THEME=0`, and prints the installed version. The sandbox still cannot write `~/.local/bin`, `~/.tesseract`, or `~/.config/quickshell`.
- The launcher skips a mise shim and a mise wrapper, and starts the real agent binary.
- `c3po harness apply` accepts a regular diff in the requester's scratch as well as in the task's scratch.
- The Session is still not given the tmux socket. Agent-run `tesseract resolve` and `tesseract ensure root` stay refused.
- Version: minor. A new command is behavior an existing caller can ignore.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `harness-runtime`: a Session installs a clean pushed `[[task]]` checkout through the broker; the launcher skips mise; a requester may apply a diff from its own scratch; the tmux socket stays hidden.
- `harness-peers`: the harness prompt names `c3po harness install`.

## Impact

- Code: `harness/install.go` (new), `harness/broker.go`, `harness/command.go`, `harness/levers.go`, `harness/launch.go`, `harness/desk.go`, `harness/taskapply.go`, `harness/prompt.go`, `README.md`.
- Tests: `harness/install_test.go`, `harness/taskapply_test.go`, `harness/session_test.go`.
- The first install of this c3po still has to be run once from a normal shell. After that, a harnessed Session can install the next commit itself.
- A Session that is already running keeps the broker it started with until it is restarted.
