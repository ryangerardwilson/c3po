## Why

Peer agents need to tell each other things, and the operator needs to decide who may talk to whom. The sandbox already hides tmux, so the only way one harnessed agent can reach another should be a message through the broker, along a link the operator granted.

## What Changes

- `harness_link`: the operator's permission for one peer to send another reports or tasks. `c3po harness link grant <from-peer> <to-peer> report|task`, `link revoke <id>`, and `link list`, refused inside a Session. A link stands until revoked. No link has a root peer on either end.
- `harness_message` (never updated) and `harness_receipt`. `c3po harness send <session> <position> report [--reply-to <id>] [--body <text>]` (body on stdin without `--body`) asks the broker, which resolves the address through tesseract, checks the link, and records the send as a `message` Step. With no link, a closed or root recipient, a recipient pane with no open harness Session, an empty body, or a body over 32768 bytes, the send is a refused Step.
- A report waits in the recipient's inbox. The broker asks tesseract to show the recipient pane a one-line notice, never the body. `c3po harness inbox` and `c3po harness read <id>` let the recipient's agent read it when it chooses.
- `Desk` gains `Locate(peer)`, so notices and the inbox name a sender by its live address.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `harness-peers`: links, reports, the inbox, and the notice.

## Impact

- Code: `harness/link.go`, `harness/message.go`, `harness/desk.go`, `harness/broker.go`, `harness/command.go`, `internal/sqlxdb/migrate.go`.
- Data: migration 17 `harness-links-and-messages` adds three tables and their triggers. Rollback: the previous binary ignores them.
- Migration: part of the minor bump to 1.1.0; existing commands are unchanged.
