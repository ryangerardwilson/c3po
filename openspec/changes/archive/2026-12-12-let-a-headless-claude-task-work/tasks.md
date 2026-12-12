## 1. Headless Claude

- [x] 1.1 In `runAgent`, for the claude profile with `-p` or `--print` before any `--`, remove `--dangerously-skip-permissions` and `--permission-mode bypassPermissions` and add the missing ones of Bash, Read, Glob, and Grep to `--allowedTools`
- [x] 1.2 Leave an interactive Claude, Codex, and Grok arguments unchanged
- [x] 1.3 Add the headless sentence to the harness prompt and the launcher help

## 2. Check

- [x] 2.1 Cover a headless task start, an interactive start, and a task that still cannot read a hidden path, with a fake `claude` that prints its arguments, in `harness/launch_test.go`
- [x] 2.2 Validate with `openspec validate let-a-headless-claude-task-work --strict`
- [x] 2.3 Run `env -u SQLX_ENGINE GOWORK=off go test ./...`
- [x] 2.4 Run `c3po version bump minor`
