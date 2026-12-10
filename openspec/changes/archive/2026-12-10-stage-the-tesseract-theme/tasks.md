## 1. Theme stage

- [x] 1.1 Add `apply theme` to the default `[tesseract] stage` list
- [x] 1.2 Stage the worktree's `theme/` in the deploy directory with a diff, backups, and a hash over every staged file
- [x] 1.3 Check that hash in `c3po harness tesseract apply` before anything runs, and consume the staged copy after a successful apply
- [x] 1.4 Say so in the harness and launch help

## 2. Watch

- [x] 2.1 Send `watch` to the broker from `Run`

## 3. Check

- [x] 3.1 Validate with `openspec validate stage-the-tesseract-theme --strict`
- [x] 3.2 Run `env -u SQLX_ENGINE GOWORK=off go test ./harness ./internal/version ./ast/internal/version`
- [x] 3.3 Run `c3po version bump minor`
