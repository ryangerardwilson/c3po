## ADDED Requirements

### Requirement: A Grok task child starts in a trusted folder
When the recipient's agent is Grok, the broker SHALL record the task child's worktree in Grok's folder-trust store before it starts the runner, as the launcher, `spawn`, and `task --repo` do. When the trust cannot be recorded, the broker SHALL end the child, SHALL store no message, and the send SHALL fail.

#### Scenario: The child's folder is trusted first
- **GIVEN** xyz 1 runs Grok and a task link from abc 3 to xyz 1
- **WHEN** abc 3's agent sends xyz 1 a task
- **THEN** `~/.grok/trusted_folders.toml` SHALL hold the child's worktree when the runner starts
