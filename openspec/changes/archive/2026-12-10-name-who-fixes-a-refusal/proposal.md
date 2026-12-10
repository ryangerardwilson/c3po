## Why

A refused send said what the broker found, such as `r2d2 is not a live managed session` or `session <id> runs in no peer's pane`, but not what was missing or who could fix it. The agent could not tell whether to change its request, file an intervention, or ask the operator for one command.

## What Changes

- Every reason a send gives names what is missing and who fixes it. For example: `session r2d2 is not managed; the operator runs tesseract manage session r2d2`, `no link lets r2d2 2 send r2d2 1 a report; the operator runs tesseract grant link r2d2 2 r2d2 1 report`, `the body is empty; the agent sends one with --body or on stdin`.
- A send from a Session with no peer says why it has none: outside tmux, a pane no managed session holds, or a peer that already runs another Session. Each names the operator command. `inbox` and `read` say the same.
- An address that does not resolve is told apart by counting the session's peers through `tesseract list peers --json`: not managed, a position past the row, or an unstamped pane.
- The refusal is still the existing refused `message` Step with its guard, printed as `c3po: send refused: <why>`. No second error channel.

## Impact

- `harness/message.go`, `harness/assignment.go`, `harness/peer.go`, and `harness/desk.go` (`Desk.Panes`).
- Spec `harness-peers`: one ADDED requirement.
