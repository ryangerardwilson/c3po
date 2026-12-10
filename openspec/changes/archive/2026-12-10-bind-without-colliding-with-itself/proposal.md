## Why

A Session was locked out of its own inbox. `bind` reused the launch-time check, which treats every open Session of the peer whose broker answers as another Session. It never left out the Session that was asking, so that Session collided with itself: `peer f714a61d920cc791 already runs session a3116d58776ba42f`, where a3116d58776ba42f was the asker. It also asked tesseract again even when the store already held the Session's peer.

## What Changes

- `launchPeer` takes the asking Session and never counts it as the other open Session of its peer. The launcher passes none, because its Session does not exist yet.
- `bind` reads the Session's own `peer_id` from the store first. When one is stored it adopts it and does not resolve the pane again.
- A second Session for a peer whose first Session answers is still refused, and an abandoned one still gives way.

## Impact

- `harness/peer.go` (`launchPeer`, `bind`), `harness/launch.go`.
- Spec `harness-peers`: MODIFIED "A top-level Session records its peer".
- Migration: none. c3po takes a minor bump with the rest of this release: a command that collided with itself now succeeds.
