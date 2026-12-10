## ADDED Requirements

### Requirement: A peer is a stable id owned by c3po
c3po SHALL keep each peer in `harness_peer` with an id that carries no meaning, a kind of `harnessed` or `root`, when it was opened, and when it was closed. `c3po harness peer open [--root]` SHALL record a peer and print its id. `c3po harness peer close <id>` SHALL set closed_at. `c3po harness peer list` SHALL print each peer. `peer open` and `peer close` SHALL refuse inside a Session.

#### Scenario: Tesseract opens a peer
- **WHEN** tesseract runs `c3po harness peer open`
- **THEN** c3po SHALL print a new id
- **AND** `harness_peer` SHALL hold it with kind `harnessed`

#### Scenario: An agent cannot open a peer
- **GIVEN** a process inside a harness Session
- **WHEN** it runs `c3po harness peer open`
- **THEN** the command SHALL exit non-zero and record nothing

### Requirement: A top-level Session records its peer
The launcher SHALL ask tesseract which peer its pane is with `tesseract resolve pane <pane>`, and SHALL record that id as the Session's `peer_id`. A child Session SHALL have no `peer_id`, and no Session SHALL name a root peer. A peer SHALL have at most one open top-level Session: when the earlier Session's broker does not answer, the launcher SHALL close it as abandoned and go on; when it answers, the launch SHALL be refused. When tesseract names no peer, the Session SHALL have none. c3po SHALL NOT read tmux layout except through a tesseract command.

#### Scenario: A launch in a managed pane
- **GIVEN** tesseract resolves the launching pane to peer `p1`
- **WHEN** the operator runs `c3po claude` there
- **THEN** the Session SHALL record `peer_id` `p1`

#### Scenario: A second open Session is refused
- **GIVEN** peer `p1` has an open Session whose broker answers
- **WHEN** a second Session for `p1` is opened
- **THEN** it SHALL be refused

#### Scenario: A dead Session gives way
- **GIVEN** peer `p1` has an open Session whose broker socket does not answer
- **WHEN** the operator launches an agent in `p1`'s pane
- **THEN** the earlier Session SHALL be ended and its Task marked abandoned
- **AND** the new Session SHALL record `p1`

### Requirement: The peer migration keeps every Session
Migration 16 SHALL rebuild `harness_session` with `peer_id`, copying every row with its id, and SHALL be safe to apply twice.

#### Scenario: Rows survive
- **GIVEN** a store at version 15 with Sessions, Steps, and Files
- **WHEN** migration 16 runs, and then its sql runs again
- **THEN** every Session SHALL keep its id and columns, with `peer_id` NULL
