## Why

Root should shrink. Each intervention should make the harness need root less, and each jfdi run should be explained by the harness change that would have made it unnecessary. The operator needs one report that shows whether that is happening.

## What Changes

- `c3po harness root usage [--json]` prints, per ISO week, how many interventionist and jfdi runs started; the jfdi runs still unexplained; and, per guard, how many interventions cited a refusal by it, marking a guard cited more than once as a repeat.
- Everything is derived from the root runs, requests, Steps, and Checks; nothing new is stored.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `harness-root`: the usage report.

## Impact

- Code: `harness/usage.go`, `harness/root.go`, `harness/command.go`.
- Migration: part of the minor bump to 1.1.0; read-only.
