## MODIFIED Requirements

### Requirement: watch reaches the broker

`c3po harness watch <message-id>` SHALL be sent to the Session's broker as `inbox` and `read` are. Outside a Session it SHALL fail with "not inside a harness Session", never as an unknown command. `c3po harness watch jfdi` SHALL NOT be a command.

#### Scenario: watch outside a Session

- **WHEN** the operator runs `c3po harness watch 1` outside every Session
- **THEN** it SHALL exit 1 saying it is not inside a harness Session

#### Scenario: watch inside a Session

- **WHEN** an agent runs `c3po harness watch` with no message
- **THEN** the broker SHALL answer with its usage line
