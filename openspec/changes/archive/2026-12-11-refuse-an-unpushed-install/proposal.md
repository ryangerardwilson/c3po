## Why

`c3po version check` is the install gate, and with a dirty tree it skipped the rule that HEAD moved the version and passed. Agents bumped the constant, installed from the dirty tree, and never committed or pushed. The installed binary said 4.0.0 while origin was still at 3.3.0.

## What Changes

- An install is a release of the commit that is checked out. `c3po version check` refuses a tree with uncommitted or untracked changes, and refuses HEAD when the branch has no upstream or the upstream does not contain HEAD.
- Those two refusals say to commit and push. They do not name `c3po version bump`, since the bump is not what is missing.
- The tag rule and the HEAD^ rule stay, and now run on a clean tree only.
- `install.sh` dies with a message that no longer says the fix is a bump.
- The harness commit gate (pending) is unchanged.

## Capabilities

### New Capabilities

### Modified Capabilities

- `version`: an install requires a clean tree whose HEAD is on its upstream.

## Impact

`internal/version`, `internal/scout`, and `install.sh`. Migration: an agent that installed from a dirty or unpushed tree must now commit and push first. This is a new refusal, the rule this change introduces, so c3po moves a minor, 4.0.0 to 4.1.0. Rollback is the previous binary.
