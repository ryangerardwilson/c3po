## ADDED Requirements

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

## MODIFIED Requirements

### Requirement: A root agent is told what root is
Every root run, from `c3po harness root start` or from a released request, and every agent the operator starts in the root session, SHALL start with a prompt saying that root is the operator's own agent in the root session, outside the harness sandbox and started only by the operator (by typing `claude`, `codex`, or `grok` in a root pane, with `c3po harness root start`, or by releasing a request), that other root peers may be running in the other root panes, and that nothing reaches it with `c3po harness send`.

#### Scenario: The operator starts root
- **WHEN** the operator runs `c3po harness root start` in a root pane
- **THEN** the root agent's first prompt SHALL say what root is, that other root peers may exist, and that `c3po harness send` does not reach it
