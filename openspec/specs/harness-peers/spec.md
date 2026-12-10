# harness-peers Specification

## Purpose
TBD - created by archiving change add-harness-peers. Update Purpose after archive.
## Requirements
### Requirement: A peer is a stable id owned by c3po
c3po SHALL keep each peer in `harness_peer` with an id that carries no meaning, a kind of `harnessed` or `root`, when it was opened, and when it was closed. `c3po harness peer open [--root]` SHALL record a peer and print its id. `c3po harness peer close <id>` SHALL set closed_at. `c3po harness peer list` SHALL print each peer. `peer open` and `peer close` SHALL refuse inside a Session.

#### Scenario: Tesseract opens a peer
- **WHEN** tesseract runs `c3po harness peer open`
- **THEN** c3po SHALL print a new id
- **AND** `harness_peer` SHALL hold it with kind `harnessed`

#### Scenario: An agent cannot open a peer
- **GIVEN** a process inside a harness Session
- **WHEN** it runs `c3po harness peer open`
- **THEN** the command SHALL exit non-zero and record nothing

### Requirement: A top-level Session records its peer
The launcher SHALL ask tesseract which peer its pane is with `tesseract resolve pane <pane>`, and SHALL record that id as the Session's `peer_id`. A top-level Session with no `peer_id` SHALL ask again whenever it sends, reads its inbox, or runs `whoami` or `links`, before anything is refused, and SHALL record the peer tesseract names then under the same rules. A child Session SHALL have no `peer_id`, and no Session SHALL name a root peer. A peer SHALL have at most one open top-level Session: when the earlier Session's broker does not answer, the launcher or the broker SHALL close it as abandoned and go on; when it answers, the launch SHALL be refused and a later binding SHALL leave the Session without a peer and say why. When tesseract names no peer, the Session SHALL have none. c3po SHALL NOT read tmux layout except through a tesseract command.

#### Scenario: A launch in a managed pane
- **GIVEN** tesseract resolves the launching pane to peer `p1`
- **WHEN** the operator runs `c3po claude` there
- **THEN** the Session SHALL record `peer_id` `p1`

#### Scenario: A second open Session is refused
- **GIVEN** peer `p1` has an open Session whose broker answers
- **WHEN** a second Session for `p1` is opened
- **THEN** it SHALL be refused

#### Scenario: A dead Session gives way
- **GIVEN** peer `p1` has an open Session whose broker socket does not answer
- **WHEN** the operator launches an agent in `p1`'s pane
- **THEN** the earlier Session SHALL be ended and its Task marked abandoned
- **AND** the new Session SHALL record `p1`

#### Scenario: A session managed after launch binds on send
- **GIVEN** an agent started in pane `%9` of an unmanaged session, so its Session has no peer
- **AND** the operator then runs `tesseract manage session r2d2`, which stamps `%9` as peer `p9`
- **WHEN** the agent sends along a link from `p9`
- **THEN** the Session SHALL record `peer_id` `p9` and the send SHALL go through without a restart

### Requirement: The peer migration keeps every Session
Migration 16 SHALL rebuild `harness_session` with `peer_id`, copying every row with its id, and SHALL be safe to apply twice.

#### Scenario: Rows survive
- **GIVEN** a store at version 15 with Sessions, Steps, and Files
- **WHEN** migration 16 runs, and then its sql runs again
- **THEN** every Session SHALL keep its id and columns, with `peer_id` NULL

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

### Requirement: A task runs in a child Session under the recipient
`c3po harness send <session> <position> task` SHALL need an unrevoked link that allows tasks. The broker SHALL record the message and the send as a `message` Step whose lever is reversible, SHALL open a child Session whose parent is the recipient's open Session, branched from that Session's worktree, with no pane and no peer, and SHALL record the assignment as a `spawn` Step on the recipient's Session. The child SHALL count against the recipient Session's depth, fan-out, and budget; over a limit the send SHALL be refused. The child SHALL run the recipient's own agent with the message as its prompt. The recipient's pane SHALL get one line and its conversation SHALL be untouched. A task message SHALL have at most one assignment and a report none.

#### Scenario: A task does not enter the recipient's conversation
- **GIVEN** a task link from abc 3 to xyz 1 and xyz 1 runs a Session
- **WHEN** abc 3's agent sends xyz 1 a task
- **THEN** a child Session SHALL be opened under xyz 1's Session and run the task
- **AND** xyz 1's pane SHALL get only one-line notices

#### Scenario: A report link does not carry a task
- **GIVEN** only a report link from abc 3 to xyz 1
- **WHEN** abc 3's agent sends xyz 1 a task
- **THEN** the send SHALL be refused with the check `link`

### Requirement: A finished task replies to the sender
When the child closes, the broker SHALL reconcile it, SHALL run the closing checks, and SHALL send the sending peer a report in reply to the task holding the checks and the child's summary. The recipient SHALL merge the child's branch through the broker with `c3po harness merge <child>` when it wants the work; until then the work SHALL stay on the child's branch.

#### Scenario: The reply waits in the sender's inbox
- **WHEN** the task's child finishes
- **THEN** the sender's inbox SHALL hold a report in reply to the task with the child's summary
- **AND** after `c3po harness merge <child>` in xyz 1's Session the child's files SHALL be in xyz 1's worktree

### Requirement: A task child sends no task
A Session that is an assignment's child, or descends from one, SHALL be refused a task send with the check `task_child`, and MAY send reports.

#### Scenario: A child asks for another task
- **GIVEN** a task child under xyz 1
- **WHEN** it sends a task
- **THEN** the send SHALL be refused

### Requirement: c3po answers for every open peer
`c3po harness peer status [--json]` SHALL print, for each open peer, its id, its kind, its open Session and agent when it has one, the number of messages to it that are unread, and the number of its running assignments. The counts SHALL be derived from the messages, receipts, assignments, and Sessions and SHALL NOT be stored. It SHALL refuse inside a Session.

#### Scenario: Counts follow the inbox and the task
- **GIVEN** peer p2 received one unread report and one task whose child is running
- **WHEN** tesseract runs `c3po harness peer status --json`
- **THEN** p2's row SHALL show `unread` 2 and `assignments` 1
- **AND** after p2 reads both and the child closes, they SHALL be 0

### Requirement: Each Session records its harness version
A Session SHALL record the c3po version, with its build commit, that opened or resumed it. A running Session SHALL keep the harness it started with. An open Session whose version is not the running c3po's SHALL be stale; stale SHALL be derived and not stored. `c3po harness stale [--json]` SHALL list stale Sessions with their peers, and `c3po harness peer status` SHALL show each peer's Session version and whether it is stale. Nothing SHALL restart a Session; the operator restarts it.

#### Scenario: An older Session is stale
- **GIVEN** an open Session recorded with version `1.0.0+abc`
- **WHEN** c3po `1.1.0` runs `c3po harness stale`
- **THEN** that Session SHALL be listed

#### Scenario: A new Session is current
- **WHEN** a Session is opened by the running c3po
- **THEN** it SHALL record that c3po's version and SHALL NOT be stale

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

### Requirement: An agent lists the addresses it may send to
`c3po harness links` inside a Session SHALL ask the broker, which SHALL print one line per live address that the Session's peer holds an unrevoked link to, with what the links there allow, `report`, `task`, or `report, task`. It SHALL list only what a send from that Session would get through now. It SHALL print no peer id or link id, no link to the Session's own peer, no recipient without an open harness Session, and no task link inside a task's Session. A Session with no peer SHALL be refused with the reason. `links` SHALL be a broker operation whose lever is verified.

#### Scenario: Two kinds to one address
- **GIVEN** report and task links from abc 3's peer to r2d2 1's peer, which runs a Session
- **WHEN** abc 3's agent runs `c3po harness links`
- **THEN** it SHALL print `r2d2 1` with `report, task`
- **AND** it SHALL print no peer id

#### Scenario: A link an agent cannot use is not listed
- **GIVEN** a report link from abc 3's peer to a pane that runs no harness Session
- **WHEN** abc 3's agent runs `c3po harness links`
- **THEN** that address SHALL NOT be listed

### Requirement: A refusal names what is missing and who fixes it
Every reason the broker gives for refusing `c3po harness send`, `inbox`, or `read` SHALL name what is missing and who fixes it, the operator with the command to run or the agent with what to change. A send to a session that is not a live managed session SHALL say `session <name> is not managed; the operator runs tesseract manage session <name>`. A send with no link SHALL name the `tesseract grant link` command that grants it. A send from a Session with no peer SHALL say why it has none and the operator command. The refusal SHALL stay the refused `message` Step with its guard and the `c3po: send refused:` line. No other error channel SHALL be added.

#### Scenario: A send to an unmanaged session
- **GIVEN** no managed session named `r2d2`
- **WHEN** an agent sends `r2d2 1` a report
- **THEN** the send SHALL be refused with `session r2d2 is not managed; the operator runs tesseract manage session r2d2`
- **AND** it SHALL be a refused `message` Step with the check `address`

#### Scenario: A send without a link names the grant
- **GIVEN** no link from abc 3's peer to xyz 1's peer
- **WHEN** abc 3's agent sends xyz 1 a report
- **THEN** the refusal SHALL name `tesseract grant link abc 3 xyz 1 report`

### Requirement: The launcher gives every harnessed agent the harness prompt
The launcher SHALL start every harnessed agent, top-level, child, and task, with a prompt stating that its own agent-messaging tool reaches only its own subagents, that other agents are peers reached with `c3po harness send <session> <position> report|task`, that root cannot be messaged and takes no question, so when the operator wants root to act they say jfdi and the agent files it, and that `c3po harness jfdi` is for when the operator says jfdi and `c3po harness intervene` is for when the harness refuses the agent. The prompt SHALL be passed through the profile's prompt arguments ahead of the operator's arguments: Claude `--append-system-prompt`, Codex `-c developer_instructions=`, and Grok `--rules` by default, or `prompt_args` under `[agents.<name>]`. An agent whose configured binary is another program SHALL get the prompt only through `prompt_args`.

#### Scenario: Claude gets the prompt
- **WHEN** the operator runs `c3po claude --model x`
- **THEN** claude SHALL run with `--append-system-prompt <prompt> --model x`

#### Scenario: The prompt says root takes no message
- **WHEN** any harnessed agent starts
- **THEN** its prompt SHALL say that root cannot be messaged and that the operator says jfdi for root to act

