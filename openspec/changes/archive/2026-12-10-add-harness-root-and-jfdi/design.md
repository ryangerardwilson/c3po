## Context

The release key is the gate for root. jfdi is recorded, not guarded: the harness guarantees nothing about what a jfdi run did.

## Decisions

- **One table for requests.** `harness_root_request.kind` is `intervention` or `jfdi`. The fixed form is `want`: the first line is what needs doing, and the context the agent gave follows after a blank line. An intervention cites a refused Step of the requesting Session; a jfdi request needs none. Status moves `requested` → `released`, `declined`, or `abandoned`, and `released` → `resolved` or `abandoned`; a trigger refuses anything else.
- **Operator only.** Release, decline, explain, and start refuse inside a Session (no `C3PO_BROKER` or `C3PO_SESSION`), and the sandbox already hides c3po's sqlite and the tmux socket. The broker has no operation that moves a request out of `requested` or starts a run.
- **A filed request is a `message` Step** on the requesting Session with the check `root_request` and lever verified: it is stored and shown, and changes nothing else.
- **Release places the run.** c3po asks tesseract `free root pane` (tesseract adds a pane to `root` when none is idle), inserts the run with that root peer, and asks tesseract `start root <peer> <mode> -- <c3po> harness root run <id>`. The run's `started_at` is the release; a marker file makes the run execute once.
- **The jfdi run is unconfined.** It runs the agent named by `[root] agent`, else the requesting Session's agent, with `root_args` (default `{prompt}`, an interactive agent with its first prompt), the operator's environment without the Session variables, and `C3PO_ROOT_SUMMARY` naming a file for a summary.
- **What is recorded around a jfdi run.** `version_before` is the running c3po; `version_after` is what `c3po version` on the operator's PATH prints after. `repos` (a JSON column beside the design's fields, closing how to store "which repositories changed") holds, for each watched repository (`[root] repos`, `[[task]]` repos, open Sessions' worktrees), its HEAD before and after and whether it had uncommitted changes after. For each open Session, files whose hash changed during the run outside the broker go in `harness_root_write`, and reconcile accepts a file whose hash is one the run wrote.
- **Unexplained.** A jfdi run is unexplained while `explained_by` is NULL; `root explain` fills it once.
- **Operator in a root pane.** `root start [<agent>]` in a root pane records a jfdi-mode run with no request; an interventionist run always has a request.
- **No link has a root peer, and a root peer sends no report.** Root runs talk to the requesting pane only through tesseract notices.
