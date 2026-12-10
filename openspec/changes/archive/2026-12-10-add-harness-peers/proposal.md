## Why

Tesseract is becoming the frontend for a set of peer agents and c3po their harness. A message needs a stable recipient, but a pane's address (`abc 3`) changes when a pane to its left closes. Each pane needs an id with no meaning of its own that c3po owns and every Session can be tied to.

## What Changes

- A new store table `harness_peer` (id, kind harnessed or root, opened_at, closed_at).
- `harness_session` gains `peer_id`, set only on a top-level Session. A peer has at most one open top-level Session.
- `c3po harness peer open [--root]`, `peer close <id>`, and `peer list` for the operator and for tesseract, refused inside a Session.
- `c3po claude|codex|grok` asks tesseract which peer its pane is (`tesseract resolve pane $TMUX_PANE`) and records it on the Session. A pane tesseract does not know gives a Session with no peer. An earlier open Session of the same peer whose broker no longer answers is closed as abandoned; one whose broker answers refuses the launch.
- c3po never reads tmux: the only window into layout is a tesseract command.

## Capabilities

### New Capabilities

- `harness-peers`: peers, the Session's peer, and the calls between c3po and tesseract about them.

### Modified Capabilities

None.

## Impact

- Code: `harness/peer.go`, `harness/desk.go`, `harness/store.go`, `harness/session.go`, `harness/launch.go`, `harness/command.go`, `internal/sqlxdb/migrate.go`.
- Data: migration 16 `harness-peers` adds `harness_peer` and rebuilds `harness_session` with `peer_id` (the version 14 pattern, safe to apply twice). Rollback: the previous binary ignores both.
- Migration: minor bump, 1.0.0 to 1.1.0, for the peer, link, message, task, and root request commands and tables of this and the following changes; every existing command still succeeds.
