## Why

Typing `claude` in a managed tmux session prints the harness identity line and then `--dangerously-skip-permissions cannot be used with root/sudo privileges for security reasons`, and Claude does not start. The typed command has no flags. The operator's `~/.claude/settings.json` sets `permissions.defaultMode` to `bypassPermissions`, Claude treats that as `--dangerously-skip-permissions`, and it refuses that as uid 0. The confined process is uid 0 because the sandbox's user namespace maps the operator to uid 0. The launcher only took the bypass away from a headless start, so a bare interactive `claude` still inherited it from settings. Claude reads a permission mode from settings only when `--permission-mode` does not give one, so the launcher has to give one.

The settings file is the operator's, it is read-only inside the sandbox, and Claude outside the harness still uses it, so the fix is in the arguments, not in settings.

## What Changes

- Every confined Claude start, interactive and headless, loses `--dangerously-skip-permissions`, `--permission-mode bypassPermissions`, and `--permission-mode=bypassPermissions`.
- When no other `--permission-mode` is left, the broker adds one: `--permission-mode default` for an interactive start, so the person at the keyboard gets Claude's own prompts, and `--permission-mode dontAsk` for a headless start, so a tool that is not allowed fails closed instead of waiting for nobody. A mode the requester passed, other than `bypassPermissions`, stays, and nothing is added on top of it.
- A headless start keeps the Bash, Read, Glob, and Grep allow-list it has now.
- The root session's unconfined Claude is unchanged: its uid is the operator's real uid, and the settings bypass is wanted there.
- The harness writes no settings file and does not set `CLAUDE_CONFIG_DIR`. The operator's `defaultMode` stays `bypassPermissions` for unconfined Claude.
- The harness prompt says that Claude inside the harness does not run in `bypassPermissions`, because the process is uid 0 and the harness is the gate, and that a bare `claude` starts in `default` mode.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `harness-runtime`: the headless-only rule becomes a rule for every confined Claude start.

## Impact

- Code: `harness/launch.go`, `harness/prompt.go`.
- The user namespace, the read-only mounts, the capability drop, and the Landlock policy are unchanged; the confined process stays uid 0 in its namespace.
- A session that is already running keeps the launcher it started with until `claude` is started again.
- Version: patch. Confined Claude already could not start in bypass mode; this lets the bare command start.
