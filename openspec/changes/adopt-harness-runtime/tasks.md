## 1. One agent, files only

- [x] 1.1 `c3po claude` confines itself before it execs Claude Code, with a mechanism the process cannot drop (Landlock alone or with bubblewrap is open)
- [x] 1.2 Start the broker outside the sandbox and route `c3po ast patch` inside the sandbox to it; the broker does the hash check, the complexity gate, and the write
- [x] 1.3 A test that `sed -i` on a repo file from inside the sandbox fails and leaves the file unchanged
- [x] 1.4 Native hooks fail early and name the c3po command
- [x] 1.5 `GOWORK=off go test ./...`
- [x] 1.6 Route `c3po ast create`, `append`, `delete`, `move`, and `apply` inside the sandbox to the broker on the same path as patch; the broker confines every named file to the worktree, runs only the requested operation, and records the hashes reconcile compares against
- [x] 1.7 Route `tesseract set`, `register`, `unregister`, and `list`, `apply`, `snapshot`, and `restore desktop` inside the sandbox to the broker through a Session `tesseract` shim; the broker runs `list desktop` outside with the operator's HOME, XDG_RUNTIME_DIR, and SSH agent and stages the rest (1.10), records a run Step, and refuses any other tesseract command; tests use a fake tesseract on PATH
- [x] 1.8 `c3po grok --resume`, `-r`, `--continue`, and `-c` reopen the harness worktree of that Grok session instead of creating a new one
- [x] 1.9 `c3po harness launcher` inside a Session asks the broker to stage the worktree's `.config/hypr/launch-chromium-devtools.sh` in the Session's deploy directory (the bytes, a diff against the live file, and a backup of it), leaving the live `~/.config/hypr/launch-chromium-devtools.sh` unchanged; the operator writes it, mode 0755, with `c3po harness launcher apply --session <id>`; any other source, a missing source, or a symlink source is refused and writes nothing; a run Step is recorded; outside a Session the bare command fails; tests use a temp home
- [x] 1.10 Mutating tesseract desktop commands from a Session (`set`, `register`, `unregister`, `apply`, `snapshot`, and `restore desktop`) are staged as one pending argv in the deploy directory and run only by the operator's `c3po harness tesseract apply --session <id>`, after a copy of `~/.config/hypr` is kept; `list desktop` still runs at once; tests show the fake tesseract runs only on the operator apply
- [x] 1.11 The broker refuses a write of the worktree's `.git` pointer or anything beneath it; `TestBrokerRefusesTheGitPointer`
- [x] 1.12 The launcher refuses to start an agent when `landlock.Gaps()` is not empty unless the operator passes `--allow-kernel-gaps`, which the agent does not see; `c3po __confine` refuses on such a kernel unless the broker passes the same argument; a test of the decision function, and a test that this kernel's empty gap list does not refuse

## 2. Sessions

- [x] 2.1 One git worktree, scratch directory, and build directory per Session; the broker writes only that worktree
- [x] 2.2 Exit reconcile reports a file whose hash differs from the last hash the broker recorded
- [x] 2.3 Session, Step, and Check tables in c3po's sqlite, tagged by Session, under a name that does not collide with `tui_session`; the file stays under `nebula keep mark c3po`
- [x] 2.4 Refused-Step and Guard invariants enforced on write, with tests

## 3. Credentials and shims

- [x] 3.1 The launcher reads agent credentials through nebula crypt on the broker side and injects them only into the agent it starts
- [x] 3.2 PATH shims for `claude`, `codex`, and `grok`, including the commands tesseract restore emits
- [x] 3.3 The 1Password token, the git signing key, and the tmux, systemd user bus, D-Bus, Docker, SSH agent, and Wayland sockets are not visible inside

## 4. Remaining agents

- [x] 4.1 Agent profiles for Codex and Grok Build: binary, state directory, locked settings files, credential variables, model endpoints, resume command, native hooks

## 5. Child sessions

- [x] 5.1 The shim inside a Session asks the broker for a child; the child has `parent_id`, its parent's Task, and nothing wider than its parent
- [x] 5.2 Spawn limits on depth, fan-out, and budget: the operator sets the three numbers under `[spawn]`, and nothing is built in; `overLimit` refuses when `[spawn]` is missing or a number is zero, and past depth, fan-out, or budget
- [x] 5.3 Merge of a child branch is a Step verified on the merged result; the broker gives the parent the child's reconcile and check result
- [x] 5.4 `c3po harness task --repo <path> [--base <rev>] [--read-only] <agent>` asks the broker for a top-level Session on a repo listed under `[[task]]`, with its own Task (`requested_by`), worktree, and socket; it counts toward the spawn limits, a writable task holds the repo's `job` writer Lease until it closes, a read-only one gets no broker write or merge, and it takes no `--writable` or `--lease`; Sessions get `claude`, `codex`, and `grok` shims first on PATH and cannot read other agents' state
- [x] 5.5 `c3po harness commit [-m <message>]` asks the broker to stage and commit the Session's own worktree, unsigned, on its branch `c3po/<id>`, recorded as a commit Step; a clean worktree is nothing to commit; it takes no path, repo, or branch and does not merge, rebase, fetch, or push, so a task Session's branch stays for the operator to merge
- [x] 5.6 `c3po harness fetch`, `rebase`, and `push [--session <id>]` publish the caller's branch or a writable task it requested, ended or open, through the broker (outside a Session `--session` is required and c3po runs the same git); git runs only in the target's worktree on its own branch with the `GIT_DIR` family cleared; push is a fast-forward without the pre-push hook and is refused otherwise; each is a Step with action `fetch`, `rebase`, or `push` (migration 15); fan-out counts only live children and tasks
- [x] 5.7 A session's `gh` is a shim. The broker runs the real `gh` outside the sandbox with the operator's keyring, in the Session's worktree, only for `run list`, `run view <run-id>`, `pr list`, `pr view`, `pr checks`, `pr diff`, and `pr status`; every other command, flag, or shell metacharacter, the token and login commands among them, and a request from outside the worktree is refused before `gh` starts. `~/.config/gh` is hidden. `GH_TOKEN` is not injected
- [x] 5.8 The broker's commit and merge run with `core.hooksPath=/dev/null`; a failing pre-commit hook does not stop `c3po harness commit`
- [x] 5.9 Each executed gh, launcher stage and apply, tesseract stage and apply, commit, and merge Step carries a Check `lever` (`verified` or `reversible`); an operation with no lever is staged, not executed
- [x] 5.10 `verified` means the broker checked the outcome or the effect is a fixed read-only command: a merge whose checks passed, a gh read, `tesseract list desktop`. A commit (nothing to commit included), a reversed merge, a stage, an apply with a backup, and `gh pr create` are `reversible`
- [x] 5.11 `gh pr create --title <text> --body <text>` or `--fill`, with optional `--draft` and `--base <branch>`, runs in the worktree only when HEAD is the Session's branch; `--repo`, `-R`, `--head`, `--body-file`, `--web`, `--title=`, a newline or empty value, other flags, another branch, and a detached HEAD are refused before gh starts
- [x] 5.12 Launcher and tesseract applies take `--expect-hash <sha256>` of the staged file, which the stage prints; a missing, malformed, or different hash writes nothing, runs nothing, prints the current hash, and leaves the stage pending; a tesseract apply prints the command before running it
- [x] 5.13 `[launcher] path` and `[tesseract] run` and `stage` in the harness config, defaulting to today's path and split; `run` holds only `list desktop` and `stage` holds no `list` command
- [x] 5.14 `~/.claude/CLAUDE.md`, `~/.claude/rules`, and `~/.codex/AGENTS.md` are locked; `~/.aws`, `~/.netrc`, the Chromium, Chrome, and Firefox profiles, and c3po's sqlite file are hidden from the sandbox

## 6. Leases

- [x] 6.1 Port range, database, tunnel, and job Leases per Session; a second unreleased claim of a name is refused
- [x] 6.2 Database names through nebula sql and tunnel names through nebula tunnel, requested by the broker

## 7. Signed commits

- [ ] 7.1 The broker signs commits and the remote rejects unsigned ones (a later slice; commands not specified here)

## 8. Network allowlist

- [ ] 8.1 A network namespace with a proxy in the broker (a later slice; network stays open until then, and no hostname list is specified here)

## 9. Reviews and the survival rate

- [ ] 9.1 Operator Reviews recorded, and the survival rate reported per FailureClass against its budget (budgets open)

## 10. Harness repo

- [ ] 10.1 Move the shared rules, including the `c3po ast status --json` pre-edit check, out of this repo's AGENTS.md once the harness repo question is decided
