## 1. Command

- [x] 1.1 `c3po harness whoami` goes to the broker; it prints the Session id, the peer id and its live address through `tesseract locate peer`, or why there is no peer
- [x] 1.2 The launcher prints the same line when the Session opens
- [x] 1.3 `whoami` names its lever in `opLevers`; help and README

## 2. Check

- [x] 2.1 Tests: a peer's Session prints `session <id>, peer <p> at r2d2 1`; a peerless one prints the reason; the launcher prints the line first (`env -u SQLX_ENGINE GOWORK=off go test ./harness/`)
- [x] 2.2 `openspec validate add-harness-whoami --strict`
