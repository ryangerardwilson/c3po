## MODIFIED Requirements

### Requirement: The launcher gives every harnessed agent the harness prompt
The launcher SHALL start every harnessed agent, top-level, child, and task, with a prompt stating that its own agent-messaging tool reaches only its own subagents; that other agents are peers reached with `c3po harness send <session> <position> report|task|ask`; that a report waits in the inbox and nothing comes back; that a task is not answered by the pane it names, because a headless child does the work and a report comes back when it exits, and `c3po harness tasks` shows how it is doing; that an ask is how an agent gets that pane's own answer, answered with `c3po harness reply <id>`; that root cannot be messaged and takes no question, so an ask to root is refused and when the operator wants root to act they say jfdi and the agent files it; that `c3po harness jfdi` is for when the operator says jfdi and `c3po harness intervene` is for when the harness refuses the agent; and that after a task is committed, `c3po harness land --session <id>` moves the repo's checkout to that branch when the checkout is clean and can fast-forward, that when the checkout cannot fast-forward, land moves the branch the task was cut from and leaves the checkout on its own branch, and that when it refuses the agent tells the operator and does not try to lock `.git` itself; that after that checkout is clean and `HEAD` is `origin/main`, `c3po harness install [--session <id>]` has the broker run the checkout's `install.sh` outside the sandbox; and that credentials are read with `c3po pass <vault> <item>` or `c3po pass load <vault>`, which the broker runs, and that the agent does not read the service-account token file. The prompt SHALL be passed through the profile's prompt arguments ahead of the operator's arguments: Claude `--append-system-prompt`, Codex `-c developer_instructions=`, and Grok `--rules` by default, or `prompt_args` under `[agents.<name>]`. An agent whose configured binary is another program SHALL get the prompt only through `prompt_args`.

#### Scenario: Claude gets the prompt
- **WHEN** the operator runs `c3po claude --model x`
- **THEN** claude SHALL run with `--append-system-prompt <prompt> --model x`

#### Scenario: The prompt says root takes no message
- **WHEN** any harnessed agent starts
- **THEN** its prompt SHALL say that root cannot be messaged and that the operator says jfdi for root to act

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
