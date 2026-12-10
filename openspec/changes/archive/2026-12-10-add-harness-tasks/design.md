## Decisions

- **The broker spawns the task child; the recipient's conversation is not the task.** The sender's broker opens the child under the recipient's open Session (`parent_id`), cut from that Session's worktree HEAD, and starts `c3po harness __assignment <message>` detached with the operator's environment, so the child outlives the sender's agent. The child runs the recipient's agent with the profile's `task_args`, `{prompt}` replaced by the message, as one argv element: no shell sees the body.
- **No pane, not a peer.** The child has an empty `tmux_pane` and no `peer_id`.
- **Lever of a task send: reversible.** The child's work sits on its own branch until the recipient merges it; the merge is verified by the checks on the merged result, as every merge is.
- **Limits.** The child is checked against the recipient Session's fan-out, depth, and budget before anything is recorded; over a limit is a refused `message` Step with the check `spawn_limit` on the sender.
- **Task children send no tasks.** A Session that is, or descends from, an assignment's child is refused a task with the check `task_child`. It may send reports.
- **The reply.** When the child closes, the broker writes a report from the child Session to the sending peer, `reply_to` the task, holding the exit status, the bypass list, each closing check, and the last 4000 bytes of the child's output. The reply rides on the task: it needs no separate link, and it waits in the sender's inbox even if the sender's Session has closed. A root peer never receives one, because a task never comes from one.
- **One run per assignment.** `__assignment` refuses outside the operator's environment, when the child has ended, and when a start marker already exists in the child's directory.
- **The recipient merges.** Nothing merges the child automatically; the recipient runs `c3po harness merge <child>`.
