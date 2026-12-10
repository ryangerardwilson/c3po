## Why

A harnessed agent started knowing nothing about the harness. It reached for its own agent-messaging tool to talk to another pane, tried to message root, and did not know when to file jfdi or intervene. A root agent the operator started was told only that it was a root agent.

## What Changes

- The launcher gives every harnessed agent, top-level, child, and task alike, four facts at start, ahead of its own arguments:
  1. Its own agent-messaging tool reaches only its own subagents.
  2. Other agents are peers, reached with `c3po harness send <session> <position> report|task`.
  3. Root cannot be messaged. When the operator wants root to do something, they say jfdi and the agent files it.
  4. `c3po harness jfdi` is for when the operator says jfdi, and `c3po harness intervene` is for when the harness refuses the agent.
- A new profile field, `PromptArgs` (`prompt_args` under `[agents.<name>]`), carries it. The defaults are Claude `--append-system-prompt {prompt}`, Codex `-c developer_instructions={prompt_toml}`, and Grok `--rules {prompt}`. When the config names another `binary`, that agent gets the prompt only through `prompt_args`.
- A root agent is told what root is, that other root peers may be running in the root session, and that nothing reaches it with `c3po harness send`. This holds for `root start` and for a released run.
- The open question, how an agent asks root a question, is decided in design.md: there is no question route.

## Impact

- `harness/prompt.go` (new), `harness/profile.go`, `harness/launch.go` (`runAgent`), `harness/rootrun.go` (`rootPrompt`), `harness/command.go` help, README.
- Specs `harness-peers` and `harness-root`: ADDED requirements.
