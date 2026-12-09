## Context

The source is the design note "c3po as an unshakeable harness", 8 December 2026. Nothing in it is built. Its description of c3po, nebula, and tesseract was taken from their READMEs and AGENTS.md files on that date, not from the code. Where this repository disagrees, this design trusts the repository and says so below.

The shared names are Session, Step, Check, Lease, broker, and launcher. c3po, nebula, tesseract, and r2d2 stay Apps. c3po becomes the harness runtime: the launcher and the broker. The note assumes the harness contract (router, tools.md, donts.md, hooks, the App-repo template, evals) lives in its own repository. That is an assumption, recorded under Open, and this change does not create that repository.

## Goals / Non-Goals

**Goals:**

- State the launcher and broker contract the other three Apps rely on.
- Make slice 1 provable: a direct edit of a repo file from inside the sandbox fails, and `c3po ast patch` still lands through the broker.
- Name the Session, Step, Check, and Lease fields that tesseract, nebula, and r2d2 refer to.

**Non-Goals:**

- Choosing the confinement mechanism. The requirement is confinement the process cannot drop.
- Spawn limit numbers, survival-rate budgets, a hostname allowlist, or commit signing commands.
- The rest of the data model as a requirement. It is the direction below.
- Building anything. Every task is a later slice.

## Decisions

- **Contract, not mechanism.** The spec says what an agent can and cannot reach and who writes. Landlock, bubblewrap, or both is open.
- **The ast hook lives only in a harness worktree.** The worktree holds `.claude/settings.local.json`, `.grok/hooks/c3po-ast.json`, and `.codex/hooks.json`, each running `c3po ast hook` before a tool call, and that worktree's git exclude hides them. The operator's Claude and Codex settings do not carry the hook.
- **The broker is the only writer of a session worktree.** It runs outside the sandbox and writes only that Session's worktree. Inside, the worktree is read-only; scratch, build, and the agent's own state directory are writable.
- **`c3po ast patch` becomes a client, and so do the other write commands.** Its living spec is `ast/openspec/specs/file-boundary/spec.md`, so its delta sits in `ast/openspec/changes/adopt-harness-runtime/`. The hash check, the complexity gate, and the write move behind the broker with the same outcomes. The note says the broker applies every repo write; this change specifies `patch`, the slice 1 proof, and the read-only worktree. `create`, `append`, `delete`, `move`, and `apply` follow the same path: the request names its operation and the broker runs only that one, each file the command names is confined to the Session's worktree before anything is written, and on success the broker records each named file's new hash (empty for a file a delete or move removed) so exit reconcile does not call the write a bypass. Their delta is in the same `ast/openspec` change.
- **Hooks are ergonomics.** The `agent-hook` capability in `ast/openspec` is not modified here. Under the harness, a hook only fails early and names the c3po command; the read-only worktree refuses the write whether or not a hook ran.
- **Children come from the broker.** Inside a sandbox `claude`, `codex`, and `grok` resolve to the shim, which asks the broker for a child Session. A child has `parent_id`, its parent's Task, and writable paths and leases inside its parent's. Limits on depth, fan-out, and budget exist and the broker refuses past them. The spawn and the merge are Steps.
- **Spawn limits.** The operator sets the three numbers under `[spawn]` in the harness config, and nothing is built in; this machine uses `depth = 2`, `fanout = 8`, and `budget = 16`. `overLimit` refuses when `[spawn]` is missing or a number is zero, and past depth, fan-out, or budget. Fan-out 8 covers one writer, five studies, and some headroom; budget 16 bounds a whole Task; depth 2 allows one delegated Session that can itself spawn once. No number is built in: a missing `[spawn]`, or one with a zero, still refuses every spawn and task, and nothing means unlimited.
- **Other repos come from the broker too.** A Session changes another repo only through `c3po harness task --repo <path> [--base <rev>] [--read-only] <agent>`. The broker opens a top-level Session on that repo, with its own Task (`requested_by` the requester), worktree, and socket, one depth below the requester; it is not a child, so "a child is not wider than its parent" is neither used nor weakened, and the request takes no `--writable` or `--lease`. The repo and agent must be listed under `[[task]]` in the harness config. A writable task holds the job Lease `write-<first 16 hex of sha256(repo root)>` until it closes, so a repo has one delegated writer; a `--read-only` task takes no Lease and the broker refuses its writes and merges. A task counts as a child for fan-out and as a child Session of the requester's Task for budget while it is open. A broker refusal of a path in another repo names this command.
- **Fan-out and budget are live.** Fan-out counts children and requested tasks whose `ended_at` is unset, so a Session that asks for tasks one after another is not stopped at 8 forever. The budget counts the child Sessions and delegated tasks of a Task whose `ended_at` is unset, the same way: a Task whose 16 children and tasks have all ended may ask for another, and ending them is the only way to free a place, since the sandbox cannot delete their rows and history is kept.
- **gh is the operator's login, run by the broker on an allowlist.** A session's `gh` is a shim. The broker runs the real `gh` outside the sandbox with the operator's keyring, always in the Session's worktree, and ignores the directory the request names. The session does not receive `GH_TOKEN`, and D-Bus, the keyring, and `~/.config/gh` stay hidden. A deny-list of the token commands left every other command running with the operator's login (`gh alias set` with `!`, `gist create`, `repo delete`, `ssh-key add`, `api`), so the broker runs only `run list [--limit N]`, `run view <run-id>`, `pr list [--limit N]`, `pr view`, `pr checks`, and `pr diff [<number>]`, and `pr status`. No argument holds a shell metacharacter, and no argument starts with `-` except `--limit` and a positive integer. Everything else, and a request from outside the worktree, is refused before `gh` starts.
- **gh pr create is fixed to the Session's branch.** Agents could push a branch and not open its pull request, and the next friction fix would have widened the allowlist. The broker now runs exactly `pr create --title <text> --body <text>` or `pr create --fill`, each with an optional `--draft` and `--base <branch>`, and only when `git rev-parse --abbrev-ref HEAD` in the worktree is the Session's branch. It never passes `--head`, so gh uses that branch, and it refuses `--repo`, `-R`, `--head`, `--body-file`, `--web`, `--title=...`, and every other flag, a detached HEAD, and another branch. gh runs by exec, so a title or body may hold `; | & $`; a newline or an empty value is refused, and every other argument keeps the metacharacter ban. `--base` passes the publish branch check. `pr close`, `pr merge`, and `pr comment` stay refused. The Step is `reversible`: the broker did not judge the title or body.
- **Live desktop writes are staged, not applied, from a Session.** `c3po harness launcher` and the mutating tesseract desktop commands (`set`, `register`, `unregister`, `apply`, `snapshot`, and `restore desktop`) wrote live Hypr files with no approval, and `register bind` can store a command line that `apply desktop` renders. From a Session the broker now writes only into the Session's deploy directory, beside the worktree, mode 0700, which the sandbox cannot write: the launcher's staged bytes, a diff, and a backup of the live file, or tesseract's one pending argv, which a later stage replaces. The operator applies outside every Session with `c3po harness launcher apply --session <id> --expect-hash <sha256>` or `c3po harness tesseract apply --session <id> --expect-hash <sha256>`; the apply reads only what the broker staged, keeps a backup (the live launcher, or `~/.config/hypr` once), and runs in the operator's home. `tesseract list desktop` only prints and still runs at once. No r2d2 screen is built for this.
- **An apply pins the bytes the operator reviewed.** A Session can stage again between the operator reading the diff and running apply. The stage prints `sha256 <hex>` of the exact staged file (the launcher pending bytes, or the tesseract argv JSON) on its line, and the apply hashes the file it is about to use and refuses, writing nothing and running nothing, when `--expect-hash` is missing, is not 64 lowercase hex digits, or differs; a mismatch prints the current hash and the stage stays pending. A tesseract apply prints the staged command before it runs it. A failed run stays staged, a successful one consumes the stage, and an apply inside a Session is still refused.
- **The launcher path and the tesseract split are config.** `[launcher] path` in the harness config replaces `.config/hypr/launch-chromium-devtools.sh`; it is a clean relative path used for both the worktree source and the live file, and the agent still names nothing. `[tesseract] run` may hold only `list desktop`, and `[tesseract] stage` (default `set`, `register`, `unregister`, `apply desktop`, `snapshot desktop`, `restore desktop`) may not hold a `list` command, so no config makes `list desktop` a staged writer or runs `apply desktop` from inside a Session. With no file or no keys the behavior is unchanged.
- **Always-loaded instruction files are locked.** A Claude session could rewrite `~/.claude/CLAUDE.md`, which the next session loads. The default Locked lists add `~/.claude/CLAUDE.md` and `~/.claude/rules` for Claude and `~/.codex/AGENTS.md` for Codex; Grok keeps its list, since `~/.grok` holds no separate always-loaded instruction file. The rest of each state directory, folder trust and session data among it, stays writable.
- **More secrets are hidden from the sandbox.** `Hidden()` adds `~/.aws`, `~/.netrc`, `~/.config/chromium`, `~/.config/google-chrome`, `~/.mozilla`, and `$XDG_RUNTIME_DIR/c3po/c3po.sqlite` with its `-wal` and `-shm` files. Only the sandbox loses them: the broker's git and gh keep the operator's environment. The network, D-Bus, and the keyring are hidden no further than before.
- **Commit and merge run with hooks off.** `identity` adds `-c core.hooksPath=/dev/null`, so the broker's commit and merge run no repository hook outside the sandbox, as rebase already does. Push is unchanged.
- **A kernel with gaps refuses the launch.** When `landlock.Gaps()` is not empty the launcher prints each gap and exits 1 before a Session opens, unless the operator passed `--allow-kernel-gaps`; the agent never sees the flag. `c3po __confine` refuses on such a kernel without the same argument, which the broker adds only when the operator's launch had it. It is an argument, not an environment variable, so an agent cannot set it for the launch that confines it. On a kernel with no gaps nothing changes.
- **Every broker operation names its lever.** An executed Step carries a Check `lever`, `passed`, with detail `verified` or `reversible`. `verified` means the broker checked the outcome, a merge whose checks passed on the merged result, or the effect is a fixed read-only command, a gh read on the allowlist or `tesseract list desktop`, where the allowlist is the whole effect. `reversible` means a content-bearing change the broker did not judge and that can be undone: a commit on the Session's branch (nothing to commit included), a merge whose checks failed and that was reversed, a launcher or tesseract stage, an apply that kept a backup, and `gh pr create`. A request that matched a fixed rule before it ran has only passed a refusal check; that alone is not `verified`, so hooks off does not make a commit `verified`. The check results stay as they are. A refusal is the refused lever and keeps its one refused Check. An operation with no lever is not executed; it is staged for the operator. That rule is what stops the next friction fix from widening the broker. The schema does not change.
- **The broker does not write the worktree's `.git` pointer.** A write whose path relative to the worktree is `.git` or begins with `.git/` is refused, so a Session cannot point its worktree at another git directory.
- **The broker publishes a branch.** Inside the sandbox git cannot take the shared index lock and cannot reach the gh credential helper, so `c3po harness fetch`, `rebase`, and `push` run git outside it, in the target Session's worktree on its own branch. The target is the caller or a writable task it requested, ended or open, so a requester can publish a closed task without reopening it or spending fan-out; outside a Session `--session` is required and the c3po process runs the same checks and git. Names are one token and a remote must already be a `git remote` of the worktree. rebase runs with hooks off; push uses `--no-verify` because a task worktree has no installed toolchain and the remote workflow is the gate, and has no `--force`: git refuses the non-fast-forward, and the broker refuses it first when the remote commit is not in HEAD. `git push` has no `--ff-only` option, so that check stands in for it. Every broker git clears the `GIT_DIR` family, so a command a hook ran before cannot retarget it. commit is unchanged. Migration 15 rebuilds `harness_step` to add the `fetch` and `rebase` actions.
- **Agents do not read each other's state.** Each Session hides every other agent's state directory and files (`~/.claude` and `~/.claude.json` from a Grok or Codex Session, `~/.grok` and `~/.codex` from a Claude one), so an agent binary run by its full path inside another agent's sandbox starts logged out. A Session's `bin` holds `claude`, `codex`, and `grok` shims first on PATH, so a bare name reaches the broker.
- **Leases are the broker's.** The broker hands out a port range, database name, tunnel name, or job and refuses a second claim of a name that is still unreleased for that kind. nebula serves the name; see its change `back-harness-credentials-and-leases`.
- **Records stay in c3po's store.** One sqlite file, `$XDG_RUNTIME_DIR/c3po/c3po.sqlite`, with write-ahead logging and a busy timeout, rows tagged by session. nebula keep keeps backing it up with `nebula keep mark c3po <path>`.
- **idealake.** idealake writes stay on c3po and go through the broker, serialized and attributed.
- **Skills.** The skill write r2d2 calls (r2d2 change `save-skills-through-c3po`) is refused for an agent caller, and the skills directory is read-only inside a sandbox. A public skill stays in the skills git checkout. A private skill is one file in nebula s3, not in git and not in sql: the object `s3://skills/private/<name>/SKILL.md` in bucket `skills`, and nothing else. `c3po skills save --tier private` takes a directory whose only file is SKILL.md and refuses any other file before anything is put; it runs `nebula s3 make bucket skills` when `nebula s3 list` does not name the bucket, then `nebula s3 put <dir>/SKILL.md s3://skills/private/<name>/SKILL.md`, and deletes any other object under the skill's prefix. `remove --tier private` deletes the object, `rename --tier private` copies it to the new name with `nebula s3 copy` and deletes the old one, `list --tier private` prints one name per line, and `get --tier private --name <name> --path <file>` writes the one SKILL.md. These call only the existing s3 commands; nebula adds none. A private command takes no `--repo` and never reads or writes the checkout. An agent caller is refused every subcommand. Promote still reads the private skill from `--path`; r2d2 fetches it with `get` first. The `skills` package exports `Save`, `Remove`, `Rename`, `List`, `Get`, and `Promote`, which r2d2 calls in process.

## Data model direction

This is the note's model. It is the direction, not a requirement of this change, except the Session, Step, Check, and Lease fields in the spec and the two invariants it states.

- Agent: id, name, binary, state_dir, locked_settings, credential_vars, resume_command.
- Task: id, repo, requested_at, ended_at, status (running, ended, abandoned).
- Session: id, task_id, agent_id, parent_id (nullable), worktree, scratch_dir, tmux_pane, started_at, ended_at.
- Lease: id, session_id, kind (port_range, database, tunnel, job), name, released_at.
- ActionKind: id, name (edit, run, commit, push, spawn, merge, message, delete).
- Step: id, session_id, action_kind_id, attempted_at, outcome (refused, executed).
- FailureClass: id, name, budget (maximum acceptable survival rate).
- Guard: id, name, kind (refuse, reverse, verify), failure_class_id, evidence, removal_condition.
- Check: id, step_id, guard_id, result (allowed, refused, passed, failed), reversal_ref (nullable).
- Review: id, task_id, reviewed_at, depth (sampled, full).
- Error: id, step_id, failure_class_id, status (caught, survived), check_id or review_id.
- Skill: id, name, tier, content hash; each Session records the skill hashes it was given.

The other invariants in the note (an Error is caught or survived and never both; a Check's result fits its guard's kind; a child's task is its parent's) are the direction. Derived values, never stored: uncovered step, coverage gap, bypass, survival rate, trust. Starting FailureClasses: stale state, unknown blast radius, irreversible act, drift from the request, false "done", lost context, and runaway spawning.

## Repository versus the note

- The note lists "what c3po's store records today, compared with the data model" as unverified. Read from the code on 8 December 2026, the store has no Task, Session, Step, Check, Lease, Guard, or Error table. Its tables include `usage`, `idealake_topic`, `idealake_idea`, `google_token`, `gdrive_sync_entry`, `looptab_file`, `tui_session`, `tui_active`, `record`, and `meta`. This change does not claim that today's tables match the note.
- `tui_session` already uses the word session for a screen's resumable place (`c3po __session`). A harness Session is a different thing and needs a table name that does not collide.
- The `record` and `meta` tables in `c3po.sqlite` belong to nebula's tunnel (open change `screens-never-wait-and-keep-backups`), so the file already holds another App's rows.
- The note says the `c3po ast status --json` pre-edit check is written out in nebula's and c3po's AGENTS.md. It is also in tesseract's AGENTS.md.
- Today `c3po ast hook` is the only thing that denies a direct edit. Under this change it stops being the enforcement.

## Not yet verified

These are the note's assumptions. None is a requirement.

- Landlock stops a confined process from tracing or signalling the broker when both run as the same user, on the Omarchy kernel in use.
- Claude Code, Codex, and Grok Build each accept credentials injected at launch, with no browser login and no token written to their state directory.
- Each agent runs correctly with a read-only install and locked settings files. Self-update is expected to fail inside and is done from outside.
- An agent that sandboxes its own commands still works when nested inside the harness sandbox.
- Each agent's non-interactive mode works under the shim, so an orchestrator can spawn it.
- Each vendor's state directory tolerates several concurrent sessions.
- How the orchestrator starts workers today: as a shell command, or by typing into tmux panes. The second is the tmux escape and is rerouted through the broker first.
- What c3po's store records today, compared with the data model in the note (see above for what the code shows).

## Risks / Trade-offs

- Every guard costs speed and context on every task and encodes the weaknesses of today's models. That is why a Guard carries its evidence and its removal condition.
- Root and the operator can always shake the harness off. The goal is that the agent cannot, and that the operator cannot by accident.
- Tests and builds still run arbitrary code. The sandbox contains the damage but does not verify intent.
- Reads are not routed. Only writes, network, and secrets go through the broker.
- Until the network slice, curl and direct git push over HTTPS remain possible from inside. Until the signing slice, the remote does not reject an unsigned commit.
- A latent error nothing detects has no row, so the survival rate is a lower bound; with no Reviews it reads zero and means nothing.

## Open

- Whether the harness contract lives in its own repo or inside c3po. The note assumes its own repo.
- Landlock alone, or bubblewrap as well from slice 1.
- Whether tesseract or the harness owns each agent settings file.
- The survival-rate budget per FailureClass, and how many tasks the operator reviews.
- Which nebula store holds private skills. Decided: nebula s3, bucket `skills`, keys under `private/<name>/` (see Skills above).
- How private skills are versioned, given that public ones get history from git.
- Whether evals for a skill are stored beside it in the same tier.
