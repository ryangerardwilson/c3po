## Context

A task was the only way to give another peer work, and it is answered by a headless child, never by the agent in the named pane. The operator expected that pane's agent to answer. The harness keeps three kinds of message apart: a report, which nothing answers; a task, which a child does; and now an ask, which the named pane's own agent answers.

## Decisions

### An ask enters the recipient's conversation as one line, never the body

A report's notice sits on the pane's border and never enters the conversation, so the agent never acts on it unprompted. An ask must reach the agent, so tesseract types one line into the pane as the agent's next prompt. It does this only when an agent process runs there, so a shell never runs it. It waits while the agent is mid-turn or the pane is in copy mode. The line is made by c3po from the ask's id, the asker's address, and the reply command. The sender's body is untrusted text and is never typed: the agent reads it with `c3po harness read`, where it is plainly a message from another peer. Asks that wait for the same busy agent are joined into one line.

### The answer is a report, needing no link back

`c3po harness reply <id>` answers an ask to the replier's own peer once. The answer is a report in reply to the ask, delivered to the asking peer's inbox. The ask link is the operator's permission for the answer too. A second answer, an answer from another peer, and an answer from a child Session are refused, each as a refused `message` Step.

### A link allows ask separately

`ask` is a third value of `harness_link.allows`. A report link does not let a peer type into another's conversation, and a task link does not either. The operator grants each one.

### An ask to root is refused; root stays behind jfdi and intervene (decided)

There is no question route to root, and ask does not add one. The two look alike, but they are not the same door.

- A peer ask is answered by that pane's own confined agent. It runs in its sandbox with its own worktree and its own levers. Its answer is a report, a message between two confined peers along a link the operator granted.
- A question to root would go to the privileged agent: unconfined for jfdi, and with a wide sandbox for an intervention. The last change, `give-agents-the-harness-prompt`, already refused that route. A reply from root would make root a message sender, and no link ever has a root peer on either end.

So `ask` is refused at a root peer with the reason that root takes no question, and an ask link to root is refused by the grant and by the store's trigger. When the operator wants root to act, they say jfdi and the agent files `c3po harness jfdi`. When the harness refuses an agent, it files `c3po harness intervene`. The agent prompt says this beside the ask.

### A task's Session sends no ask

A task child is headless and ends when its work ends. An answer would come to the peer's inbox after the child is gone, so the child is refused an ask, as it is refused a task.

## Risks

- Typing into a pane can land in an operator's half-typed draft. tesseract waits for the agent to be idle, and the line is short and names itself as an ask.
- An older tesseract has no `ask peer`. c3po falls back to the border line, so the ask still waits in the inbox and is read there.
