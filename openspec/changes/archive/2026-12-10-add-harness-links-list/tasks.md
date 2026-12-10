## 1. Command

- [x] 1.1 `c3po harness links` goes to the broker and lists the standing links from this Session's peer by live address, sorted by session and position
- [x] 1.2 It drops a recipient with no open Session, a link it cannot address, and a task link in a task's Session; it prints no id
- [x] 1.3 `links` names its lever in `opLevers`; help and README

## 2. Check

- [x] 2.1 Tests: report and task links to one address print once as `report, task`; a sessionless recipient and an inbound link are not listed; no peer id is printed; a peerless Session is refused (`env -u SQLX_ENGINE GOWORK=off go test ./harness/`)
- [x] 2.2 `openspec validate add-harness-links-list --strict`
