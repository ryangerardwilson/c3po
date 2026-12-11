## REMOVED Requirements

### Requirement: c3po version check refuses an unmoved version
**Reason**: A dirty tree passed the install check, so an uncommitted, unpushed bump was installed and reported as released.
**Migration**: Replaced by "c3po version check refuses an unmoved or unpushed version". Commit and push before you install.

## ADDED Requirements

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

## MODIFIED Requirements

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
