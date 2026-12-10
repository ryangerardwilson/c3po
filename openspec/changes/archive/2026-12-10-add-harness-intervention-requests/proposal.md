## Why

When the harness blocks an agent, the fix is usually a change to the harness itself, not an unconfined escape. The blocked agent should file a short request that carries the refusal the broker recorded, so the operator can release a root agent to change the harness.

## What Changes

- Inside a Session: `c3po harness intervene [--step <id>] <what> [--context <text>]` files an intervention request through the broker. It cites a refused Step of the requesting Session: the one named, or the Session's latest refused Step. With no refused Step the request is refused. The broker attaches the Step from its own records; the agent cannot cite another Session's.
- The requesting pane is marked pending through tesseract.
- `c3po harness root pending` shows, for an intervention, the refused Step's action, guard, and detail.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `harness-root`: intervention requests.

## Impact

- Code: `harness/root.go`, `harness/broker.go`, `harness/command.go`.
- Migration: part of the minor bump to 1.1.0; the table came with the root change.
