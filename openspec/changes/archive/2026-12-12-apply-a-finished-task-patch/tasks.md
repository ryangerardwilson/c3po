## 1. Apply

- [x] 1.1 Add `c3po harness apply --session <id> <diff>` and its broker operation, refusing a stranger, a read-only task, a held writer Lease, a diff outside the task's scratch, and a path outside the task's worktree or in its `.git`
- [x] 1.2 Take the repo's writer Lease only for the apply and release it before returning
- [x] 1.3 Record the apply as a Step on the requester and on the task with a reversible lever, and add the operation to `opLevers`
- [x] 1.4 Name `c3po harness apply` in a refused write's hint when the path is inside a task this Session requested
- [x] 1.5 Add the prompt sentence, the help text, and the README line

## 2. Check

- [x] 2.1 Cover the apply and each refusal in `harness/taskapply_test.go` with temp git repos and a small diff
- [x] 2.2 Validate with `openspec validate apply-a-finished-task-patch --strict`
- [x] 2.3 Run `env -u SQLX_ENGINE GOWORK=off go test ./harness/...`
