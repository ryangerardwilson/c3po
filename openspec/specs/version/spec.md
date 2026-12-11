# version Specification

## Purpose
Every installed c3po commit moves its version. c3po version bump moves it, and c3po version check, install.sh, and c3po harness commit refuse a version that did not move.
## Requirements
### Requirement: An installed commit moves the version
Every commit that is installed SHALL move the source version in the same commit. `c3po version` SHALL print the semantic version alone. The git commit SHALL NOT be part of the version, and a dirty tree SHALL NOT change the version string. The agent SHALL choose the level; there SHALL be no silent default. A patch SHALL be a fix: commands, files, and stored data still work as they did, and the behavior already promised is what ships. A minor SHALL be behavior an existing caller can ignore: a new command, a new flag, or a new file an old caller does not read. A new refusal SHALL count as minor only when that refusal is the rule the change introduces. A major SHALL be a change after which something that used to succeed fails, or a stored file, a database, or a flag changes meaning, so callers have to change. When unsure between patch and minor, the agent SHALL choose minor. When unsure between minor and major, the agent SHALL choose major. The agent SHALL state the level and a one-sentence reason and then run `c3po version bump <level>`; the operator does not approve the level.

#### Scenario: A fix is a patch
- **WHEN** a commit fixes a command so it does what its spec already promised
- **THEN** the agent SHALL run `c3po version bump patch` in that commit
- **AND** the agent SHALL say `patch` and one sentence why

#### Scenario: A meaning change is a major
- **WHEN** a commit makes a flag mean something else
- **THEN** the agent SHALL run `c3po version bump major` in that commit

#### Scenario: A dirty build prints the plain version
- **GIVEN** the source version is `2.0.0` and the binary was built from a tree with uncommitted changes
- **WHEN** the operator runs `c3po version`
- **THEN** stdout SHALL be `c3po 2.0.0`
- **AND** it SHALL NOT contain `+`, a commit, or `-dirty`

### Requirement: c3po version bump rewrites both literals
`c3po version` and `c3po --version` SHALL print only `c3po <version>`. `c3po version bump patch|minor|major` SHALL rewrite the Version literal in `internal/version/version.go` and `ast/internal/version/version.go` of the checkout that holds the working directory, and SHALL print the new version on stdout. It SHALL refuse and write nothing when the level is missing or is not `patch`, `minor`, or `major`, when the two literals differ, when either is not plain X.Y.Z, or when the tag `v<new>` already exists.

#### Scenario: A minor bump moves both files
- **GIVEN** both literals are `0.5.0`
- **WHEN** the agent runs `c3po version bump minor`
- **THEN** both literals SHALL be `0.6.0`
- **AND** stdout SHALL be `0.6.0`

#### Scenario: A bare bump writes nothing
- **WHEN** the agent runs `c3po version bump`
- **THEN** the command SHALL exit non-zero
- **AND** neither file SHALL change

#### Scenario: Mismatched literals are refused
- **GIVEN** the two literals differ
- **WHEN** the agent runs `c3po version bump minor`
- **THEN** the command SHALL exit 1 and SHALL write nothing

#### Scenario: An existing tag is refused
- **GIVEN** the literals are `0.5.0` and the tag `v0.6.0` exists
- **WHEN** the agent runs `c3po version bump minor`
- **THEN** the command SHALL exit 1 and SHALL write nothing

### Requirement: install.sh refuses an unmoved version
`install.sh` SHALL build into a temp binary, run `<temp> version check --root <source>`, and install over the installed binary only when that exits 0. A failed check SHALL leave the installed binary unchanged. Its error SHALL NOT say that a bump is the fix; the check's own line says what is missing.

#### Scenario: A failed check keeps the installed binary
- **GIVEN** a clean source checkout whose HEAD did not move the version
- **WHEN** the operator runs `install.sh`
- **THEN** it SHALL exit non-zero
- **AND** the installed `c3po` SHALL be the one that was there before

#### Scenario: A dirty checkout does not install
- **GIVEN** a source checkout whose version was bumped but not committed
- **WHEN** the operator runs `install.sh`
- **THEN** it SHALL exit non-zero
- **AND** the installed `c3po` SHALL be the one that was there before

### Requirement: A harness commit refuses an unmoved version
`c3po harness commit` SHALL run the check on the Session's worktree before `git add -A`. A repo with no `internal/version/version.go` SHALL commit as before. When only `internal/version/version.go` exists, its constant SHALL differ from HEAD's whenever the commit changes any other file. When both c3po version files exist they SHALL agree and be plain X.Y.Z, and the `internal` constant SHALL differ from HEAD's whenever the commit changes any other file. A bump in the same commit SHALL pass. A refused commit SHALL exit 1, SHALL stage nothing, and SHALL be recorded as a refused Step whose guard is `version`.

#### Scenario: A repo without a version file still commits
- **GIVEN** a Session on a repo with no version file
- **WHEN** the agent changes a file and runs `c3po harness commit`
- **THEN** the commit SHALL land on the Session's branch

#### Scenario: A change without a bump is refused
- **GIVEN** a Session on a repo with `internal/version/version.go`
- **WHEN** the agent changes another file and runs `c3po harness commit` without moving the constant
- **THEN** the command SHALL exit 1 and name `c3po version bump`
- **AND** no commit SHALL be made

#### Scenario: A change with a bump commits
- **GIVEN** the same Session
- **WHEN** the agent moves the constant and runs `c3po harness commit`
- **THEN** the commit SHALL land on the Session's branch

### Requirement: c3po version check refuses an unmoved or unpushed version
`c3po version check [--root <dir>]` SHALL check the repo at `<dir>`, which defaults to the current directory. An install SHALL be a release of the commit that is checked out. The check SHALL exit 1 and name `c3po version bump` when the version constants differ, when one is not plain X.Y.Z, when the constant is not greater than the highest `vX.Y.Z` tag unless that tag points at HEAD, or when HEAD's constant equals HEAD^'s and no tag points at HEAD. It SHALL exit 1 and say to commit and push, without naming `c3po version bump`, when the worktree has uncommitted changes or untracked files, when the branch has no upstream, or when the upstream does not contain HEAD. A repo with no version file SHALL pass with exit 0. The check SHALL be one Go function that the command, `install.sh` through the command, and the harness call. The harness commit gate SHALL NOT look at the upstream.

#### Scenario: A clean commit that did not bump is refused
- **GIVEN** a clean tree whose HEAD keeps HEAD^'s version
- **WHEN** the agent runs `c3po version check`
- **THEN** the command SHALL exit 1 and name `c3po version bump`

#### Scenario: A dirty tree is refused
- **GIVEN** a tree with uncommitted changes or an untracked file, even one whose worktree version moved
- **WHEN** the agent runs `c3po version check`
- **THEN** the command SHALL exit 1 and say to commit and push
- **AND** it SHALL NOT name `c3po version bump`

#### Scenario: A commit that is not on the upstream is refused
- **GIVEN** a clean tree whose HEAD moved the version and whose branch has no upstream, or whose upstream does not contain HEAD
- **WHEN** the agent runs `c3po version check`
- **THEN** the command SHALL exit 1 and say to commit and push
- **AND** it SHALL NOT name `c3po version bump`

#### Scenario: A pushed commit that bumped passes
- **GIVEN** a clean tree whose HEAD moved the version above every tag and is on its upstream
- **WHEN** the agent runs `c3po version check`
- **THEN** the command SHALL exit 0

#### Scenario: A repo without a version file passes
- **GIVEN** a repo with no version file and uncommitted changes
- **WHEN** the agent runs `c3po version check`
- **THEN** the command SHALL exit 0

