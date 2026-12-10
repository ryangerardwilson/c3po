## ADDED Requirements

### Requirement: An ask is answered by the pane it names
`c3po harness send <session> <position> ask` SHALL need an unrevoked link that allows asks. The broker SHALL record the message with kind `ask` and the send as a `message` Step whose lever is verified, and SHALL ask tesseract with `tesseract ask peer <peer> <line>` to type one line into the recipient's pane as its agent's next prompt once that agent is idle. The line SHALL be `ask <id> from <address>: read it with c3po harness read <id> and answer with c3po harness reply <id>`, and SHALL NOT hold the body. When tesseract cannot type it, the line SHALL be shown on the pane's border instead and the ask SHALL wait in the inbox. An ask to a root peer SHALL be refused with the check `recipient` and a reason that root takes no question and the operator says jfdi. A task SHALL NOT be answered by the pane it names; an ask is how an agent gets that pane's own answer.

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

### Requirement: The asked peer answers with c3po harness reply
`c3po harness reply <ask-id> [--body <text>]` inside a Session SHALL ask the broker, which SHALL send the body, or stdin without `--body`, to the asking peer as a report in reply to the ask, recorded as a `message` Step whose lever is verified, and SHALL give the asker's pane a one-line notice. Only the asked peer's own top-level Session SHALL answer, once. It SHALL need no link back. A message that is not an ask to the replier's peer, a second answer, or an empty or oversized body SHALL be a refused `message` Step and nothing SHALL be delivered. `reply` SHALL be a broker operation whose lever is verified.

#### Scenario: The answer comes back as a report
- **GIVEN** xyz 1 received ask 4 from abc 3
- **WHEN** xyz 1's agent runs `c3po harness reply 4 --body "green since 10:02"`
- **THEN** abc 3's inbox SHALL hold a report in reply to 4 with that body
- **AND** abc 3's pane SHALL get one line naming the report

#### Scenario: An ask is answered once
- **GIVEN** xyz 1 answered ask 4
- **WHEN** it runs `c3po harness reply 4` again
- **THEN** the reply SHALL be refused with the check `reply`

### Requirement: The ask migration keeps every link and message
Migration 22 SHALL rebuild `harness_link` and `harness_message` so a link may allow `ask` and a message may be an `ask`, copying every row with its id, keeping receipts, assignments, and replies pointing at their messages, remaking the standing-link index and every trigger, and SHALL be safe to apply twice.

#### Scenario: Rows survive
- **GIVEN** a store at version 21 with links, messages, receipts, an assignment, and a reply
- **WHEN** migration 22 runs, and then its sql runs again
- **THEN** every row SHALL keep its id and columns
- **AND** a link to a root peer, a changed message, and a deleted message SHALL still be refused

## MODIFIED Requirements

### Requirement: A link is the operator's permission to message
c3po SHALL keep each link in `harness_link` with the sending peer, the receiving peer, what it allows (`report`, `task`, or `ask`), when it was granted, and when it was revoked. Only the operator SHALL grant or revoke a link, with `c3po harness link grant <from-peer> <to-peer> report|task|ask` and `c3po harness link revoke <id>`, outside every Session. A link SHALL stand until revoked. At most one unrevoked link SHALL exist per sender, recipient, and kind. No link SHALL have a root peer on either end.

#### Scenario: An agent cannot grant a link
- **GIVEN** a process inside a Session
- **WHEN** it runs `c3po harness link grant p1 p2 report`
- **THEN** the command SHALL exit non-zero and record nothing

#### Scenario: A root peer cannot be linked
- **WHEN** the operator grants a link to a root peer
- **THEN** the grant SHALL be refused

#### Scenario: An ask link is its own grant
- **WHEN** the operator runs `c3po harness link grant p1 p2 ask`
- **THEN** a link allowing `ask` SHALL stand beside any report or task link from p1 to p2

### Requirement: A task child sends no task
A Session that is an assignment's child, or descends from one, SHALL be refused a task or an ask send with the check `task_child`, and MAY send reports.

#### Scenario: A child asks for another task
- **GIVEN** a task child under xyz 1
- **WHEN** it sends a task
- **THEN** the send SHALL be refused

#### Scenario: A child sends an ask
- **GIVEN** a task child under xyz 1 and an ask link from xyz 1 to abc 3
- **WHEN** the child sends abc 3 an ask
- **THEN** the send SHALL be refused with the check `task_child`

### Requirement: An agent lists the addresses it may send to
`c3po harness links` inside a Session SHALL ask the broker, which SHALL print one line per live address that the Session's peer holds an unrevoked link to, with what the links there allow, in the order `report`, `task`, `ask`, such as `report, task, ask`. It SHALL list only what a send from that Session would get through now. It SHALL print no peer id or link id, no link to the Session's own peer, no recipient without an open harness Session, and no task or ask link inside a task's Session. A Session with no peer SHALL be refused with the reason. `links` SHALL be a broker operation whose lever is verified.

#### Scenario: Two kinds to one address
- **GIVEN** report and task links from abc 3's peer to r2d2 1's peer, which runs a Session
- **WHEN** abc 3's agent runs `c3po harness links`
- **THEN** it SHALL print `r2d2 1` with `report, task`
- **AND** it SHALL print no peer id

#### Scenario: A link an agent cannot use is not listed
- **GIVEN** a report link from abc 3's peer to a pane that runs no harness Session
- **WHEN** abc 3's agent runs `c3po harness links`
- **THEN** that address SHALL NOT be listed

#### Scenario: Three kinds to one address
- **GIVEN** report, task, and ask links from abc 3's peer to xyz 1's peer, which runs a Session
- **WHEN** abc 3's agent runs `c3po harness links`
- **THEN** it SHALL print `xyz 1` with `report, task, ask`

### Requirement: The launcher gives every harnessed agent the harness prompt
The launcher SHALL start every harnessed agent, top-level, child, and task, with a prompt stating that its own agent-messaging tool reaches only its own subagents; that other agents are peers reached with `c3po harness send <session> <position> report|task|ask`; that a report waits in the inbox and nothing comes back; that a task is not answered by the pane it names, because a headless child does the work and a report comes back when it exits, and `c3po harness tasks` shows how it is doing; that an ask is how an agent gets that pane's own answer, answered with `c3po harness reply <id>`; that root cannot be messaged and takes no question, so an ask to root is refused and when the operator wants root to act they say jfdi and the agent files it; and that `c3po harness jfdi` is for when the operator says jfdi and `c3po harness intervene` is for when the harness refuses the agent. The prompt SHALL be passed through the profile's prompt arguments ahead of the operator's arguments: Claude `--append-system-prompt`, Codex `-c developer_instructions=`, and Grok `--rules` by default, or `prompt_args` under `[agents.<name>]`. An agent whose configured binary is another program SHALL get the prompt only through `prompt_args`.

#### Scenario: Claude gets the prompt
- **WHEN** the operator runs `c3po claude --model x`
- **THEN** claude SHALL run with `--append-system-prompt <prompt> --model x`

#### Scenario: The prompt says root takes no message
- **WHEN** any harnessed agent starts
- **THEN** its prompt SHALL say that root cannot be messaged and that the operator says jfdi for root to act

#### Scenario: The prompt separates a task from an ask
- **WHEN** any harnessed agent starts
- **THEN** its prompt SHALL say that a task is not answered by the pane it names and that an ask is how it gets that pane's own answer
