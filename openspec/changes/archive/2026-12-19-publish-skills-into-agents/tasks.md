## 1. Spec

- [ ] 1.1 Write the skills and harness-runtime deltas
- [ ] 1.2 `openspec validate publish-skills-into-agents --strict --no-interactive`

## 2. Publish

- [ ] 2.1 Publish, remove, and rename the `~/.agents/skills` copy from save, remove, rename, and applied promote
- [ ] 2.2 Add `c3po skills sync --repo`
- [ ] 2.3 Lock `~/.agents/skills` in each agent profile
- [ ] 2.4 Tests for publish, sync, an unmarked collision, and an agent refusal
- [ ] 2.5 `GOWORK=off go test ./skills ./harness`
- [ ] 2.6 Bump c3po to 8.1.0

## 3. Docs

- [ ] 3.1 Update the c3po README skills lines and `AGENTS.md` only if they become wrong
- [ ] 3.2 Archive the change and validate again
