## Context

The note proposed four facts for the harnessed agent's opening prompt. It left one question open: asking root a question has no route. The note's own answer is that the agent cannot message root. If the operator wants root to do the thing, they say jfdi, and the agent files the request for the operator to release.

## Decisions

### The prompt is a profile argument, not a file the agent can edit

Each agent CLI already takes extra system text: Claude takes `--append-system-prompt`, Codex takes the `developer_instructions` config key, and Grok takes `--rules`. The launcher puts these flags ahead of the operator's arguments in `runAgent`, so top-level, child, and task Sessions all get the prompt. Nothing is written into the agent's state, so a Session cannot rewrite what the next one loads. A config that names another `binary` does not get the default flags, because that program may not take them. `prompt_args` gives that agent the prompt.

### Open question: no question-and-answer route to root (decided)

Decision: keep the note's reply. An agent cannot message root and cannot ask root a question. When the operator wants root to do something, they say jfdi, and the agent files `c3po harness jfdi <what>` for the operator to release. The agent's opening prompt says exactly this.

A narrower route was considered: a question request that only the operator's one key releases, that cannot start by itself, and whose answer comes back to the asker. It is not more true to the harness than jfdi, for three reasons.

- It would do nothing jfdi does not already do. A released jfdi request starts a root run whose first prompt is the request text. When the run ends, its summary line comes back to the requesting pane as a notice. A question filed as jfdi is already a question answered by root, released by the operator's key, and unable to start by itself.
- An answer channel into the asker's inbox would make root a message sender. The harness keeps root off both ends of every link, and that rule is what makes "root cannot be messaged" simple to state and to check. A reply route is a link from root in all but name.
- A separate request kind would add a kind to `harness_request`, a pane mark, a release path, and a lever, all to carry the same operator decision. jfdi records it, and `root explain` already accounts for it.

So the operator is not sent through a detour. jfdi is the route, and it is the operator's own word for "let root do it".

### Root is told what root is

`rootPrompt` now starts every root run, `root start` and released requests alike, with the same facts. Root is the operator's own agent in the permanent root session, outside the sandbox, started only by the operator. Other root peers may be running in the other root panes. Nothing reaches it with `c3po harness send`, and harnessed agents reach root only through jfdi or intervene requests that the operator releases.

## Risks

- A CLI that renames its flag fails at launch. The launcher's error names the agent, and `prompt_args` overrides the flags without a release.
- Codex parses the `-c` value as TOML. `{prompt_toml}` is a JSON-escaped string, which is also a valid TOML basic string, and a test decodes it back.
