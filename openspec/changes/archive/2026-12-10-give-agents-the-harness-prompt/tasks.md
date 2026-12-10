## 1. Prompt

- [x] 1.1 `agentPrompt` holds the four facts; `PromptArgs` per profile (`prompt_args` in config), prepended in `runAgent` for every harnessed Session
- [x] 1.2 Defaults: Claude `--append-system-prompt`, Codex `-c developer_instructions=`, Grok `--rules`; another binary only through `prompt_args`
- [x] 1.3 `rootPrompt` tells every root agent what root is, that other root peers may exist, and that send does not reach it
- [x] 1.4 Decide the open question, how an agent asks root a question: no question route; the operator says jfdi and the agent files it (design.md, and fact 3 of the prompt)
- [x] 1.5 Help and README

## 2. Check

- [x] 2.1 Tests: the launcher passes `--append-system-prompt <prompt>` ahead of the operator's arguments; the Codex value decodes back as TOML; another binary gets no default flags; both root prompts carry the root facts; the Grok resume test sees `--rules` (`env -u SQLX_ENGINE GOWORK=off go test ./harness/`)
- [x] 2.2 `openspec validate give-agents-the-harness-prompt --strict`
