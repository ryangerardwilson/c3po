## Why

An agent learns which peers it may message only by sending and reading refusals. `c3po harness link list` is the operator's and shows every link with peer ids, which an agent cannot use.

## What Changes

- New `c3po harness links`, inside a Session, through the broker. It prints one line per live address this Session's peer holds a standing link to, and whether that address allows `report`, `task`, or both: `r2d2 1<TAB>report, task`.
- It lists only what a send from that Session would get through now: no peer or link ids, no link to this peer, no recipient without an open Session, and no task link inside a task's Session. So it shows nothing the agent could not already use by sending.
- A Session with no peer is told why, and who fixes it.

## Impact

- `harness/link.go` (`links`), `harness/broker.go`, `harness/levers.go`, `harness/command.go` help, README.
- Spec `harness-peers`: one ADDED requirement.
