## ADDED Requirements

### Requirement: Agents start each other as confined children

Inside a confined Session, `claude`, `codex`, or `grok` with a prompt or any argument list that is not a read-only agent command SHALL open a confined child Session of that agent, whichever agent the parent runs. The prompt SHALL say so, SHALL say that `--help`, `version`, and `grok export` start no session, SHALL name `c3po pass map`, and SHALL say that `docker`, `podman`, and `supabase` are the operator's CLIs that the broker runs and that the agent does not read the docker socket.

#### Scenario: Claude starts Grok and Grok starts Claude

- **WHEN** a Claude Session runs `grok <prompt>` and a Grok Session runs `claude <prompt>`
- **THEN** each SHALL open a confined child Session of the named agent

### Requirement: c3po fork forks a peer's agent into this pane

`c3po fork <session> <position>` SHALL start, in this process and so in this pane, the agent of the open Session of the peer at that address, continuing that agent's conversation under a new id and in a new worktree. It SHALL refuse, starting nothing, when `C3PO_SESSION` is set, with one line saying it runs from a shell pane outside every Session; outside tmux; with a missing or extra word, a position that is not a positive number, or the session `root`; when `tesseract resolve peer` refuses the address; and when the peer has no open claude, codex, or grok Session or c3po finds no conversation of it. It SHALL read the peer with `tesseract resolve peer` and its agent and Session from the same rows `c3po harness peer status` prints. The argv SHALL be `--resume <id> --fork-session` for claude and grok and `fork <id>` for codex, after the agent's own index names the id. For Claude it SHALL copy the source transcript into the new worktree's project directory first. The start SHALL be a normal harness start from the source repo: confined unless this pane is in the root session. It SHALL NOT create a tmux session, split or kill a pane, or adopt the source worktree: a Grok resume with `--fork-session` SHALL open a new worktree.

#### Scenario: An address with no agent is refused

- **GIVEN** a peer with no open Session
- **WHEN** the operator runs `c3po fork abc 1`
- **THEN** it SHALL exit 1 and start nothing

#### Scenario: A Grok fork does not take the source worktree

- **GIVEN** a peer whose open Grok Session holds worktree W
- **WHEN** the operator forks it
- **THEN** the argv SHALL be `--resume <id> --fork-session`
- **AND** the new Session SHALL NOT adopt W

#### Scenario: Inside a Session

- **WHEN** `c3po fork abc 1` runs with `C3PO_SESSION` set
- **THEN** it SHALL print one line and exit 1
