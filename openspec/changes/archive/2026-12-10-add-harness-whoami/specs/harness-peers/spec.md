## ADDED Requirements

### Requirement: An agent asks who it is
`c3po harness whoami` inside a Session SHALL ask the broker, which SHALL print one line: `session <id>, peer <peer> at <address>` when the Session runs as a peer, with the address tesseract locates now, `session <id>, acting for peer <peer> at <address>` for a child or task Session that acts for an ancestor's peer, or `session <id>, no peer: <why>`, where why names what is missing and who fixes it. The launcher SHALL print the same line to stderr when the Session starts. `whoami` SHALL be a broker operation whose lever is verified.

#### Scenario: A peer asks
- **GIVEN** a Session running as peer `p1`, which tesseract places at `r2d2 1`
- **WHEN** its agent runs `c3po harness whoami`
- **THEN** it SHALL print `session <id>, peer p1 at r2d2 1`

#### Scenario: The launcher prints the line
- **WHEN** the operator runs `c3po claude` in a pane of a managed session
- **THEN** stderr SHALL hold the line `c3po harness whoami` prints in that Session

#### Scenario: A Session with no peer
- **GIVEN** a Session started outside tmux
- **WHEN** its agent runs `c3po harness whoami`
- **THEN** it SHALL print `session <id>, no peer:` and a reason that names who fixes it
