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
The launcher SHALL ask tesseract which peer its pane is with `tesseract resolve pane <pane>`, and SHALL record that id as the Session's `peer_id`. A top-level Session with no `peer_id` SHALL ask again whenever it sends, reads its inbox, answers an ask, or runs `tasks`, `whoami`, or `links`, before anything is refused, and SHALL record the peer tesseract names then under the same rules. A Session whose `peer_id` the store already holds SHALL adopt it and SHALL NOT ask tesseract again. A child Session SHALL have no `peer_id`. A confined Session SHALL NOT name a root peer; only the Session of an agent the operator starts in the root session SHALL name one. A peer SHALL have at most one open top-level Session: when the earlier Session's broker does not answer, the launcher or the broker SHALL close it as abandoned and go on; when it answers, a confined launch SHALL be refused and a later binding SHALL leave the Session without a peer and say why, while a root-session start SHALL become a child of the earlier Session. The Session that asks SHALL never count as the other open Session of its own peer. When tesseract names no peer, the Session SHALL have none. c3po SHALL NOT read tmux layout except through a tesseract command.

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

#### Scenario: A Session does not collide with itself
- **GIVEN** Session `a3116d58776ba42f` is the open Session of peer `f714a61d920cc791`, its broker answers, and the broker's copy of the Session has lost its peer
- **WHEN** its agent runs `c3po harness inbox`
- **THEN** the Session SHALL adopt `f714a61d920cc791` from the store and list its inbox
- **AND** it SHALL NOT be refused with `peer f714a61d920cc791 already runs session a3116d58776ba42f`

### Requirement: The peer migration keeps every Session
Migration 16 SHALL rebuild `harness_session` with `peer_id`, copying every row with its id, and SHALL be safe to apply twice.

#### Scenario: Rows survive
- **GIVEN** a store at version 15 with Sessions, Steps, and Files
- **WHEN** migration 16 runs, and then its sql runs again
- **THEN** every Session SHALL keep its id and columns, with `peer_id` NULL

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
A Session that is an assignment's child, or descends from one, SHALL be refused a task or an ask send with the check `task_child`, and MAY send reports.

#### Scenario: A child asks for another task
- **GIVEN** a task child under xyz 1
- **WHEN** it sends a task
- **THEN** the send SHALL be refused

#### Scenario: A child sends an ask
- **GIVEN** a task child under xyz 1 and an ask link from xyz 1 to abc 3
- **WHEN** the child sends abc 3 an ask
- **THEN** the send SHALL be refused with the check `task_child`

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

### Requirement: The store is the one source of a Session's peer
Every broker operation that needs a Session's peer, `send`, `inbox`, `read`, `reply`, `tasks`, `whoami`, and `links`, SHALL read it from `harness_session` in c3po's store. The broker's in-memory copy of a Session SHALL follow the store and SHALL NOT decide on its own who a Session is.

#### Scenario: The broker's copy disagrees
- **GIVEN** the store records peer `p1` for Session `s1` and the broker's copy of `s1` names no peer
- **WHEN** a report to `p1` is sent and `s1`'s agent runs `c3po harness inbox`
- **THEN** the inbox SHALL list the report
- **AND** `c3po harness whoami` SHALL print `session s1, peer p1 at` its address

### Requirement: A Grok task child starts in a trusted folder
When the recipient's agent is Grok, the broker SHALL record the task child's worktree in Grok's folder-trust store before it starts the runner, as the launcher, `spawn`, and `task --repo` do. When the trust cannot be recorded, the broker SHALL end the child, SHALL store no message, and the send SHALL fail.

#### Scenario: The child's folder is trusted first
- **GIVEN** xyz 1 runs Grok and a task link from abc 3 to xyz 1
- **WHEN** abc 3's agent sends xyz 1 a task
- **THEN** `~/.grok/trusted_folders.toml` SHALL hold the child's worktree when the runner starts

### Requirement: A sender sees how its tasks are doing
`c3po harness tasks [<task-id>]` inside a Session SHALL ask the broker, which SHALL list each task the Session's peer sent with its address, its state, and its child. The state SHALL be `waiting for its runner`, `running`, the first line of the child's report less `task <id>`, such as `finished: exit 0` or `failed: <why>`, or `ended with no report`. With an id the broker SHALL print the child, its branch, the state, the report to read, and the tail of the runner's log. The runner SHALL write the child's output to that log while the child runs. The state SHALL be derived and SHALL NOT be stored. A peer SHALL see only the tasks it sent. `tasks` SHALL be a broker operation whose lever is verified.

#### Scenario: A running task
- **GIVEN** abc 3 sent xyz 1 task 5 and its runner has started and logged `halfway there`
- **WHEN** abc 3's agent runs `c3po harness tasks 5`
- **THEN** it SHALL print `state: running` and `halfway there`

#### Scenario: Another peer's task
- **WHEN** xyz 1's agent runs `c3po harness tasks 5`
- **THEN** it SHALL be refused as a task this peer did not send

### Requirement: A task that did no work reports its failure
When the broker cannot start a task's runner, it SHALL end the child and SHALL send the sending peer a report in reply to the task whose first line is `task <id> failed:` and the cause. When a child exits with no executed Step other than its closing checks, and exits non-zero or prints no summary, the reply SHALL be such a failure report with the tail of the child's output, the sender's pane SHALL get a line saying the task failed, and the recipient's pane SHALL get a line saying there is nothing to merge.

#### Scenario: The runner cannot start
- **GIVEN** a task link from abc 3 to xyz 1
- **WHEN** abc 3's agent sends xyz 1 a task and the runner does not start
- **THEN** the send SHALL exit non-zero
- **AND** abc 3's inbox SHALL hold a report `task <id> failed: the broker could not start child` its id
- **AND** the child SHALL be ended

#### Scenario: The child does nothing
- **WHEN** a task's child exits 3 with no executed Step
- **THEN** the sender's report SHALL start `task <id> failed: child <child> exited 3 without doing work`

### Requirement: The broker reaps the task runner
The broker SHALL wait for every task runner it starts, in the background, so that a runner that exits leaves no zombie. The send SHALL NOT wait for the runner or the child.

#### Scenario: The runner exits
- **GIVEN** the broker started a task's runner
- **WHEN** the runner exits
- **THEN** no process SHALL remain for it
- **AND** the send SHALL have returned when the runner started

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

