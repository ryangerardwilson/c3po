## 1. Store

- [x] 1.1 Migration 18 `harness-assignments`: message and child unique, the message is a task, the child's parent is the recipient's open Session, never updated

## 2. Send and run

- [x] 2.1 `send ... task`: limits, the child Session under the recipient, the spawn Step on the recipient, the assignment, the notice, the detached run
- [x] 2.2 `c3po harness __assignment <message>`: run the recipient's agent headless, close, reconcile, check, reply, notify
- [x] 2.3 Refuse a task from a task child

## 3. Check

- [x] 3.1 Tests: a task runs in a child, the recipient's Session gets only notices, the sender gets a reply with the summary, the recipient merges the work; a report link does not carry a task; a task child cannot send a task; the recipient's fan-out is counted (`env -u SQLX_ENGINE GOWORK=off go test ./harness/ ./internal/sqlxdb/`)
- [x] 3.2 `openspec validate add-harness-tasks --strict --no-interactive`
