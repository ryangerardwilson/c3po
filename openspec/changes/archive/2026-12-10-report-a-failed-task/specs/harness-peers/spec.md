## ADDED Requirements

### Requirement: A task that did no work reports its failure
When the broker cannot start a task's runner, it SHALL end the child and SHALL send the sending peer a report in reply to the task whose first line is `task <id> failed:` and the cause. When a child exits with no executed Step other than its closing checks, and exits non-zero or prints no summary, the reply SHALL be such a failure report with the tail of the child's output, the sender's pane SHALL get a line saying the task failed, and the recipient's pane SHALL get a line saying there is nothing to merge.

#### Scenario: The runner cannot start
- **GIVEN** a task link from abc 3 to xyz 1
- **WHEN** abc 3's agent sends xyz 1 a task and the runner does not start
- **THEN** the send SHALL exit non-zero
- **AND** abc 3's inbox SHALL hold a report `task <id> failed: the broker could not start child` its id
- **AND** the child SHALL be ended

#### Scenario: The child does nothing
- **WHEN** a task's child exits 3 with no executed Step
- **THEN** the sender's report SHALL start `task <id> failed: child <child> exited 3 without doing work`
