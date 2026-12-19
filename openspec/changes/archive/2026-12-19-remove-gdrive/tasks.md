## 1. Remove

- [x] 1.1 Delete the gdrive package and drop the command from scout, usage, help, and docs
- [x] 1.2 Leave applied migrations in place

## 2. Check

- [x] 2.1 Validate with `openspec validate remove-gdrive --strict`
- [x] 2.2 Run `GOWORK=off go test ./internal/scout ./internal/usage ./screen ./internal/archtest ./notify`
