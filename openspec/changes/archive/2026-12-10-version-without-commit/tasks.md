## 1. Version

- [x] 1.1 Make `String()` in `internal/version` and `ast/internal/version` return `Version` only
- [x] 1.2 Say in `ast/README.md` that `version` prints the semantic version and `version --json` carries the commit
- [x] 1.3 Run `c3po version bump major`

## 2. Spec

- [x] 2.1 Replace the `+<sha>` sentence in the version spec
- [x] 2.2 Validate with `openspec validate version-without-commit --strict`

## 3. Check

- [x] 3.1 Run `env -u SQLX_ENGINE GOWORK=off go test ./internal/version ./ast/internal/version ./ast/internal/cli ./harness`
