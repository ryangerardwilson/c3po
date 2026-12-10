## ADDED Requirements

### Requirement: A task runs in a child Session under the recipient
`c3po harness send <session> <position> task` SHALL need an unrevoked link that allows tasks. The broker SHALL record the message and the send as a `message` Step whose lever is reversible, SHALL open a child Session whose parent is the recipient's open Session, branched from that Session's worktree, with no pane and no peer, and SHALL record the assignment as a `spawn` Step on the recipient's Session. The child SHALL count against the recipient Session's depth, fan-out, and budget; over a limit the send SHALL be refused. The child SHALL run the recipient's own agent with the message as its prompt. The recipient's pane SHALL get one line and its conversation SHALL be untouched. A task message SHALL have at most one assignment and a report none.

#### Scenario: A task does not enter the recipient's conversation
- **GIVEN** a task link from abc 3 to xyz 1 and xyz 1 runs a Session
- **WHEN** abc 3's agent sends xyz 1 a task
- **THEN** a child Session SHALL be opened under xyz 1's Session and run the task
- **AND** xyz 1's pane SHALL get only one-line notices

#### Scenario: A report link does not carry a task
- **GIVEN** only a report link from abc 3 to xyz 1
- **WHEN** abc 3's agent sends xyz 1 a task
- **THEN** the send SHALL be refused with the check `link`

### Requirement: A finished task replies to the sender
When the child closes, the broker SHALL reconcile it, SHALL run the closing checks, and SHALL send the sending peer a report in reply to the task holding the checks and the child's summary. The recipient SHALL merge the child's branch through the broker with `c3po harness merge <child>` when it wants the work; until then the work SHALL stay on the child's branch.

#### Scenario: The reply waits in the sender's inbox
- **WHEN** the task's child finishes
- **THEN** the sender's inbox SHALL hold a report in reply to the task with the child's summary
- **AND** after `c3po harness merge <child>` in xyz 1's Session the child's files SHALL be in xyz 1's worktree

### Requirement: A task child sends no task
A Session that is an assignment's child, or descends from one, SHALL be refused a task send with the check `task_child`, and MAY send reports.

#### Scenario: A child asks for another task
- **GIVEN** a task child under xyz 1
- **WHEN** it sends a task
- **THEN** the send SHALL be refused
