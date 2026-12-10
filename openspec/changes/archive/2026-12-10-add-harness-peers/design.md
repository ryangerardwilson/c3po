## Context

c3po owns peers; tesseract owns layout. Tesseract asks c3po to open a peer when it makes a pane and stamps the id on the pane. c3po asks tesseract which peer a pane is.

## Decisions

- **Desk.** Every question c3po asks tesseract goes through one interface, `Desk`, whose real implementation runs the `tesseract` on the operator's PATH (skipping the Session shims) with the operator's environment. Tests substitute a fake. c3po never runs tmux.
- **Peer ids** are 16 hex characters from crypto/rand, like Session ids.
- **One open Session per peer** is a partial unique index on `harness_session(peer_id)` where `ended_at IS NULL`. A trigger refuses a `peer_id` on a child Session and on a root peer: a root run is not a Session.
- **Stale open Session.** When the launcher finds an open Session for its peer, it dials that Session's broker socket. No answer means the broker died without closing it; the launcher closes it as abandoned and goes on. An answer refuses the launch.
- **No peer is fine.** A launch outside a managed session, or without tesseract, records a Session with no peer, as today.
- **Operator only.** `peer open` and `peer close` refuse inside a Session, where an agent would be minting peers.
