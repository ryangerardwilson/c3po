## Why

A running Session keeps the harness it started with. After the operator installs a harness fix, the agents already running still run the old one, and nothing says which. The operator needs each Session's harness version and a list of the Sessions that predate the installed binary, so they can restart them by hand.

## What Changes

- `harness_session` gains `harness_version`: the c3po version, with its commit, that opened (or resumed) the Session.
- A Session is stale when it is open and its `harness_version` is not the running c3po's. `c3po harness stale [--json]` lists stale Sessions with their peers; `c3po harness peer status` gains `harness_version` and `stale`.
- Nothing restarts a Session; the operator does.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `harness-peers`: the harness version and the stale read.

## Impact

- Code: `harness/store.go`, `harness/peer.go`, `harness/command.go`, `internal/sqlxdb/migrate.go`.
- Data: migration 19 `harness-session-version` rebuilds `harness_session` with `harness_version` (empty for existing rows), keeping migration 16's index and triggers. Rollback: the previous binary ignores the column.
- Migration: part of the minor bump to 1.1.0.
