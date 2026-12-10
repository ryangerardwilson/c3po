## Why

A Session took its peer only at launch. When the operator ran `tesseract manage session r2d2` after the agent had started, the pane got a peer, but the Session never learned it. Every send and inbox read was refused until the operator restarted the agent.

## What Changes

- When a top-level Session with no peer sends, reads its inbox, or runs `whoami` or `links`, the broker asks tesseract again which peer owns its pane (`tesseract resolve pane <pane>`) before it refuses. When tesseract names an open harnessed peer that has no live Session, the broker records it as the Session's `peer_id` and goes on.
- The launch rules still hold: a peer has one open Session. An earlier Session whose broker does not answer is closed as abandoned. One whose broker answers keeps the peer, and the reason says so.
- A child or task Session does not bind. It acts for its ancestor's peer.

## Impact

- `harness/peer.go` (`launchPeer` returns the reason; `bind`), `harness/message.go` (send, inbox, read), `harness/link.go`, `harness/peer.go` (`whoami`).
- Spec `harness-peers`: MODIFIED "A top-level Session records its peer".
