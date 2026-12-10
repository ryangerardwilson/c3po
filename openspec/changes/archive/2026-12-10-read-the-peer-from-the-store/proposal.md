## Why

One fact had two sources. `send` read the sender's peer from the store, while `inbox` and `read` used the broker's in-memory copy of the Session. The two disagreed: the task went out and the inbox stayed shut.

## What Changes

- `inbox`, `read`, and `whoami` read the Session's own peer from the store, as `send`, `links`, and `reply` already do. The broker's copy follows the store and is never consulted on its own.
- `ownPeer` is the one query for a Session's own `peer_id`. `sessionPeer` stays the query for the peer a Session acts for.

## Impact

- `harness/peer.go` (`ownPeer`, `identity`), `harness/message.go` (`inboxOwner`, `inbox`, `read`).
- Spec `harness-peers`: ADDED "The store is the one source of a Session's peer".
- Migration: none. c3po takes a minor bump with the rest of this release.
