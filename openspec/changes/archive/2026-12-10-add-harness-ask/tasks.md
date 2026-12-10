## 1. Store

- [x] 1.1 Migration 22 rebuilds `harness_link` and `harness_message` with `ask`, keeping every row and id and remaking the index and triggers
- [x] 1.2 Migration test: rows, receipts, assignments, and replies survive twice over; an ask link and an ask are accepted; root, other kinds, and changes are still refused

## 2. Ask and reply

- [x] 2.1 `link grant ... ask`; `send ... ask` needs an ask link and is refused at a root peer and from a task's Session
- [x] 2.2 `Desk.Ask` runs `tesseract ask peer`; a failure falls back to the border notice
- [x] 2.3 `reply <ask-id>` answers once from the asked peer's own Session, as a report in reply to the ask
- [x] 2.4 `read` of an ask names the reply command; `links` lists ask links
- [x] 2.5 The agent prompt, `c3po harness help`, and the README describe report, task, and ask, and root behind jfdi and intervene

## 3. Check

- [x] 3.1 Tests: an ask is typed as one body-free line, read, answered once, and the answer reaches the asker's inbox; an ask to root is refused; a task child cannot ask (`env -u SQLX_ENGINE GOWORK=off go test ./harness/ ./internal/sqlxdb/`)
- [x] 3.2 `openspec validate add-harness-ask --strict`
