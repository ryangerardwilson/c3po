## 1. Spec

- [x] 1.1 Write this change and validate it with `openspec validate let-agents-cross-the-harness --strict` before the code

## 2. Sandbox findings

- [x] 2.1 Probe the home directory under a confined process and record the finding in design.md
- [x] 2.2 Add `harness/home_test.go`: a `0700` operator directory is searchable and `getcwd` works under it, a Hidden path is `EACCES`, the worktree and scratch are readable, and a Grok Session reads its logs

## 3. Broker

- [x] 3.1 `agentread`: help, version, and `grok export` through the broker with only the scratch writable
- [x] 3.2 `container`: docker, podman, and supabase shims and the operator's binaries
- [x] 3.3 `gh api` GET with a query string, and gh requests from scratch or build
- [x] 3.4 `passmap` and `c3po pass map`
- [x] 3.5 `[[task]]` for every agent
- [x] 3.6 `C3PO_SCRATCH`, `C3PO_WORKTREE`, `MISE_STATE_DIR`, and `BUN_INSTALL_CACHE_DIR` in `agentEnv`
- [x] 3.7 A lever line in `harness/levers.go` for each new operation

## 4. Fork

- [x] 4.1 `c3po fork <session> <position>` through `internal/scout/scout.go` and `harness` help
- [x] 4.2 A Grok resume with `--fork-session` does not adopt the source worktree

## 5. Prompt and docs

- [x] 5.1 The three prompt sentences, the help, and the README lines

## 6. Check

- [x] 6.1 `env -u SQLX_ENGINE GOWORK=off go test ./harness/ ./pass/ ./internal/scout/`, with only the three known failures
- [x] 6.2 `c3po version bump minor`
