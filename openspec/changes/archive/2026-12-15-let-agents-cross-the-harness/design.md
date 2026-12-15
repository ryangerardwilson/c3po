## Context

A confined Session runs in a user namespace that maps the operator's uid and gid to 0, in a private mount namespace that seals locked paths read-only, under Landlock. The broker runs outside all three.

## Decisions

### The home directory is searchable; it is not listable

On the host, `/home/ryan` is `drwx------ ryan:ryan`. Inside the namespace the operator's uid is 0 and owns it, so the directory is searchable: `cd ~` works and `getcwd` works under it. A probe confined like a Session, with the host's Hidden list, showed `cd ~` and `pwd` succeed and `ls ~` fail with `Permission denied`.

The denial is Landlock's. A directory that holds a Hidden path gets no rule of its own, so nothing grants it `READ_DIR`; the grant goes to each of its other children. `/home/ryan` holds `~/.ssh`, `~/.aws`, `~/.netrc`, and the others, so it cannot be listed. Landlock rights reach every descendant, so `READ_DIR` on `/home/ryan` would also list `~/.ssh` and the other Hidden directories. This change does not do that and does not open the home directory.

bun 1.3.14, which the monorepo pins in `mise.toml`, opens every ancestor of its working directory below `/` as a directory. When one of them cannot be listed it stops with `CouldntReadCurrentDirectory`. bun 1.4.1 runs `bun run` in the same sandbox. The 14 Dec failure was a Hidden path making `/home/ryan` unlistable, with the cwd under it, plus bun 1.3.14. It was not a search denial. The fix within this boundary is a bun that does not need to list the ancestors. That is the repo's pin and this change does not touch it. `home_test.go` holds the finding: a `0700` directory the operator owns is searchable and `getcwd` works under it, a Hidden path is `EACCES`, and the worktree and scratch are readable.

A Grok Session already has `~/.grok` as its own state, so its logs are readable and writable. Only `config.toml`, `pager.toml`, `skills`, and `installed-plugins` are sealed read-only, and they stay sealed.

### The cwd reset is the agent CLI's

The broker does not reset a shell's directory. `aws` runs in the request's directory, and `ast` writes resolve from it. The shell going back to the worktree after each command is Claude Code's Bash tool returning to its launch directory. This change does not patch Claude Code. `gh` used to refuse a request from the scratch; it now takes a request from the worktree, scratch, or build directory and still runs gh in the worktree, where gh finds the repository. `C3PO_SCRATCH` and `C3PO_WORKTREE` are absolute, so `cd "$C3PO_SCRATCH"` is short. A child bash inherits them, so `path.sh` needs nothing more.

### mise and bun state go to the build directory

`mise doctor` on this machine shows `state: ~/.local/state/mise` and `MISE_STATE_DIR` moves it (mise 2026.12.4). Under the sandbox, with `MISE_STATE_DIR` in the build directory, `mise exec -- bun --version` runs with no error. `XDG_STATE_HOME` and `HOME` are unchanged. bun 1.3.14 reads `BUN_INSTALL_CACHE_DIR` for its package cache, so it goes to the build directory too.

### Container CLIs run as the operator

The namespace maps one uid and one gid, so the `docker` supplementary group is gone and `/run/docker.sock` (`root:docker`, `660`) denies the process. As uid 0, podman also takes itself to be rootful and tries to create `/var/lib/containers` and `/run/libpod`. Unhiding the socket would not help. The broker runs `docker`, `podman`, and `supabase` the way it runs `aws`: the real binary on the operator's PATH, the operator's environment, home, and groups, no namespace, no Landlock, stdin empty, up to 30 minutes. It does not judge the command. supabase's own docker client then has the operator's groups. The socket stays hidden and is not proxied. The broker runs the command in the request's directory when it is inside the Session's worktree, scratch, or build, and otherwise in the worktree.

### Read-only agent commands are reads, not Sessions

`agentread` runs the agent's real binary with the operator's environment and account home, under `c3po __confine` with a policy whose only writable path is the calling Session's scratch and whose Hidden list is the Host's. The agent's state is readable, so `grok export` reads `~/.grok`, and the kernel refuses any write outside the scratch. `grok export` names its output as a second positional and its debug log with `--debug-file`; the broker refuses either outside the scratch, and refuses `--clipboard` and `--leader-socket`.

### Fork

All three CLIs on this machine can continue a conversation under a new id: `claude --resume <id> --fork-session` (2.1.296), `grok --resume <id> --fork-session` (2.0.21), and `codex fork <id>` (0.162.1). c3po finds the source id in the agent's own index for the source worktree: the newest `<config>/projects/<slug>/*.jsonl` for Claude, the newest rollout whose `session_meta` cwd is in the worktree for Codex, and the newest Grok index entry for it. Claude keys conversations by project directory. c3po therefore copies the source transcript into the new worktree's project directory before Claude starts. A Grok resume with `--fork-session` opens a new worktree and does not adopt the source one. The fork's worktree is cut from the repo's HEAD, not from the source branch.
