## MODIFIED Requirements

### Requirement: A root agent is told what root is
Every agent the operator starts in the root session SHALL start with a prompt saying that root is the operator's own agent in the root session, outside the harness sandbox and started only by the operator by typing `claude`, `codex`, or `grok` in a root pane, that other root peers may be running in the other root panes, and that nothing reaches it with `c3po harness send`.

#### Scenario: The operator starts root
- **WHEN** the operator types `grok` in a root pane
- **THEN** the root agent's first prompt SHALL say what root is, that other root peers may exist, and that `c3po harness send` does not reach it

### Requirement: Root takes no question
No command SHALL send a message, a question, or an ask to a root peer or carry an answer from root into a peer's inbox. An ask to a root peer SHALL be refused, and no ask link SHALL have a root peer on either end. A peer's ask is answered by that pane's own confined agent and SHALL NOT be a route to root. There SHALL be no jfdi or intervention request.

#### Scenario: An agent wants to ask root
- **GIVEN** an agent with a question for root
- **WHEN** it looks for a route
- **THEN** no harness command SHALL file a request for root

#### Scenario: An ask sent to root
- **WHEN** an agent runs `c3po harness send root 1 ask`
- **THEN** the send SHALL be refused and nothing SHALL reach root

### Requirement: An agent started in the root session is recorded and unconfined
When tmux places the starting pane in the session named exactly `root`, and the pane's process is an ancestor of the starting process, a bare `claude`, `codex`, or `grok` SHALL be the operator's own agent. This check SHALL come before the child-spawn branch. c3po SHALL make no other session. It SHALL have tesseract stamp the pane's root peer when the pane has none, SHALL record a Session on that peer, or a child of the root Session already running in that pane acting for the same peer, and SHALL keep that Session's broker listening while the agent runs. The broker SHALL answer `whoami`, `inbox`, `read`, `watch`, `links`, `tasks`, `send`, and `reply`, and SHALL refuse every other operation, because the agent does it itself. The agent SHALL run unconfined, without Landlock, in the directory where it was started, with the operator's environment, including `WAYLAND_DISPLAY`, `DISPLAY`, and the agent's account, without a sandbox broker between it and git, gh, or the clipboard. Its prompt SHALL say that it is the operator's agent in the root session, outside the sandbox, with the operator's privileges, and that the harness guarantees nothing about what it does. A bare name that this agent runs in its pane SHALL be the root case again. A pane that tmux places in `root` but whose process is not an ancestor of the starting process SHALL be refused.

#### Scenario: A bare name in the root session
- **GIVEN** pane `%5` of the root session has no peer stamp
- **WHEN** the operator types `claude` there
- **THEN** the pane SHALL be stamped with a root peer and a Session SHALL record it
- **AND** the agent SHALL write the repository directly and see `WAYLAND_DISPLAY`
- **AND** `c3po harness whoami` SHALL name the Session and its peer at `root 1`

#### Scenario: The root agent starts another agent
- **GIVEN** a root-session agent runs in pane `%5`
- **WHEN** it runs `claude`
- **THEN** a child Session of its Session SHALL record the new agent, unconfined

#### Scenario: A process outside the root pane
- **GIVEN** tmux places `TMUX_PANE` in the root session but this process does not descend from that pane
- **WHEN** `claude` starts
- **THEN** the start SHALL be refused

## REMOVED Requirements

### Requirement: An agent files a jfdi request and nothing runs
### Requirement: Only the operator releases root
### Requirement: A jfdi run is unconfined and recorded
### Requirement: A jfdi run stays unexplained until noted
### Requirement: A blocked agent files an intervention citing its refusal
### Requirement: An interventionist run is confined in a wide sandbox
### Requirement: An intervention resolves only when checked and installed
### Requirement: The operator sees root shrink
### Requirement: The filing agent's watch returns on the root agent's summary
