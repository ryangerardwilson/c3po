## ADDED Requirements

### Requirement: A bare agent name is the launcher
`c3po claude`, `c3po codex`, and `c3po grok` SHALL remain the only way an agent starts, and the bare names `claude`, `codex`, and `grok` SHALL be that way. The install SHALL write Omarchy's account dispatchers (`~/.local/state/omarchy/agent-accounts/bin/claude`, `codex`, `grok`, for each installed agent) so each sets `CLAUDE_CONFIG_DIR`, `CODEX_HOME`, or `GROK_HOME` and its `OMARCHY_AGENT_<AGENT>_HOME` pin from `omarchy-agent-account-home` when the variable is unset, as Omarchy's dispatcher does, and then runs `c3po <agent>` with its arguments unchanged. When the variable is unset as c3po starts, c3po SHALL set it the same way before it looks up the agent's program. The program SHALL be the first on PATH that is not a c3po shim, an account wrapper, or in that dispatcher directory. An account home other than the default SHALL be the agent's writable state inside a sandbox, with the settings files the default state locks locked there too.

#### Scenario: A bare name selects its account and reaches c3po
- **GIVEN** the dispatchers c3po wrote lead PATH and `omarchy-agent-account-home claude` prints `/accounts/claude`
- **WHEN** the operator types `claude --resume a`
- **THEN** `c3po claude --resume a` SHALL run with `CLAUDE_CONFIG_DIR=/accounts/claude`

#### Scenario: The account is set before the program is chosen
- **GIVEN** `CLAUDE_CONFIG_DIR` is unset and a `claude` sits in the dispatcher directory ahead of the real one
- **WHEN** `c3po claude` starts the agent
- **THEN** the real `claude` SHALL run with `CLAUDE_CONFIG_DIR` set from `omarchy-agent-account-home`

### Requirement: A start outside root is a managed, confined Session
c3po SHALL ask tesseract, which reads tmux, which session the pane named by `TMUX_PANE` is in, and SHALL NOT take a session name from the environment, a pane title, or anything an agent can set. Outside the root session the agent SHALL run confined in its own Session. In a managed work session it SHALL launch as `c3po claude` did, bound to the pane's peer. In a tmux session that is not managed, c3po SHALL first run `tesseract manage session <name>`; a name tesseract refuses SHALL stop the start with a refusal that names the session, and nothing SHALL be renamed. Outside tmux, tesseract SHALL make a detached managed work session for the repository and c3po SHALL run `c3po <agent>` with the same arguments there, with PATH and the account variables; when stdout is a terminal the process SHALL become that session's tmux client, and otherwise the session SHALL stay detached. Inside a confined Session, after the root check, a bare name SHALL ask the broker for a child, which stays confined. No live session SHALL be killed or rearranged except the one a start makes or the unmanaged one it runs in.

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
- **THEN** a managed work session named from the repository SHALL run `c3po claude` confined
- **AND** the terminal SHALL become that session's client

#### Scenario: A child of a confined Session
- **GIVEN** an agent confined in a Session whose environment names a tmux pane
- **WHEN** it runs `claude`
- **THEN** the broker SHALL open a confined child Session

### Requirement: The harness asks this repository's tesseract
Every tesseract question c3po asks, the placement ones included, SHALL go to the first `tesseract` on PATH, past the c3po shims, account wrappers, and dispatcher directory, whose `tesseract version` prints a plain version. The OCR program of the same name SHALL NOT be called for anything but that probe.

#### Scenario: The OCR program comes first on PATH
- **GIVEN** the OCR `tesseract` precedes this repository's on PATH
- **WHEN** c3po asks where a pane is
- **THEN** only this repository's tesseract SHALL get `resolve session`
