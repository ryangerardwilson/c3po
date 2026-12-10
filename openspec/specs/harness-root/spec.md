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
Every root run, from `c3po harness root start` or from a released request, and every agent the operator starts in the root session, SHALL start with a prompt saying that root is the operator's own agent in the root session, outside the harness sandbox and started only by the operator (by typing `claude`, `codex`, or `grok` in a root pane, with `c3po harness root start`, or by releasing a request), that other root peers may be running in the other root panes, and that nothing reaches it with `c3po harness send`.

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

### Requirement: An agent started in the root session is recorded and unconfined
When tmux places the starting pane in the session named exactly `root`, and the pane's process is an ancestor of the starting process, a bare `claude`, `codex`, or `grok` SHALL be the operator's own agent. This check SHALL come before the child-spawn branch. c3po SHALL make no other session. It SHALL have tesseract stamp the pane's root peer when the pane has none, SHALL record a Session on that peer, or a child of the root Session already running in that pane acting for the same peer, and SHALL keep that Session's broker listening while the agent runs. The broker SHALL answer `whoami`, `inbox`, `read`, `watch`, `links`, `tasks`, `send`, and `reply`, and SHALL refuse every other operation, because the agent does it itself. The agent SHALL run unconfined, without Landlock, in the directory where it was started, with the operator's environment, including `WAYLAND_DISPLAY`, `DISPLAY`, and the agent's account, without a sandbox broker between it and git, gh, or the clipboard. Its prompt SHALL say that it is the operator's agent in the root session, outside the sandbox, with the operator's privileges, and that the harness guarantees nothing about what it does. It SHALL NOT be a jfdi request and SHALL NOT wait for a release. A bare name that this agent runs in its pane SHALL be the root case again. A pane that tmux places in `root` but whose process is not an ancestor of the starting process SHALL be refused.

#### Scenario: A bare name in the root session
- **GIVEN** pane `%5` of the root session has no peer stamp
- **WHEN** the operator types `claude` there
- **THEN** the pane SHALL be stamped with a root peer and a Session SHALL record it
- **AND** the agent SHALL write the repository directly and see `WAYLAND_DISPLAY`
- **AND** `c3po harness whoami` SHALL name the Session and its peer at `root 1`
- **AND** no root request SHALL be filed

#### Scenario: The root agent starts another agent
- **GIVEN** a root-session agent runs in pane `%5`
- **WHEN** it runs `claude`
- **THEN** a child Session of its Session SHALL record the new agent, unconfined

#### Scenario: A process outside the root pane
- **GIVEN** tmux places `TMUX_PANE` in the root session but this process does not descend from that pane
- **WHEN** `claude` starts
- **THEN** the start SHALL be refused

### Requirement: The filing agent's watch returns on the root agent's summary
`c3po harness watch jfdi <request>` SHALL return 0 when the request is `declined` or `abandoned`, when the run has ended, or when the run's summary file exists and its first line is not blank. A missing or blank summary file SHALL NOT count as a summary. On a summary before the run has ended, the watch SHALL print the request's status line and then `summary: <line>`, and SHALL print `jfdi <request> ended, root run <run>` only once the run has ended. The watch SHALL NOT end the run, resolve the request, or record repositories; those SHALL still happen when the root agent's process exits. A `released` request with no summary SHALL be watched until the deadline.

#### Scenario: A summary while the pane is open
- **GIVEN** a released jfdi whose root agent wrote one line to `$C3PO_ROOT_SUMMARY` and is still running
- **WHEN** the filing agent runs `c3po harness watch jfdi <request>`
- **THEN** it SHALL exit 0 and print `summary: <line>`
- **AND** the request SHALL stay `released` and the run SHALL not be ended

#### Scenario: Released with no summary
- **GIVEN** a released jfdi with no summary file, or a blank one
- **WHEN** the filing agent watches it
- **THEN** the watch SHALL keep looking until the deadline and then exit non-zero saying the request is still `released`

#### Scenario: The run ends
- **WHEN** the root agent's process exits
- **THEN** the watch SHALL print `jfdi <request> ended, root run <run>` with the summary

