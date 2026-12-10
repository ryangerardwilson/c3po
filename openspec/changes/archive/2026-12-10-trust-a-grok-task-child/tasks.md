## 1. Trust

- [x] 1.1 `sendTask` calls `trustGrokFolder` on the child's worktree after it opens the child and before the message is stored and the runner starts

## 2. Check

- [x] 2.1 Test: a task to a Grok peer finds the child's worktree in `trusted_folders.toml` when the runner starts (`env -u SQLX_ENGINE GOWORK=off go test ./harness/`)
- [x] 2.2 `openspec validate trust-a-grok-task-child --strict`
