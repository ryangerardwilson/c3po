## 1. Status

- [x] 1.1 `tasks` broker operation, verified lever, listing the tasks the Session's peer sent with their derived state
- [x] 1.2 `tasks <id>` prints the child, branch, state, report, and the tail of the runner's log
- [x] 1.3 The runner tees the child's output into its log
- [x] 1.4 `c3po harness help` and the README describe it

## 2. Check

- [x] 2.1 Tests: a task shows waiting, then running with its log, then failed with its report; the recipient sees none of the sender's tasks (`env -u SQLX_ENGINE GOWORK=off go test ./harness/`)
- [x] 2.2 `openspec validate add-harness-tasks-status --strict`
