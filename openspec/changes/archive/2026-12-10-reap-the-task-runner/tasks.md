## 1. Reap

- [x] 1.1 `startReaped` starts the command and waits for it in the background; `startAssignment` uses it instead of `Process.Release`

## 2. Check

- [x] 2.1 Test: a started runner that exits leaves no process behind (`env -u SQLX_ENGINE GOWORK=off go test ./harness/`)
- [x] 2.2 `openspec validate reap-the-task-runner --strict`
