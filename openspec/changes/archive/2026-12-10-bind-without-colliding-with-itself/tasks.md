## 1. Binding

- [x] 1.1 `launchPeer(pane, self, stderr)` leaves the asking Session out of the open-Session check; the launcher passes ""
- [x] 1.2 `bind` adopts the Session's stored `peer_id` before it asks tesseract again

## 2. Check

- [x] 2.1 Test: a Session whose broker copy lost its peer reads its own inbox, the launch check still refuses a second Session, and the asker never collides with itself (`env -u SQLX_ENGINE GOWORK=off go test ./harness/`)
- [x] 2.2 `openspec validate bind-without-colliding-with-itself --strict`
