## ADDED Requirements

### Requirement: A link is the operator's permission to message
c3po SHALL keep each link in `harness_link` with the sending peer, the receiving peer, what it allows (`report` or `task`), when it was granted, and when it was revoked. Only the operator SHALL grant or revoke a link, with `c3po harness link grant <from-peer> <to-peer> report|task` and `c3po harness link revoke <id>`, outside every Session. A link SHALL stand until revoked. At most one unrevoked link SHALL exist per sender, recipient, and kind. No link SHALL have a root peer on either end.

#### Scenario: An agent cannot grant a link
- **GIVEN** a process inside a Session
- **WHEN** it runs `c3po harness link grant p1 p2 report`
- **THEN** the command SHALL exit non-zero and record nothing

#### Scenario: A root peer cannot be linked
- **WHEN** the operator grants a link to a root peer
- **THEN** the grant SHALL be refused

### Requirement: A report waits in the inbox
`c3po harness send <session> <position> report [--reply-to <id>] [--body <text>]` SHALL ask the broker, which SHALL resolve the address to a peer through tesseract, SHALL check for an unrevoked link from the sending peer to that peer that allows reports, and SHALL record the message, its body SHA-256, the address as typed, and the send as an executed `message` Step whose lever is verified. With no such link, a root or closed recipient, a recipient with no open harness Session, an empty body, or a body over 32768 bytes, the send SHALL be a refused `message` Step and nothing SHALL be delivered. A message row SHALL never change. The recipient's pane SHALL get a one-line notice through tesseract that names the message and never holds the body. The recipient's agent SHALL read the report with `c3po harness inbox` and `c3po harness read <id>` when it chooses.

#### Scenario: No link refuses the send
- **GIVEN** no link from abc 3's peer to xyz 1's peer
- **WHEN** abc 3's agent sends xyz 1 a report
- **THEN** the send SHALL be a refused `message` Step with the check `link`
- **AND** no message SHALL be stored

#### Scenario: A report is delivered
- **GIVEN** a report link from abc 3's peer to xyz 1's peer and xyz 1 runs a Session
- **WHEN** abc 3's agent sends xyz 1 a report
- **THEN** the message SHALL be stored with its body hash
- **AND** xyz 1's pane SHALL get one line naming the report and not its body
- **AND** `c3po harness read <id>` in xyz 1's Session SHALL print the body and mark it read

#### Scenario: A shell pane is refused
- **GIVEN** a link to a peer whose pane runs no harness Session
- **WHEN** a report is sent to it
- **THEN** the send SHALL be refused and not queued

#### Scenario: A revoked link stops sends
- **GIVEN** the operator revoked the link
- **WHEN** the agent sends again
- **THEN** the send SHALL be refused
