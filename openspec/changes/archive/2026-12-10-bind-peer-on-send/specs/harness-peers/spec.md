## MODIFIED Requirements

### Requirement: A top-level Session records its peer
The launcher SHALL ask tesseract which peer its pane is with `tesseract resolve pane <pane>`, and SHALL record that id as the Session's `peer_id`. A top-level Session with no `peer_id` SHALL ask again whenever it sends, reads its inbox, or runs `whoami` or `links`, before anything is refused, and SHALL record the peer tesseract names then under the same rules. A child Session SHALL have no `peer_id`, and no Session SHALL name a root peer. A peer SHALL have at most one open top-level Session: when the earlier Session's broker does not answer, the launcher or the broker SHALL close it as abandoned and go on; when it answers, the launch SHALL be refused and a later binding SHALL leave the Session without a peer and say why. When tesseract names no peer, the Session SHALL have none. c3po SHALL NOT read tmux layout except through a tesseract command.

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

#### Scenario: A session managed after launch binds on send
- **GIVEN** an agent started in pane `%9` of an unmanaged session, so its Session has no peer
- **AND** the operator then runs `tesseract manage session r2d2`, which stamps `%9` as peer `p9`
- **WHEN** the agent sends along a link from `p9`
- **THEN** the Session SHALL record `peer_id` `p9` and the send SHALL go through without a restart
