## ADDED Requirements

### Requirement: A sender sees how its tasks are doing
`c3po harness tasks [<task-id>]` inside a Session SHALL ask the broker, which SHALL list each task the Session's peer sent with its address, its state, and its child. The state SHALL be `waiting for its runner`, `running`, the first line of the child's report less `task <id>`, such as `finished: exit 0` or `failed: <why>`, or `ended with no report`. With an id the broker SHALL print the child, its branch, the state, the report to read, and the tail of the runner's log. The runner SHALL write the child's output to that log while the child runs. The state SHALL be derived and SHALL NOT be stored. A peer SHALL see only the tasks it sent. `tasks` SHALL be a broker operation whose lever is verified.

#### Scenario: A running task
- **GIVEN** abc 3 sent xyz 1 task 5 and its runner has started and logged `halfway there`
- **WHEN** abc 3's agent runs `c3po harness tasks 5`
- **THEN** it SHALL print `state: running` and `halfway there`

#### Scenario: Another peer's task
- **WHEN** xyz 1's agent runs `c3po harness tasks 5`
- **THEN** it SHALL be refused as a task this peer did not send
