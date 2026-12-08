## 1. Command

- [x] 1.1 Create a Gmail draft from the send arguments and do not send it
- [x] 1.2 Describe the command in help and record the usage feature `gmail draft`

## 2. Check

- [x] 2.1 Test that a draft is stored, a preview stores nothing, and editor mode exits 2
- [x] 2.2 Run `GOWORK=off go test ./gmail/... ./internal/usage/ -count=1`
- [x] 2.3 Validate this change with `openspec validate gmail-draft --strict --no-interactive` and archive it
