## MODIFIED Requirements

### Requirement: A top-level Session records its peer
The launcher SHALL ask tesseract which peer its pane is with `tesseract resolve pane <pane>`, and SHALL record that id as the Session's `peer_id`. A top-level Session with no `peer_id` SHALL ask again whenever it sends, reads its inbox, answers an ask, or runs `tasks`, `whoami`, or `links`, before anything is refused, and SHALL record the peer tesseract names then under the same rules. A Session whose `peer_id` the store already holds SHALL adopt it and SHALL NOT ask tesseract again. A child Session SHALL have no `peer_id`. A confined Session SHALL NOT name a root peer; only the Session of an agent the operator starts in the root session SHALL name one. A peer SHALL have at most one open top-level Session: when the earlier Session's broker does not answer, the launcher or the broker SHALL close it as abandoned and go on; when it answers, a confined launch SHALL be refused and a later binding SHALL leave the Session without a peer and say why, while a root-session start SHALL become a child of the earlier Session. The Session that asks SHALL never count as the other open Session of its own peer. When tesseract names no peer, the Session SHALL have none. c3po SHALL NOT read tmux layout except through a tesseract command.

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

#### Scenario: A Session does not collide with itself
- **GIVEN** Session `a3116d58776ba42f` is the open Session of peer `f714a61d920cc791`, its broker answers, and the broker's copy of the Session has lost its peer
- **WHEN** its agent runs `c3po harness inbox`
- **THEN** the Session SHALL adopt `f714a61d920cc791` from the store and list its inbox
- **AND** it SHALL NOT be refused with `peer f714a61d920cc791 already runs session a3116d58776ba42f`
