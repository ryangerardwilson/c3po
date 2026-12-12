## Why

`c3po harness task` runs the arguments the requester put after `--`. Three headless Claude starts on the excellence rebuild did no work. `--dangerously-skip-permissions` made Claude exit at once: it refuses that flag as root, and the confined process is uid 0 because the sandbox's user namespace maps the operator to uid 0. `--permission-mode acceptEdits` let Claude edit files but not run a shell command in a `-p` run, so `c3po ast`, `aws`, `c3po harness whoami`, and `ls` each came back "This command requires approval" with nobody to approve it, and Claude exited 0 having only read one file. Allowing the tools is right, but a requester should not have to get it right: Landlock and the broker are the gate, not Claude's permission bypass.

## What Changes

- When the broker starts Claude (a top-level launch, a child, a task, or an assignment runner) and the arguments before any `--` include `-p` or `--print`, it prepares the arguments before confine: it removes `--dangerously-skip-permissions` and `--permission-mode bypassPermissions` (with its value, or as `--permission-mode=bypassPermissions`), and it adds `--allowedTools=<the missing ones>` for whichever of Bash, Read, Glob, and Grep the requester did not already allow. Edit and Write stay as the requester passed them; the worktree is still read-only, so a repo edit still goes through `c3po ast`.
- The harness writes no settings file and does not set `CLAUDE_CONFIG_DIR` for this.
- An interactive Claude, without `-p` or `--print`, and Codex and Grok, keep their arguments.
- The harness prompt says that a headless Claude task does not pass those flags, that the harness allows Bash so `c3po ast`, `c3po harness`, and `aws` run under the sandbox and the broker, that a task copies an object with `aws s3 sync` into its own scratch instead of reading another session's scratch, and that `aws configure list-profiles` names the profiles.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `harness-runtime`: a headless Claude start gets the arguments it needs to run without a person.

## Impact

- Code: `harness/launch.go`, `harness/prompt.go`.
- The user namespace, the read-only mounts, the capability drop, and the Landlock policy are unchanged; the confined process stays uid 0 in its namespace. The broker's AWS rules are unchanged: `ssm start-session` stays refused, and scratch is not shared across Sessions.
- A Session that is already running keeps the broker it started with, and so starts its tasks the old way, until it is restarted.
- Version: minor, a headless Claude task can now run commands it could not run before.
