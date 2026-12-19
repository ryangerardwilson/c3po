## MODIFIED Requirements

### Requirement: The launcher gives every harnessed agent the harness prompt
The launcher SHALL start every harnessed agent, top-level, child, and task, with a prompt stating that its own agent-messaging tool reaches only its own subagents; that other agents are peers reached with `c3po harness send <session> <position> report|task|ask`; that a report waits in the inbox and nothing comes back; that a task is not answered by the pane it names, because a headless child does the work and a report comes back when it exits, and `c3po harness tasks` shows how it is doing; that an ask is how an agent gets that pane's own answer, answered with `c3po harness reply <id>`; that root cannot be messaged and takes no question, so an ask to root is refused; and that after a task is committed, `c3po harness land --session <id>` moves the repo's checkout to that branch when the checkout is clean and can fast-forward, that when the checkout cannot fast-forward, land moves the branch the task was cut from and leaves the checkout on its own branch, and that when it refuses the agent tells the operator and does not try to lock `.git` itself; that after that checkout is clean and `HEAD` is `origin/main`, `c3po harness install [--session <id>]` has the broker run the checkout's `install.sh` outside the sandbox; and that credentials are read with `c3po pass <vault> <item>` or `c3po pass load <vault>`, which the broker runs, and that the agent does not read the service-account token file. The prompt SHALL be passed through the profile's prompt arguments ahead of the operator's arguments: Claude `--append-system-prompt`, Codex `-c developer_instructions=`, and Grok `--rules` by default, or `prompt_args` under `[agents.<name>]`. An agent whose configured binary is another program SHALL get the prompt only through `prompt_args`. The prompt SHALL NOT tell the agent to file jfdi or intervene.

#### Scenario: Claude gets the prompt
- **WHEN** the operator runs `c3po claude --model x`
- **THEN** claude SHALL run with `--append-system-prompt <prompt> --model x`

#### Scenario: The prompt says root takes no message
- **WHEN** any harnessed agent starts
- **THEN** its prompt SHALL say that root cannot be messaged
- **AND** its prompt SHALL NOT name jfdi or intervene

#### Scenario: The prompt separates a task from an ask
- **WHEN** any harnessed agent starts
- **THEN** its prompt SHALL say that a task is not answered by the pane it names and that an ask is how it gets that pane's own answer

#### Scenario: The prompt names land
- **WHEN** any harnessed agent starts
- **THEN** its prompt SHALL say that `c3po harness land --session <id>` moves the repo's checkout to a committed task's branch when the checkout is clean and can fast-forward
- **AND** that when the checkout cannot fast-forward, land moves the branch the task was cut from and leaves the checkout on its own branch
- **AND** that on a refusal the agent tells the operator and does not try to lock `.git` itself

#### Scenario: The prompt names install
- **WHEN** any harnessed agent starts
- **THEN** its prompt SHALL say that `c3po harness install [--session <id>]` has the broker run the `[[task]]` checkout's `install.sh` when that checkout is clean and `HEAD` is `origin/main`

#### Scenario: The prompt names pass
- **WHEN** any harnessed agent starts
- **THEN** its prompt SHALL say that credentials are read with `c3po pass <vault> <item>` or `c3po pass load <vault>` and that the broker runs that
- **AND** that the agent does not read the service-account token file

### Requirement: An ask is answered by the pane it names
`c3po harness send <session> <position> ask` SHALL need an unrevoked link that allows asks. The broker SHALL record the message with kind `ask` and the send as a `message` Step whose lever is verified, and SHALL ask tesseract with `tesseract ask peer <peer> <line>` to type one line into the recipient's pane as its agent's next prompt once that agent is idle. The line SHALL be `ask <id> from <address>: read it with c3po harness read <id> and answer with c3po harness reply <id>`, and SHALL NOT hold the body. When tesseract cannot type it, the line SHALL be shown on the pane's border instead and the ask SHALL wait in the inbox. An ask to a root peer SHALL be refused with the check `recipient` and a reason that root takes no question. A task SHALL NOT be answered by the pane it names; an ask is how an agent gets that pane's own answer.

#### Scenario: An ask reaches the recipient's conversation
- **GIVEN** an ask link from abc 3 to xyz 1 and xyz 1 runs a Session
- **WHEN** abc 3's agent sends xyz 1 the ask `is the build green?`
- **THEN** tesseract SHALL be asked to type `ask <id> from abc 3: read it with c3po harness read <id> and answer with c3po harness reply <id>` into xyz 1's pane
- **AND** that line SHALL NOT hold `is the build green?`
- **AND** `c3po harness read <id>` in xyz 1's Session SHALL print the body and the reply command

#### Scenario: A report or task link does not carry an ask
- **GIVEN** only report and task links from abc 3 to xyz 1
- **WHEN** abc 3's agent sends xyz 1 an ask
- **THEN** the send SHALL be refused with the check `link` and SHALL name `tesseract grant link abc 3 xyz 1 ask`

#### Scenario: An ask to root
- **WHEN** an agent sends an ask to a root pane
- **THEN** the send SHALL be refused with the check `recipient` and the reason `no ask goes to root: root takes no question`
- **AND** nothing SHALL be typed into the root pane
