## 1. Read

- [x] 1.1 `c3po harness peer status [--json]` with kind, Session, agent, unread, and running assignments

## 2. Check

- [x] 2.1 Test: counts follow a report being read and a task child closing (`env -u SQLX_ENGINE GOWORK=off go test ./harness/`)
- [x] 2.2 `openspec validate add-harness-peer-status --strict --no-interactive`
