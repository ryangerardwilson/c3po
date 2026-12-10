## ADDED Requirements

### Requirement: An agent lists the addresses it may send to
`c3po harness links` inside a Session SHALL ask the broker, which SHALL print one line per live address that the Session's peer holds an unrevoked link to, with what the links there allow, `report`, `task`, or `report, task`. It SHALL list only what a send from that Session would get through now. It SHALL print no peer id or link id, no link to the Session's own peer, no recipient without an open harness Session, and no task link inside a task's Session. A Session with no peer SHALL be refused with the reason. `links` SHALL be a broker operation whose lever is verified.

#### Scenario: Two kinds to one address
- **GIVEN** report and task links from abc 3's peer to r2d2 1's peer, which runs a Session
- **WHEN** abc 3's agent runs `c3po harness links`
- **THEN** it SHALL print `r2d2 1` with `report, task`
- **AND** it SHALL print no peer id

#### Scenario: A link an agent cannot use is not listed
- **GIVEN** a report link from abc 3's peer to a pane that runs no harness Session
- **WHEN** abc 3's agent runs `c3po harness links`
- **THEN** that address SHALL NOT be listed
