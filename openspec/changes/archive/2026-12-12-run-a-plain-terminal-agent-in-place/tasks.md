## 1. Start

- [x] 1.1 In `Launcher.Start`, run `Launch` in this process when it is outside tmux, and stop calling `tesseract start session`
- [x] 1.2 Remove the launcher's `Attach` field and the help and README text about becoming a tmux client

## 2. Check

- [x] 2.1 Replace the outside-tmux test in `harness/start_test.go`: no `start session`, the agent runs confined, no session name is left behind, and a pipe does the same
- [x] 2.2 Validate with `openspec validate run-a-plain-terminal-agent-in-place --strict`
- [x] 2.3 Run `env -u SQLX_ENGINE GOWORK=off go test ./harness/...`
