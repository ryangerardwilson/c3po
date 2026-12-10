# harness-root Specification

## Purpose
TBD - created by archiving change add-harness-root-and-jfdi. Update Purpose after archive.
## Requirements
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

### Requirement: A blocked agent files an intervention citing its refusal
`c3po harness intervene [--step <id>] <what> [--context <text>]` inside a Session SHALL record an `intervention` request that cites a refused Step of the requesting Session: the named one, or the Session's latest refused Step. A Step that is not a refused Step of that Session SHALL be refused, and with no refused Step nothing SHALL be filed. The requesting pane SHALL be marked through tesseract. The request SHALL be released or declined only by the operator, and a release SHALL record an `interventionist` run. `c3po harness root pending` SHALL show the cited Step's action, guard, and detail.

#### Scenario: The latest refusal is cited
- **GIVEN** the broker refused the Session's push with the guard `git`
- **WHEN** the agent runs `c3po harness intervene "let the broker push tags"`
- **THEN** an intervention request SHALL cite that Step
- **AND** `root pending` SHALL show the guard `git`

#### Scenario: Nothing to cite
- **GIVEN** a Session with no refused Step
- **WHEN** its agent runs `c3po harness intervene "x"`
- **THEN** nothing SHALL be filed

### Requirement: An interventionist run is confined in a wide sandbox
An interventionist run SHALL be confined. The harness repositories and the harness config directory SHALL be writable, with the agent's own state and the run's scratch; everything else SHALL be read-only, and the host's secrets, c3po's sqlite, and the escape sockets SHALL stay hidden. An interventionist run SHALL never be unconfined.

#### Scenario: The wide sandbox
- **GIVEN** an interventionist run
- **WHEN** its agent writes a file in a harness repository and in the harness config directory
- **THEN** both writes SHALL succeed
- **AND** a write elsewhere in the home SHALL fail
- **AND** reading `~/.ssh` SHALL fail

### Requirement: An intervention resolves only when checked and installed
`c3po harness root resolve <request> --repo <repo> --commit <sha> --change <name> [--guard <name>]...` SHALL mark a released intervention `resolved` only when the repository is a harness repository holding the commit, the OpenSpec change exists at that commit, the c3po on the operator's PATH was built from that commit, and every `[root] checks` command passes in a clean checkout of it. The default checks SHALL be the escape and lever tests and the full test suite. Otherwise nothing SHALL change and the failed condition SHALL be named. Each named guard SHALL record the intervention. The requesting pane SHALL be told to restart its agent. The root agent SHALL NOT install the fix.

#### Scenario: Not installed
- **GIVEN** the installed c3po was built from another commit
- **WHEN** the operator resolves the intervention
- **THEN** it SHALL stay `released`

#### Scenario: Everything holds
- **GIVEN** the change exists at the commit, the installed c3po is that commit, and the checks pass
- **WHEN** the operator resolves the intervention with `--guard git`
- **THEN** it SHALL be `resolved` with the change and commit recorded
- **AND** the guard `git` SHALL record the request

### Requirement: Every broker operation names its lever
Every operation the broker serves SHALL name its lever in the lever table, and the test suite SHALL fail when one does not.

#### Scenario: A new operation without a lever
- **WHEN** an operation is added to the broker's handler without a lever
- **THEN** the lever test SHALL fail

### Requirement: The operator sees root shrink
`c3po harness root usage [--json]` SHALL print, for each ISO week with a root run, the number of interventionist runs and of jfdi runs started that week; the jfdi runs that are unexplained; and, for each guard whose refusal an intervention cited, how many interventions cited it, marking two or more as a repeat. Every number SHALL be derived and SHALL NOT be stored. It SHALL refuse inside a Session.

#### Scenario: Two weeks of root
- **GIVEN** week 49 had one interventionist and two jfdi runs, one explained, and week 50 had one jfdi run
- **WHEN** the operator runs `c3po harness root usage`
- **THEN** it SHALL show week 49 with 1 interventionist and 2 jfdi, and week 50 with 0 and 1
- **AND** it SHALL list the two unexplained jfdi runs

#### Scenario: A repeat intervention
- **GIVEN** two interventions cited refusals by the guard `git`
- **WHEN** the operator runs `c3po harness root usage`
- **THEN** `git` SHALL show 2 interventions and be marked a repeat

### Requirement: A root agent is told what root is
Every root run, from `c3po harness root start` or from a released request, SHALL start with a prompt saying that root is the operator's own agent in the root session, outside the harness sandbox and started only by the operator, that other root peers may be running in the other root panes, and that nothing reaches it with `c3po harness send`.

#### Scenario: The operator starts root
- **WHEN** the operator runs `c3po harness root start` in a root pane
- **THEN** the root agent's first prompt SHALL say what root is, that other root peers may exist, and that `c3po harness send` does not reach it

### Requirement: Root takes no question
No command SHALL send a message, a question, or an ask to a root peer or carry an answer from root into a peer's inbox. An ask to a root peer SHALL be refused, and no ask link SHALL have a root peer on either end. A peer's ask is answered by that pane's own confined agent and SHALL NOT be a route to root. When the operator wants root to do something, the agent SHALL file `c3po harness jfdi`, which runs nothing until the operator's key releases it, and when the harness refuses the agent, it SHALL file `c3po harness intervene`.

#### Scenario: An agent wants to ask root
- **GIVEN** an agent with a question for root
- **WHEN** it looks for a route
- **THEN** the only route SHALL be a jfdi request the operator releases

#### Scenario: An ask sent to root
- **WHEN** an agent runs `c3po harness send root 1 ask`
- **THEN** the send SHALL be refused and nothing SHALL reach root

