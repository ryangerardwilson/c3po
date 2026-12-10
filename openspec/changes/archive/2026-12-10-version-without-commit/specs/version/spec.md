## MODIFIED Requirements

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
