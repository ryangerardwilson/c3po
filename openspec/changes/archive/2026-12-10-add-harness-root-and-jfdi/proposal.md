## Why

Sometimes a harnessed agent cannot do what the operator asked, and the operator wants it done now. Today the operator leaves the harness by hand and nothing records it. There should be one recorded way out: the agent files a jfdi request, the operator releases it with one key in tmux, and an unconfined root agent in the permanent `root` tesseract session does the job. The record should show root being needed less over time.

## What Changes

- New tables: `harness_root_request` (intervention and jfdi share it), `harness_root_run`, and `harness_root_write`.
- Inside a Session: `c3po harness jfdi <what>` (context on stdin) files a jfdi request through the broker. The requesting pane is marked through tesseract. Nothing runs.
- Outside every Session, for the operator and tesseract: `c3po harness root pending [--peer <id>] [--json]`, `root release <id>`, `root decline <id>`, `root runs [--json]`, `root unexplained [--json]`, `root explain <run> <text>`, and `root start [<agent>]` in a root pane. `root release` asks tesseract for a free root pane (tesseract adds one if none is free), records the run, and has tesseract start `c3po harness root run <run>` there.
- `c3po harness root run <run>` runs once, in the root pane: a jfdi run is unconfined. Around it the harness records when it was released and ended, the harness version before and after, which watched repositories had uncommitted changes or new commits afterwards, and which files in open Sessions' worktrees it changed, so exit reconcile does not call them bypasses. The requesting pane gets a notice with the summary the root agent wrote.
- A jfdi run stays unexplained until the operator notes what harness change would have made it unnecessary.
- No agent can start jfdi: release and run refuse inside a Session, and the sandbox hides c3po's sqlite and tmux.
- `[root]` in the harness config: `agent`, `repos` (default `~/OpenSource/c3po`, `~/OpenSource/tesseract`, `~/OpenSource/nebula`), and per-agent `root_args`.

## Capabilities

### New Capabilities

- `harness-root`: root requests, root runs, jfdi, and their records.

### Modified Capabilities

None.

## Impact

- Code: `harness/root.go`, `harness/rootrun.go`, `harness/desk.go`, `harness/reconcile.go`, `harness/profile.go`, `harness/broker.go`, `harness/command.go`, `internal/sqlxdb/migrate.go`.
- Data: migration 20 `harness-root`. Rollback: the previous binary ignores the tables.
- Migration: part of the minor bump to 1.1.0.
