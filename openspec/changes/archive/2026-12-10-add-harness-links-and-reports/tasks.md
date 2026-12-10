## 1. Store

- [x] 1.1 Migration 17: `harness_link`, `harness_message`, `harness_receipt`, the one-unrevoked-link index, and the triggers (no root peer, message never changes, link only revoked)

## 2. Commands

- [x] 2.1 `c3po harness link grant|revoke|list`, outside every Session
- [x] 2.2 `c3po harness send ... report`: address through tesseract, link, recipient Session, body; a refusal is a refused message Step
- [x] 2.3 The one-line notice through tesseract; `c3po harness inbox` and `c3po harness read <id>`

## 3. Check

- [x] 3.1 Tests: a send without a link is refused, with a link it waits in the inbox and the pane gets a line without the body; revoke stops sends; root and no-Session recipients are refused; over-long body refused (`env -u SQLX_ENGINE GOWORK=off go test ./harness/ ./internal/sqlxdb/`)
- [x] 3.2 `openspec validate add-harness-links-and-reports --strict --no-interactive`
