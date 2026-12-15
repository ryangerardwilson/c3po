## Why

Agents could not hand work to each other through the harness without friction. In one confined session, `ls ~` failed, a `bun run policy` pre-commit failed with `CouldntReadCurrentDirectory`, docker, podman, and supabase could not reach a daemon, `gh api` GET calls with a query string were refused, agents probed tokens with 404s to learn which credential reaches which repo, Claude could not open a writable task on a `[[task]]` repo listed only for Grok, `grok --help` and `grok export` each opened a child session, and mise printed `Permission denied` on every command. The operator also wants to fork a running peer's agent into the pane they are typing in.

## What Changes

- A bare `claude`, `codex`, or `grok` with a prompt inside a Session stays a confined child. `--help`, `-h`, `help`, `--version`, and `version` for each, and `grok export`, go to a new broker operation `agentread`, which runs the agent's binary with only the calling Session's scratch writable and opens no Session. `grok export` refuses an output or debug file outside the scratch, `--clipboard`, and `--leader-socket`.
- Each Session's bin gains `docker`, `podman`, and `supabase` shims. A new broker operation `container` runs the operator's binary outside the sandbox with the operator's environment, home, and groups, unjudged, for up to 30 minutes, as `aws` does. `/run/docker.sock` stays hidden and the socket is not proxied.
- `gh api <endpoint>` with an optional `-X GET` or `--method GET` runs in the broker. The endpoint may hold `?`, `&`, and `=`. Every other method, a field flag, `--input`, `--jq`, and a second positional are refused. Other gh shapes keep the metacharacter ban. A gh request from the Session's scratch or build directory is no longer refused.
- `c3po pass map` prints which credential name reaches which org and repo from `~/.config/c3po/github.toml`. It reads no secret. Inside a Session it goes to a new broker operation `passmap`.
- A repo listed under `[[task]]` takes a task from claude, codex, and grok alike. The `agents` field still parses and no longer grants or refuses.
- `agentEnv` exports `C3PO_SCRATCH`, `C3PO_WORKTREE`, `MISE_STATE_DIR` (the build directory), and `BUN_INSTALL_CACHE_DIR` (the build directory).
- `c3po fork <session> <position>` starts the agent of that peer's open Session in this pane as a new harness start, continuing its conversation as a fork, with a new worktree. A Grok resume with `--fork-session` does not adopt the source worktree.
- The prompt gains three sentences: agents start each other as confined children, `c3po pass map` and the `[[task]]` rule, and docker, podman, and supabase are the operator's CLIs.
- Landlock, the user namespace, the broker, and every Hidden path stay. `ls ~` still fails in a Session: see design.md.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `harness-runtime`: read-only agent commands, container CLIs, `gh api` GET, the credential map, `[[task]]` for every agent, the session environment, and the home-directory finding.
- `harness-peers`: `c3po fork`, and agents starting each other.

## Impact

- Code: `harness/launch.go`, `harness/agentread.go`, `harness/container.go`, `harness/fork.go`, `harness/passmap.go`, `harness/gh.go`, `harness/task.go`, `harness/policy.go`, `harness/session.go`, `harness/broker.go`, `harness/command.go`, `harness/levers.go`, `harness/prompt.go`, `pass/pass.go`, `internal/scout/scout.go`, `README.md`.
- Tests: `harness/agentread_test.go`, `harness/container_test.go`, `harness/fork_test.go`, `harness/home_test.go`, `harness/gh_test.go`, `harness/task_test.go`, `harness/launch_test.go`, `pass/pass_test.go`.
- Migration: c3po 6.0.1 becomes 6.1.0. The new commands and grants are ones an old caller can ignore. The new refusals, a write through `gh api` and a `grok export` path outside the scratch, are rules this change introduces. A running Session keeps its old broker until it restarts. The `agents` lists under `[[task]]` may stay.
