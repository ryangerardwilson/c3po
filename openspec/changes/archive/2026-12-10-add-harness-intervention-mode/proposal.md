## Why

An intervention changes the harness so a blocked agent can continue. That work needs more reach than a Session — the harness repositories and the harness config — but it should still be confined, and it should count as done only when the change is specified, tested, and installed as reviewed.

## What Changes

- An interventionist run is confined in a wide sandbox: the harness repositories (`[root] repos`, default c3po, tesseract, and nebula under `~/OpenSource`), the harness config directory, the agent's own state, and the run's scratch are writable; everything else is read-only, and the host's secrets and escape sockets stay hidden. It is never unconfined.
- `c3po harness root resolve <request> --repo <harness repo> --commit <sha> --change <name> [--guard <name>]...` closes an intervention only when: the OpenSpec change exists at that commit (open or archived), the installed c3po was built from that commit, and every `[root] checks` command passes in a clean checkout of the commit. The defaults are the escape tests plus the lever test, then the full suite. The root agent does not install; the operator does, pinned to the reviewed commit.
- Every broker operation names its lever in one table, and a test fails when a new operation does not; the resolve checks run it.
- `harness_guard` gains `request_id`: a guard an intervention adds or changes records which intervention did it (`--guard` on resolve).
- On resolve, the requesting pane gets a notice to restart its agent. The operator restarts it by hand.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `harness-root`: intervention mode and resolving an intervention.

## Impact

- Code: `harness/intervention.go`, `harness/levers.go`, `harness/rootrun.go`, `harness/store.go`, `harness/root.go`, `harness/command.go`, `internal/sqlxdb/migrate.go`.
- Data: migration 21 `harness-guard-request` rebuilds `harness_guard` with `request_id`. Rollback: the previous binary ignores the column.
- Migration: part of the minor bump to 1.1.0.
