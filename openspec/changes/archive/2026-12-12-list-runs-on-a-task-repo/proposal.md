## Why

A Session pushed a deploy through the broker to `American-Dream-Enterprises-LLC/MONO-REPO`, the origin of a `[[task]]` repo, while its own worktree's origin is another repository. `gh run view` and `gh run watch` may carry `-R` once a run number is known, but `gh run list` refuses `-R`, so the Session had no way to learn the number of the deploy run. `gh` inside the sandbox cannot read `~/.config/gh`, and that stays hidden; the broker keeps running `gh`.

## What Changes

- `gh run list` and `gh pr list` may carry `-R`/`--repo <owner/name>`. The broker resolves the slug as it does for every other shape: it must be the origin of the Session's worktree or of a `[[task]]` repo, the broker passes git's spelling, and any other slug is refused without starting `gh`. A list without `-R` still runs in the worktree against its own origin.
- `gh run list` alone may also carry `--workflow <name>`, `--branch <name>`, and `--commit <sha>`, each once and each checked against a fixed form. The broker puts them on the command line it composes, after `--repo` and `--limit`. No other flag is added; `--json`, `--jq`, and a filter on `run view` stay refused.
- The harness prompt gains one sentence: `gh run list -R <owner/name>` lists runs for the worktree's origin or a `[[task]]` repo, the three filters narrow it, and `run view` and `run watch` take the id from that list with the same `-R`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `harness-runtime`: a Session lists Actions runs and pull requests on its worktree's origin or a `[[task]]` repo, and narrows a run list by workflow, branch, or commit.

## Impact

- Code: `harness/gh.go`, `harness/prompt.go`, `harness/command.go`, `harness/launch.go`, `README.md`.
- The unarchived `adopt-harness-runtime` change still says `-R` needs a number; this requirement widens that for `run list` and `pr list`.
- A Session that is already running keeps the broker it started with until it is restarted.
- Version: minor, a Session can list runs it could not list before, and existing `gh` commands still work.
