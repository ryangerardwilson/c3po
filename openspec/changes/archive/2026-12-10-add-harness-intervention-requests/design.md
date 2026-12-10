## Decisions

- **The broker attaches the refusal.** With no `--step`, the request cites the requesting Session's latest refused Step; with `--step`, it must be a refused Step of that Session. The schema's trigger refuses anything else, so the agent cannot point at another Session's record.
- **Same table, same gate.** An intervention is a `harness_root_request` of kind `intervention` and is released or declined with the same key; release records an interventionist run (its sandbox comes with the intervention mode change).
- **What the operator sees.** The pending list carries the refused Step's action, its refusing guard (the refused Check's name), and its detail.
