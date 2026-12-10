## ADDED Requirements

### Requirement: An agent files a jfdi request and nothing runs
`c3po harness jfdi <what>` inside a Session SHALL record a `jfdi` request with the requesting Session and its want, as a `message` Step, and SHALL ask tesseract to mark the requesting pane. It SHALL NOT start any root run. A harnessed agent SHALL NOT contact root by any other way the harness controls.

#### Scenario: Filing starts nothing
- **WHEN** an agent runs `c3po harness jfdi "rotate the deploy key"`
- **THEN** a request SHALL be `requested`
- **AND** no root run SHALL exist

### Requirement: Only the operator releases root
`c3po harness root release <id>` and `root decline <id>` SHALL refuse inside a Session. Only the operator SHALL move a request out of `requested`. Release SHALL ask tesseract for a free root pane, SHALL record a root run on that root peer in `jfdi` mode for a jfdi request and `interventionist` mode for an intervention, and SHALL ask tesseract to start `c3po harness root run <run>` in that pane. Decline SHALL mark the request `declined` and clear the pane's mark.

#### Scenario: An agent cannot release
- **GIVEN** a requested jfdi
- **WHEN** a process inside a Session runs `c3po harness root release` on it
- **THEN** the command SHALL exit non-zero and the request SHALL stay `requested`

#### Scenario: The operator releases
- **WHEN** the operator releases a jfdi request
- **THEN** a run SHALL be recorded on a root peer in `jfdi` mode
- **AND** tesseract SHALL be asked to start it in that peer's pane

### Requirement: A jfdi run is unconfined and recorded
`c3po harness root run <run>` SHALL run once. A jfdi run SHALL run its agent unconfined. The harness SHALL record who asked, what for, when it was released, when it ended, the harness version before and after, and which watched repositories had uncommitted changes or new commits afterwards. Files the run changed in an open Session's worktree SHALL be recorded as written by the run, and that Session's reconcile SHALL NOT report them as bypasses. When the run ends, the request SHALL be `resolved` and the requesting pane SHALL get a notice with the run's summary. The harness SHALL guarantee nothing about what a jfdi run did.

#### Scenario: A run's writes are not a bypass
- **GIVEN** a jfdi run changed `a.txt` in an open Session's worktree
- **WHEN** that Session closes
- **THEN** reconcile SHALL NOT list `a.txt`
- **AND** `harness_root_write` SHALL hold the run, the Session, the path, and the hash

#### Scenario: A run executes once
- **GIVEN** a run that already started
- **WHEN** `c3po harness root run` is given it again
- **THEN** it SHALL refuse

### Requirement: A jfdi run stays unexplained until noted
A jfdi run SHALL be unexplained until the operator runs `c3po harness root explain <run> <text>`, naming the harness change that would have made it unnecessary. `c3po harness root unexplained` SHALL list the unexplained jfdi runs.

#### Scenario: Explaining a run
- **GIVEN** an ended jfdi run with no explanation
- **WHEN** the operator explains it
- **THEN** `root unexplained` SHALL no longer list it
