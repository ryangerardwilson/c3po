## 1. One source

- [x] 1.1 `ownPeer` reads a Session's own `peer_id` from the store
- [x] 1.2 `inbox` and `read` take the peer from `inboxOwner`, which reads the store after binding; `whoami` compares against the stored peer

## 2. Check

- [x] 2.1 Test: with the broker's copy cleared or wrong, the Session's inbox, read, and whoami follow the store (`env -u SQLX_ENGINE GOWORK=off go test ./harness/`)
- [x] 2.2 `openspec validate read-the-peer-from-the-store --strict`
