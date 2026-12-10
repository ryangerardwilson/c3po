## 1. Store

- [x] 1.1 Migration 20 `harness-root`: the three tables, the status moves, the mode/kind match, root peers only, a request runs once

## 2. Requests

- [x] 2.1 `c3po harness jfdi <what>` through the broker; the pane is marked through tesseract
- [x] 2.2 `root pending|release|decline|runs|unexplained|explain|start`, outside every Session

## 3. Runs

- [x] 3.1 Release asks tesseract for a free root pane and starts `root run` there
- [x] 3.2 `root run`: once, unconfined for jfdi; versions, repos, root writes, summary notice
- [x] 3.3 Reconcile accepts a file a root run wrote

## 4. Check

- [x] 4.1 Tests: an agent's jfdi files a request and starts nothing; release and run refuse inside a Session; release starts a run in a root pane; the run records repos, writes, and versions and notifies; a root write is not a bypass; explain clears unexplained (`env -u SQLX_ENGINE GOWORK=off go test ./harness/ ./internal/sqlxdb/`)
- [x] 4.2 `openspec validate add-harness-root-and-jfdi --strict --no-interactive`
