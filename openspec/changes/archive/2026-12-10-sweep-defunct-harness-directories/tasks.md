## 1. Sweep

- [x] 1.1 `harness/sweep.go`: ended Sessions (scratch, build, `git worktree remove` without `--force`, then `sessions/<id>/`), ended root runs, ended task logs, after 30 days unused
- [x] 1.2 `Launch` sweeps right after a top-level Session opens; failures print and the launch goes on

## 2. Check

- [x] 2.1 Tests on a temporary harness root: a clean ended Session is removed and unregistered; one with work keeps its worktree and loses scratch and build; open, recently ended, recently touched, and unrecorded directories stay; a second sweep removes nothing; ended root runs and task logs go, running ones stay (`GOWORK=off go test ./harness/`)
- [x] 2.2 `openspec validate sweep-defunct-harness-directories --strict`
