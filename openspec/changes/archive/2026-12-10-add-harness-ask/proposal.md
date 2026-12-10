## Why

The operator sent a task to `r2d2 1` and expected the agent in that pane to answer. A task never does that. A headless child under the recipient does the work and replies only when it exits, and the pane's own agent never sees the question. Agents had no way to get the answer of the agent in a named pane.

## What Changes

- A third kind of message, `ask`, joins `report` and `task`:
  - report: waits in the recipient's inbox; nothing comes back.
  - task: a headless child under the recipient; a report comes back when the child exits.
  - ask: waits in the recipient's inbox, and one line goes into the recipient's own conversation. That agent answers with `c3po harness reply <id>`, and the answer comes back to the asker as a report.
- A link allows `ask` separately from `report` and `task`: `c3po harness link grant <from> <to> ask`, and `tesseract grant link ... ask`.
- `c3po harness send <session> <position> ask` needs an ask link. The broker stores the ask and asks tesseract (`tesseract ask peer <peer> <line>`) to type one line into the pane once its agent is idle: `ask <id> from <address>: read it with c3po harness read <id> and answer with c3po harness reply <id>`. The line never holds the body, which `c3po harness read` prints. When tesseract cannot type it, the line goes on the pane's border and the ask waits in the inbox.
- `c3po harness reply <ask-id> [--body <text>]` in the asked peer's own Session answers once. The answer is a report in reply to the ask, sent to the asking peer without a link back.
- An ask to a root peer is refused; root stays behind jfdi and intervene. A task's Session sends no ask.
- `links` lists ask links. The harnessed-agent prompt says a task is not answered by the pane it names and that an ask is how an agent gets that pane's own answer.
- Migration 22 rebuilds `harness_link` and `harness_message` so their check constraints take `ask`.

## Impact

- `harness/ask.go` (new), `harness/message.go`, `harness/link.go`, `harness/desk.go` (`Desk.Ask`), `harness/broker.go`, `harness/command.go`, `harness/levers.go`, `harness/prompt.go`, `internal/sqlxdb/migrate.go`, README.
- tesseract gains `tesseract ask peer` and `grant link ... ask` (tesseract change `add-peer-ask`, tesseract 0.5.0). With an older tesseract an ask falls back to the border line.
- Specs: `harness-peers` ADDED "An ask is answered by the pane it names", "The asked peer answers with c3po harness reply", and "The ask migration keeps every link and message", and MODIFIED "A link is the operator's permission to message", "A task child sends no task", "An agent lists the addresses it may send to", and "The launcher gives every harnessed agent the harness prompt". `harness-root` MODIFIED "Root takes no question".
- Migration: version 22, safe to apply twice; the previous binary never writes an ask. c3po takes a minor bump: `ask`, `reply`, and `tasks` are new, and existing report and task sends still succeed.
