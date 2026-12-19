# Design

## What stays
A bare agent name in the root session still launches the operator's own unconfined agent, recorded on the pane's root peer. `c3po harness root start` was a second way to start a jfdi run with no request. It goes away. The operator types the agent name in the pane.

## Schema
The root request, run, and write tables exist only for this feature. Migration 26 drops them. `harness_guard.request_id` recorded the intervention that changed a guard, so the guard table is rebuilt without that column and its trigger. Existing request and run rows are discarded. Rollback is the previous binary, which expects the old tables; this is a major version.

## Reconcile and sweep
Reconcile no longer treats a root-run write as allowed. The sweep no longer removes `root-runs/`. Leftover `root-runs` directories are unused by the new binary and can stay until the operator removes them.
