## ADDED Requirements

### Requirement: The broker reaps the task runner
The broker SHALL wait for every task runner it starts, in the background, so that a runner that exits leaves no zombie. The send SHALL NOT wait for the runner or the child.

#### Scenario: The runner exits
- **GIVEN** the broker started a task's runner
- **WHEN** the runner exits
- **THEN** no process SHALL remain for it
- **AND** the send SHALL have returned when the runner started
