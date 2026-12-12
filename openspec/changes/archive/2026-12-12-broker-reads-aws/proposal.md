## Why

A harness session tried to copy production data and reported that `~/.aws/config` is root-owned mode `0600`, so it could not read the ADE login. The file is the operator's, mode `0600`; inside the sandbox the process is uid 0 mapped to the operator, so the operator's files look root-owned, and Landlock hides `~/.aws` on purpose beside `~/.netrc` and the 1Password token. The session then tried `aws login`, which cannot work there: the sandbox has no `DISPLAY` or `WAYLAND_DISPLAY` for a browser sign-in and cannot write `~/.aws`. That hide is correct and stays. The broker already runs outside the sandbox and already reads 1Password for a Session the same way, so it can run an `aws` read against the operator's profiles.

## What Changes

- A Session gets an `aws` shim beside the `nebula`, `gh`, and `tesseract` shims. It runs `c3po harness aws`, which sends its arguments to the broker inside a Session and execs the real `aws`, resolved past the shims, outside one.
- New broker operation `aws`: the broker runs the real `aws` with the operator's environment and home, so the CLI reads `~/.aws` there, and returns its stdout, stderr, and exit status. It runs under a Landlock fence that lets it write only the Session's scratch, build, and worktree directories and `~/.aws` (the CLI's own caches). The request carries only arguments, so no session-supplied credential reaches it, and `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `AWS_SESSION_TOKEN`, and `AWS_SHARED_CREDENTIALS_FILE` are stripped from every Session's environment.
- Reads are allowed: `help`, `--version`, `sts` except operations that issue credentials, `configure list-profiles`, service operations whose name starts with `get`, `list`, `describe`, or `head`, and `s3 ls`, `s3 cp`, and `s3 sync` when they do not upload to a bucket and every local path is inside the Session's scratch, build, or worktree directory.
- Refused without starting aws, each a refused run Step with the guard `aws`: `login`, `logout`, `configure` other than `list-profiles`, `sso`, and `history`, with a message that the operator runs `aws login` in their own terminal because the Session has no desktop; a subcommand or flag whose name starts with `create`, `delete`, `put`, `update`, `modify`, `terminate`, `stop`, `start`, `upload`, `deploy`, `invoke`, or `run`; `s3 mb`, `rb`, `rm`, and `mv`; `ssm start-session` and `ssm send-command`; an operation that issues a credential or token; `--endpoint-url` and `--debug`; a local path outside the Session's writable directories; and any operation the broker cannot tell only reads.
- The harness prompt gains one sentence beside the `c3po pass` sentence.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `harness-runtime`: the broker runs AWS CLI reads for a Session against the operator's profiles.

## Impact

- Code: `harness/aws.go`, `harness/broker.go`, `harness/command.go`, `harness/session.go`, `harness/policy.go`, `harness/levers.go`, `harness/prompt.go`.
- The Session's Landlock policy is unchanged: `~/.aws` stays hidden.
- A Session that is already running keeps its old broker, and so has no `aws` shim, until it is restarted.
- Version: minor, a Session can read AWS it could not read before.
