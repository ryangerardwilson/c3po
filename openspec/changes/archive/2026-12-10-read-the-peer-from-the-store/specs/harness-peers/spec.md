## ADDED Requirements

### Requirement: The store is the one source of a Session's peer
Every broker operation that needs a Session's peer, `send`, `inbox`, `read`, `reply`, `tasks`, `whoami`, and `links`, SHALL read it from `harness_session` in c3po's store. The broker's in-memory copy of a Session SHALL follow the store and SHALL NOT decide on its own who a Session is.

#### Scenario: The broker's copy disagrees
- **GIVEN** the store records peer `p1` for Session `s1` and the broker's copy of `s1` names no peer
- **WHEN** a report to `p1` is sent and `s1`'s agent runs `c3po harness inbox`
- **THEN** the inbox SHALL list the report
- **AND** `c3po harness whoami` SHALL print `session s1, peer p1 at` its address
