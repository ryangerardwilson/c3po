## 1. Binding

- [x] 1.1 `launchPeer` returns why a pane has no peer; a live other Session is a `busyPeer` error
- [x] 1.2 `bind` asks tesseract again for a peerless top-level Session's pane and records `peer_id`; send, inbox, read, whoami, and links call it first
- [x] 1.3 A child or task Session is not bound; it acts for its ancestor's peer

## 2. Check

- [x] 2.1 Tests: a Session started in an unmanaged pane is refused, the pane becomes a peer, and the next send succeeds without a restart and records `peer_id`; inbox then works; the launch tests still hold (`env -u SQLX_ENGINE GOWORK=off go test ./harness/`)
- [x] 2.2 `openspec validate bind-peer-on-send --strict`
