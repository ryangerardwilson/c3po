## ADDED Requirements

### Requirement: An interventionist run is confined in a wide sandbox
An interventionist run SHALL be confined. The harness repositories and the harness config directory SHALL be writable, with the agent's own state and the run's scratch; everything else SHALL be read-only, and the host's secrets, c3po's sqlite, and the escape sockets SHALL stay hidden. An interventionist run SHALL never be unconfined.

#### Scenario: The wide sandbox
- **GIVEN** an interventionist run
- **WHEN** its agent writes a file in a harness repository and in the harness config directory
- **THEN** both writes SHALL succeed
- **AND** a write elsewhere in the home SHALL fail
- **AND** reading `~/.ssh` SHALL fail

### Requirement: An intervention resolves only when checked and installed
`c3po harness root resolve <request> --repo <repo> --commit <sha> --change <name> [--guard <name>]...` SHALL mark a released intervention `resolved` only when the repository is a harness repository holding the commit, the OpenSpec change exists at that commit, the c3po on the operator's PATH was built from that commit, and every `[root] checks` command passes in a clean checkout of it. The default checks SHALL be the escape and lever tests and the full test suite. Otherwise nothing SHALL change and the failed condition SHALL be named. Each named guard SHALL record the intervention. The requesting pane SHALL be told to restart its agent. The root agent SHALL NOT install the fix.

#### Scenario: Not installed
- **GIVEN** the installed c3po was built from another commit
- **WHEN** the operator resolves the intervention
- **THEN** it SHALL stay `released`

#### Scenario: Everything holds
- **GIVEN** the change exists at the commit, the installed c3po is that commit, and the checks pass
- **WHEN** the operator resolves the intervention with `--guard git`
- **THEN** it SHALL be `resolved` with the change and commit recorded
- **AND** the guard `git` SHALL record the request

### Requirement: Every broker operation names its lever
Every operation the broker serves SHALL name its lever in the lever table, and the test suite SHALL fail when one does not.

#### Scenario: A new operation without a lever
- **WHEN** an operation is added to the broker's handler without a lever
- **THEN** the lever test SHALL fail
