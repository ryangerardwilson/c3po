## 1. Check

- [x] 1.1 Refuse a dirty tree and a HEAD not on its upstream in `version.Check` with pending false, with a message that says to commit and push
- [x] 1.2 Keep the tag and HEAD^ rules, and leave pending true unchanged
- [x] 1.3 Change the `install.sh` refusal message so it does not send the agent to a bump
- [x] 1.4 Run `c3po version bump minor`

## 2. Spec

- [x] 2.1 Replace the version check requirement and say what install.sh refuses
- [x] 2.2 Validate with `openspec validate refuse-an-unpushed-install --strict`

## 3. Check

- [x] 3.1 Add temp-repo tests: a dirty tree is refused, a clean commit off the upstream is refused, a pushed commit that bumped passes, and pending ignores the upstream
- [x] 3.2 Run `env -u SQLX_ENGINE GOWORK=off go test ./internal/version ./ast/internal/version ./internal/scout`
