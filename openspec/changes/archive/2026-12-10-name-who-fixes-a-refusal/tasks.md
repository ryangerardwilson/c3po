## 1. Reasons

- [x] 1.1 Sender, body, address, recipient, link, reply, task-child, spawn-limit, and task_args refusals name what is missing and who fixes it
- [x] 1.2 `Desk.Panes` counts a managed session's peers from `tesseract list peers --json` to tell an unmanaged session from a position past the row
- [x] 1.3 The refusal stays the refused `message` Step and the `send refused` line

## 2. Check

- [x] 2.1 Tests: an unmanaged session, a position past the row, no link, a sessionless pane, a root peer, and an empty body each give their reason and a refused Step with the right guard (`env -u SQLX_ENGINE GOWORK=off go test ./harness/`)
- [x] 2.2 `openspec validate name-who-fixes-a-refusal --strict`
