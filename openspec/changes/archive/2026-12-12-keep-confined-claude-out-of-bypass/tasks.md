## 1. Confined Claude

- [x] 1.1 In `runAgent`, for every claude start, remove `--dangerously-skip-permissions` and `--permission-mode bypassPermissions` in both spellings
- [x] 1.2 When no other `--permission-mode` remains, add `--permission-mode default` to an interactive start and `--permission-mode dontAsk` to a headless one; keep the headless Bash, Read, Glob, and Grep allow-list
- [x] 1.3 Leave Codex, Grok, and the unconfined root path unchanged
- [x] 1.4 Replace the headless prompt sentence with the confined-Claude one, keep the scratch and `aws configure list-profiles` sentence, and update the launcher help

## 2. Check

- [x] 2.1 Cover a bare `claude`, a headless start with the bypass, a kept `acceptEdits`, and Codex and Grok, with a fake `claude` that prints its arguments, in `harness/launch_test.go`
- [x] 2.2 Validate with `openspec validate keep-confined-claude-out-of-bypass --strict`
- [x] 2.3 Run `env -u SQLX_ENGINE GOWORK=off go test ./...`
- [x] 2.4 Run `c3po version bump patch`
