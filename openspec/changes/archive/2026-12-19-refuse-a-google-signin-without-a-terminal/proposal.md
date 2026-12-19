## Why

After the runtime database lost its Google tokens, `c3po gmail tidy` and the hourly spam clean waited for a browser sign-in. Looptab and systemd have no terminal, so the top bar showed that job for hours.

## What Changes

- A missing database token SHALL be adopted from the leftover JSON token file when that file exists.
- Gmail and Calendar SHALL refuse a browser sign-in when stdin is not a terminal.
- Version: minor. The refusal is the rule this change introduces.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `gmail`: a background Gmail run fails instead of waiting for a sign-in, and a leftover token file is adopted.

## Impact

- Code: `internal/sqlxdb/token.go`, Gmail and Calendar OAuth flows.
