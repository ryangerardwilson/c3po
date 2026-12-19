# Remove jfdi and interventionist

## Why
The operator wants the jfdi and interventionist feature gone. A harnessed agent currently files a jfdi or intervention request, and the operator releases it into a root run. That path also depends on tesseract painting root panes.

## What
- Remove `c3po harness jfdi`, `intervene`, `watch jfdi`, and `c3po harness root` pending, release, decline, runs, unexplained, explain, start, run, resolve, and usage.
- Keep the permanent root session. The operator starts a root agent by typing `claude`, `codex`, or `grok` in a root pane. That agent stays unconfined and recorded.
- Root still takes no message and no ask. The refusal no longer tells the agent to file jfdi.
- The harness prompt no longer tells an agent to file jfdi or intervene.
- Migration 26 drops `harness_root_request`, `harness_root_run`, and `harness_root_write`, and rebuilds `harness_guard` without `request_id`. The version becomes 8.0.0, because those commands used to succeed.

## Non-goals
- Root-session agents stay.
- Peer reports, tasks, and asks stay.

## Capabilities
- `harness-root`
- `harness-peers`
- `harness-runtime`
- `harness-cleanup`
