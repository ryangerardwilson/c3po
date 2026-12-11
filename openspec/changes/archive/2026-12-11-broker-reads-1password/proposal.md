## Why

The operator wants a harnessed agent to read any 1Password item it needs, such as `GENIE_QA_ADMIN_API_TOKEN` in the Wiom vault. Inside a Session, `c3po pass` and `nebula crypt` both fail with "1Password service account token is missing": Landlock hides `~/.config/c3po/pass/service-account-token`, `~/.config/op`, and `OP_SERVICE_ACCOUNT_TOKEN`. That hide is correct and stays. The broker already runs outside the sandbox and is the only party that may read the token file, so it can run the read for the Session.

## What Changes

- A Session gets a `nebula` shim beside the `gh` and `tesseract` shims. It runs `c3po harness nebula`, which sends `nebula crypt ...` to the broker and execs the real `nebula`, resolved past the shims, for every other subcommand. `c3po pass` in a Session reaches that shim, since it runs `nebula crypt`. Outside a Session nothing changes.
- New broker operation `crypt`: the broker runs `nebula crypt <args>` outside the sandbox with the operator's environment in the operator's home, stdin empty and stdout a pipe, and returns its stdout and exit status. Any vault and item the account can read: `<vault> <item>`, `load <vault>`, `<vault> -l`, `<vault> --show <item>`, `get`, `list`, `describe`, `vaults`, and `items`. An export line for `OP_SERVICE_ACCOUNT_TOKEN` or `OP_SERVICE_ACCOUNT_TOKEN_FILE` is dropped, and a read that names one is refused.
- `create`, `put`, `delete`, `copy`, `--create`, `--edit`, `--delete`, and `--template` are refused without starting nebula; the operator runs them outside. Each is a refused run Step with the guard `crypt`, so an intervention can cite it. A read is an executed run Step with a verified lever whose detail is the command line, never the secret.
- The harness prompt gains one sentence: credentials are read with `c3po pass <vault> <item>` or `c3po pass load <vault>`, the broker runs that, and the agent does not read the service-account token file.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `harness-runtime`: the broker reads 1Password for a Session.
- `harness-peers`: the harness prompt names `c3po pass`.

## Impact

- Code: `harness/crypt.go`, `harness/broker.go`, `harness/command.go`, `harness/session.go`, `harness/levers.go`, `harness/prompt.go`, `harness/launch.go`.
- The Landlock policy is unchanged: the token file, `~/.config/op`, and the token variables stay hidden from the Session.
- Callers that do not use `c3po pass` or `nebula crypt` are unchanged. Tesseract is unchanged.
- Version: minor, a Session can read vault items it could not read before.
