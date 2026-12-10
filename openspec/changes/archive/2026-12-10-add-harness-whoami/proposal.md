## Why

An agent inside a Session cannot tell who it is. It does not know its Session id, whether it runs as a peer, or the address other agents send to. When a send is refused because it has no peer, it cannot say why. The operator cannot see it at launch either.

## What Changes

- New `c3po harness whoami`, inside a Session, through the broker. It prints one line: `session <id>, peer <peer> at r2d2 1`, or `session <id>, no peer: <why>`, where the reason names who fixes it. A child or task Session prints the peer it acts for: `session <id>, acting for peer <peer> at r2d2 1`.
- The launcher prints the same line to stderr when the Session starts.
- `whoami` is a broker operation with a verified lever, since it is a read.

## Impact

- `harness/peer.go` (`identity`, `whoami`), `harness/launch.go`, `harness/broker.go`, `harness/levers.go`, `harness/command.go` help, README.
- Spec `harness-peers`: one ADDED requirement.
