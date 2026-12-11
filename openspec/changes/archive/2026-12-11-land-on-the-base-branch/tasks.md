## 1. Land

- [x] 1.1 Record the local branch `--base` named on the Task, in a new `base_branch` column, rebuilt as migration 14 rebuilt `harness_task`
- [x] 1.2 Keep the checkout fast-forward; when it cannot, fast-forward the base branch with `git update-ref` and leave the checkout's HEAD alone
- [x] 1.3 Refuse a missing, checked-out, or non-ancestor base branch, and a task cut from no branch, writing nothing
- [x] 1.4 Fast-forward push the base branch to its upstream when the remote's head is an ancestor; otherwise leave the remote alone and say so
- [x] 1.5 Say so in the harness help, the README, the land lever, and one sentence of the harness prompt

## 2. Check

- [x] 2.1 Cover a checkout on another branch, a checkout that can fast-forward, a dirty checkout, a non-ancestor base, a checked-out base, a task cut from a commit, the upstream push, and the sandbox in `harness/land_base_test.go`
- [x] 2.2 Cover the task rebuild in `internal/sqlxdb/migrate_test.go`
- [x] 2.3 Validate with `openspec validate land-on-the-base-branch --strict`
- [x] 2.4 Run `env -u SQLX_ENGINE GOWORK=off go test ./harness ./internal/sqlxdb ./internal/version ./ast/internal/version`
- [x] 2.5 Run `c3po version bump minor`
