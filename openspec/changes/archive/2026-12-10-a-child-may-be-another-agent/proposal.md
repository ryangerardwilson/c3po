## Why

A Grok Session could not start Claude. Inside a Grok sandbox `claude`, `claude auth status`, and `claude --help` go through the shim and ask the broker for a child, and the broker refused: `spawn refused: ~/.claude is not writable by the parent session`. The scope guard checked the child's own agent state against what the parent may write, as if the parent granted it. `--writable` could not help, since its paths must sit inside the parent's set, and `c3po harness task` only runs on repos listed under `[[task]]`.

The child's agent state is not a grant from its parent. `~/.claude` and `~/.claude.json` are Claude's, the same state a Claude Session gets when the operator starts one; `~/.grok` is Grok's. A child must not be wider than its parent in what the parent grants, and another agent's state stays hidden both ways.

## What Changes

- The spawn scope guard checks only what the parent grants: each `--writable` path must sit inside the parent's writable set, and each `--lease` must be one the parent holds. A path outside, such as `/etc` or another repo, is still refused as `spawn_scope` and no child opens.
- The child's own agent state is no longer checked against the parent. A Grok Session can spawn Claude, and a Claude Session can spawn Grok. Spawning the same agent works as before.
- A `--writable` path that reaches another agent's state is refused as `spawn_scope`, so a Grok parent cannot hand `~/.grok` to a Claude child.
- The worktree stays read-only in the child's sandbox, repo writes still go through the broker, and depth, fan-out, and budget are unchanged.
- The open change `adopt-harness-runtime` says the same thing in "Child sessions are created by the broker" and its design, so the two do not contradict each other.

## Impact

- `harness/spawn.go` (`spawnRefusal`), `harness/spawn_test.go`.
- Spec `harness-runtime`: ADDED "A child's own agent state is not its parent's grant". The open change `adopt-harness-runtime` is corrected to match.
- Tesseract: unchanged; the refusal is c3po's.
- Migration: none. A Session already running keeps the broker it started with; new Sessions get this one after install. Version: minor, because a spawn the scope guard used to refuse now runs and callers that do not spawn are unchanged.
