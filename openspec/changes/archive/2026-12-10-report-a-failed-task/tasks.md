## 1. Failure report

- [x] 1.1 A runner that does not start ends the child and sends the failure report
- [x] 1.2 `didWork` counts the child's executed Steps other than its closing checks; a child with none that exits non-zero or prints nothing sends the failure report
- [x] 1.3 The sender's and the recipient's panes are told the task failed

## 2. Check

- [x] 2.1 Tests: a runner that cannot start, and a child that exits 3 without work, each leave `task <id> failed` in the sender's inbox, and `tasks` shows it failed (`env -u SQLX_ENGINE GOWORK=off go test ./harness/`)
- [x] 2.2 `openspec validate report-a-failed-task --strict`
