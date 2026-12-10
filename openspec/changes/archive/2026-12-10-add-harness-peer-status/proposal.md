## Why

Tesseract's peer view shows each peer's inbox and running tasks, but tesseract never reads c3po's sqlite. c3po needs one read-only command that answers for every open peer.

## What Changes

- `c3po harness peer status [--json]` prints, for each open peer, its kind, its open Session and agent, its unread message count, and its running assignments (task children under its open Session that have not closed). Everything is derived; nothing new is stored.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `harness-peers`: the peer status read.

## Impact

- Code: `harness/peer.go`, `harness/command.go`.
- Migration: part of the minor bump to 1.1.0; read-only, no schema change.
