## 1. Sandbox

- [x] 1.1 Confine an interventionist run: harness repos, harness config, agent state, run scratch writable; secrets and sockets hidden

## 2. Resolve

- [x] 2.1 Migration 21: `harness_guard.request_id`
- [x] 2.2 `c3po harness root resolve`: change at the commit, installed commit, checks in a clean checkout, guards, notice
- [x] 2.3 `opLevers` and the lever test

## 3. Check

- [x] 3.1 Tests: an interventionist writes the harness repos and config but not the home or another repo, and cannot read secrets; resolve refuses a missing change, an uninstalled commit, a failing check, and resolves when all hold (`env -u SQLX_ENGINE GOWORK=off go test ./harness/ ./internal/sqlxdb/`)
- [x] 3.2 `openspec validate add-harness-intervention-mode --strict --no-interactive`
