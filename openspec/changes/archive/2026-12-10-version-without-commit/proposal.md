## Why

`c3po version` prints `1.6.0+e443c93`, and a dirty build prints `1.6.0+e443c93-dirty`. The operator reads a version, not a commit. The commit stays in git.

## What Changes

- `c3po version`, `c3po --version`, `c3po ast version`, and every desk's version line print the semantic version alone, such as `1.6.0`.
- A dirty tree does not change the version string.
- `install.sh` still stamps the commit, with `-dirty` on a dirty tree, into the `commit` field that `c3po ast version --json` reports. That field is not the version.
- **BREAKING**: a caller that required the `+<sha>` suffix no longer finds it.

## Capabilities

### New Capabilities

### Modified Capabilities

- `version`: `c3po version` prints the semantic version alone.

## Impact

`internal/version`, `ast/internal/version`, and `ast/README.md`. Harness Sessions record the plain version, so a Session started by an older build reads as stale until it ends. Rollback is the previous binary.
