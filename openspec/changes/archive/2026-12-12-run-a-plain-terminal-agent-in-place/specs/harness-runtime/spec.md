## MODIFIED Requirements

### Requirement: A start outside root is a managed, confined Session
c3po SHALL ask tesseract, which reads tmux, which session the pane named by `TMUX_PANE` is in, and SHALL NOT take a session name from the environment, a pane title, or anything an agent can set. Outside the root session the agent SHALL run confined in its own Session. In a managed work session it SHALL launch as `c3po claude` did, bound to the pane's peer. In a tmux session that is not managed, c3po SHALL first run `tesseract manage session <name>`; a name tesseract refuses SHALL stop the start with a refusal that names the session, and nothing SHALL be renamed. Outside tmux, for a terminal and a pipe alike, c3po SHALL run the agent confined in its own Session in the current process, with no peer, as `c3po claude` launches it, and SHALL NOT run `tesseract start session` or make any tmux session; the agent's stdin, stdout, and stderr SHALL be the process's own, and the agent SHALL exit when the terminal closes. Inside a confined Session, after the root check, a bare name SHALL ask the broker for a child, which stays confined. No live session SHALL be killed or rearranged except the unmanaged one a start runs in.

#### Scenario: A bare name in a work session
- **GIVEN** pane `%5` is in the unmanaged tmux session `abc`
- **WHEN** the operator types `claude` there
- **THEN** `abc` SHALL be managed and the agent SHALL run confined as the pane's peer

#### Scenario: A session tesseract cannot manage
- **GIVEN** the tmux session `a b` is not managed
- **WHEN** the operator types `claude` in it
- **THEN** the start SHALL fail naming `a b` and no Session SHALL open

#### Scenario: A bare name outside tmux
- **WHEN** the operator types `claude` in a terminal outside tmux, in a repository
- **THEN** the agent SHALL run confined in that terminal, in a Session with no peer
- **AND** no tmux session SHALL be created, and Super+T SHALL NOT gain a session

#### Scenario: A pipe outside tmux
- **GIVEN** `TMUX` is unset and stdout is a pipe
- **WHEN** a program runs `grok` with arguments
- **THEN** the agent SHALL run confined in that process and its stdout SHALL reach the pipe
- **AND** no tmux session SHALL be created

#### Scenario: A child of a confined Session
- **GIVEN** an agent confined in a Session whose environment names a tmux pane
- **WHEN** it runs `claude`
- **THEN** the broker SHALL open a confined child Session
