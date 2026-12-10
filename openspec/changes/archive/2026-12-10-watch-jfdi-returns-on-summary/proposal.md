## Why

A root agent is interactive. It writes its one-line summary to `$C3PO_ROOT_SUMMARY` and then stays in its pane, so `ended_at` is written only when the operator closes it, often long after the work. `c3po harness watch jfdi` returned only on declined, abandoned, or `ended_at`, so it sat on `released` for up to two hours, and the filing agent was told not to end its turn for that whole gap.

## What Changes

- `c3po harness watch jfdi <id>` also returns 0 when the run's summary file exists and its first line is not blank. A missing or blank file is not a summary. It prints the status line and then `summary: <line>`; it prints `jfdi <id> ended, root run <id>` only when the run has ended.
- The watch does not end the run, resolve the request, or record repos. Those still happen when the root agent's process exits.
- A `released` request with no summary is watched until the deadline, as before.
- Prompt rule 5 tells the filing agent to report when the watch prints a summary or says the run ended, was declined, or was abandoned, and that it may then end its turn. While it is only `released` with no summary, the agent says the root agent is still in its pane. It stops the watch when the operator says the job is finished or to stop, and does not watch a reported request again.
- Not changed: release is not completion, nothing watches files, the theme, or terminals for edits, and no chat message becomes a harness status.

## Capabilities

### New Capabilities

### Modified Capabilities

- `harness-root`: the filing agent's watch returns on the root agent's summary.

## Impact

`harness/root.go`, `harness/rootrun.go`, `harness/prompt.go`, `README.md`. Callers that waited for the process to exit now see the watch return sooner, so the version is a minor bump. A Session already running keeps its old prompt until it is started again.
