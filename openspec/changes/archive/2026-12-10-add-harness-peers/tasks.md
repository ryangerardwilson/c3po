## 1. Store

- [x] 1.1 Migration 16 `harness-peers`: `harness_peer`, `harness_session.peer_id`, the open-Session index, and the trigger, safe to apply twice
- [x] 1.2 Record `peer_id` on insert and on a resume

## 2. Commands

- [x] 2.1 `c3po harness peer open [--root]`, `peer close <id>`, `peer list`, refused inside a Session
- [x] 2.2 `Desk` and the tesseract implementation; the launcher asks `tesseract resolve pane`

## 3. Check

- [x] 3.1 Tests: migration keeps Session rows; a second open Session for a peer is refused; a dead one is closed; a launch records the peer; peer open refused inside a Session (`env -u SQLX_ENGINE GOWORK=off go test ./harness/ ./internal/sqlxdb/`)
- [x] 3.2 `openspec validate add-harness-peers --strict --no-interactive`
