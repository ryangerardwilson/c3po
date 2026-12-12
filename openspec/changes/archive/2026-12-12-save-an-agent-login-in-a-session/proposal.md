## Why

A harnessed Grok cannot finish a browser login. Grok saves the credential by creating and locking `auth.json.lock` beside `~/.grok/auth.json` and then replacing `auth.json`. `~/.grok` is Grok's own state and is writable, but its locked settings, skills, and plugins sit in the same directory. Landlock keeps a locked path read-only by not granting its parent directory, so `~/.grok` cannot gain any file, and the login fails with "could not open or lock auth.json.lock". Claude's `~/.claude` and Codex's `~/.codex` have the same shape.

Landlock only grants, and a right on a directory reaches every descendant. No Landlock rule lets `~/.grok` gain `auth.json.lock` while refusing a new file under `~/.grok/skills`. Pre-creating the credential files does not work either: Grok replaces them, and an empty lock can look held.

## What Changes

- Each sandbox starts in its own user and mount namespace. Inside it the operator is uid 0; on the host its files are still the operator's. The process that starts `c3po __confine` writes the one-extent uid and gid maps; no supervisor stays behind.
- `c3po __confine` makes its mounts private, bind-mounts each locked path onto itself read-only, files and directories alike, after resolving symlinks, and then drops every capability before Landlock and exec. A missing locked path is created empty and then sealed: a name containing a dot is a file, and any other name is a directory. A locked path that cannot be sealed, or mounts that cannot be made private, refuse the start.
- Landlock grants full write on each writable root, locked paths included; the read-only mounts keep the locked paths immutable. Hidden paths, the read-only worktree, sockets, and devices are unchanged.
- The agent can create and replace its own credential files in its state directory, including a file that was not there at launch. It cannot write, add to, rename, or remove a locked path, unshare a mount namespace, or remount a locked path read-write. The operator's copy stays writable.
- The same seal applies to every agent. No agent is special-cased, no broker operation is added, and the operator gate for desktop, launcher, and gh is unchanged.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `harness-runtime`: a confined session can save its own login while its locked settings, skills, and plugins stay immutable.

## Impact

- Code: `harness/internal/seal` (new), `harness/internal/landlock/rules.go`, `harness/internal/landlock/landlock.go`, `harness/command.go`, `harness/broker.go`, `harness/intervention.go`, `README.md`.
- Tests: `harness/trust_test.go`, `harness/seal_test.go`.
- Requires unprivileged user namespaces (`kernel.unprivileged_userns_clone`). Without them a sandbox refuses to start; it never falls back to an unsealed one.
- A running Session keeps its old sandbox until it is restarted.
