## 1. Store

- [x] 1.1 Migration 19 rebuilds `harness_session` with `harness_version`, keeping the peer index and triggers
- [x] 1.2 Record `version.String()` on open and on a resume

## 2. Read

- [x] 2.1 `c3po harness stale [--json]`; `peer status` gains `harness_version` and `stale`

## 3. Check

- [x] 3.1 Tests: rows survive and the peer rules still hold after migration 19; a Session from another version is stale (`env -u SQLX_ENGINE GOWORK=off go test ./harness/ ./internal/sqlxdb/`)
- [x] 3.2 `openspec validate record-session-harness-version --strict --no-interactive`
