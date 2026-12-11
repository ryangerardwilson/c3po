## 1. Theme apply

- [x] 1.1 Apply the worktree's `theme/` in the broker in the same request, with the diff and backup kept as before and no operator apply line
- [x] 1.2 Put back every file a failed apply touched, and say the previous theme is left
- [x] 1.3 Refuse an old theme stage in `c3po harness tesseract apply`
- [x] 1.4 Say so in the harness and launch help and the README

## 2. Check

- [x] 2.1 Cover the apply, a failed apply, and a desktop stage that still waits in `harness/theme_test.go`
- [x] 2.2 Validate with `openspec validate apply-the-session-theme --strict`
- [x] 2.3 Run `env -u SQLX_ENGINE GOWORK=off go test ./harness ./internal/version ./ast/internal/version`
- [x] 2.4 Run `c3po version bump major`
