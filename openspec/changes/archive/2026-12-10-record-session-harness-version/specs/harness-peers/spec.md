## ADDED Requirements

### Requirement: Each Session records its harness version
A Session SHALL record the c3po version, with its build commit, that opened or resumed it. A running Session SHALL keep the harness it started with. An open Session whose version is not the running c3po's SHALL be stale; stale SHALL be derived and not stored. `c3po harness stale [--json]` SHALL list stale Sessions with their peers, and `c3po harness peer status` SHALL show each peer's Session version and whether it is stale. Nothing SHALL restart a Session; the operator restarts it.

#### Scenario: An older Session is stale
- **GIVEN** an open Session recorded with version `1.0.0+abc`
- **WHEN** c3po `1.1.0` runs `c3po harness stale`
- **THEN** that Session SHALL be listed

#### Scenario: A new Session is current
- **WHEN** a Session is opened by the running c3po
- **THEN** it SHALL record that c3po's version and SHALL NOT be stale
