## Why

The source version only moved when someone remembered. Commits were installed with the same `Version` and only `+<sha>` changed, so `c3po 0.5.0+<sha>` named several different behaviors.

## What Changes

- Every commit that is installed moves the version in the same commit. `+<sha>` stays build metadata, including `-dirty`.
- The agent chooses patch, minor, or major, states the level and a one-sentence reason, and runs the bump. There is no silent default.
- `c3po version bump patch|minor|major` rewrites the Version literal in `internal/version/version.go` and `ast/internal/version/version.go`.
- `c3po version check [--root <dir>]` exits 1 when the version did not move.
- `install.sh` builds a temp binary, runs its version check against the source, and installs only when that passes.
- `c3po harness commit` refuses a commit that changes files and leaves the version constant where HEAD has it. A repo without a version file commits as before.
- `c3po version` and `c3po --version` still print only the version.

## Capabilities

### New Capabilities

- `version`: the version rule, its levels, the bump and check commands, the install refusal, and the harness refusal.

### Modified Capabilities

None.

## Impact

- Specs: `openspec/specs/version/spec.md`
- Code: `internal/version/`, `internal/scout/`, `harness/commit.go`, `install.sh`
- Docs: `README.md`, `openspec/config.yaml`
- Migration: minor bump, 0.5.0 to 0.6.0. `c3po version` prints as before; the install refusal and the harness refusal are the rule this change introduces. v0.5.0 is tagged at the last commit that has 0.5.0. A harness commit in a repo with `internal/version/version.go`, such as r2d2, now needs a bump.
