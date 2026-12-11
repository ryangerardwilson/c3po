## 1. Land

- [x] 1.1 Add `c3po harness land --session <id>` to the broker: fast-forward the `[[task]]` checkout to a task branch the caller requested, with `git merge --ff-only` and hooks off
- [x] 1.2 Refuse, writing nothing, a task the caller did not request, the task's own worktree, a detached or dirty checkout, and a non-fast-forward
- [x] 1.3 Record `land` as a Step on the task and the caller, with a reversible lever; rebuild `harness_step` to take the action
- [x] 1.4 Say so in the harness help, the README, and one sentence of the harness prompt

## 2. Check

- [x] 2.1 Cover a clean fast-forward, a dirty checkout, a non-fast-forward, the refused shapes, the sandbox still failing, and a child merge into the parent worktree in `harness/land_test.go`
- [x] 2.2 Cover the step rebuild in `internal/sqlxdb/migrate_test.go`
- [x] 2.3 Validate with `openspec validate land-a-task-branch --strict`
- [x] 2.4 Run `env -u SQLX_ENGINE GOWORK=off go test ./harness ./internal/sqlxdb ./internal/version ./ast/internal/version`
- [x] 2.5 Run `c3po version bump minor`
