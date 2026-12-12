## 1. Seal

- [x] 1.1 Start `c3po __confine` in a new user namespace that maps the operator's uid and gid to 0, from the broker's confined command and the interventionist's
- [x] 1.2 In `c3po __confine`, unshare a mount namespace, make `/` private, and bind each existing locked path read-only after resolving symlinks; refuse the start when a step fails
- [x] 1.3 Drop permitted, effective, inheritable, ambient, and bounding capabilities in Go before Landlock and exec
- [x] 1.4 Grant full write on each writable root in the Landlock rules, locked paths included
- [x] 1.5 Describe the seal in the README

## 2. Check

- [x] 2.1 Cover a Grok login with both credential files absent, the locked settings, skills, and rename, `unshare --mount`, a read-write remount, and the operator's copy, in `harness/trust_test.go`
- [x] 2.2 Cover a Claude Session with the same seal in `harness/seal_test.go`
- [x] 2.3 Validate with `openspec validate save-an-agent-login-in-a-session --strict`
- [x] 2.4 Run `env -u SQLX_ENGINE GOWORK=off go test ./harness/...`
