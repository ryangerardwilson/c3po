## 1. Install

- [x] 1.1 Add `c3po harness install [--session <id>]` and its broker operation, refusing a stranger, a read-only Session, a repo that is not listed under `[[task]]`, a missing `install.sh`, a dirty checkout, and a checkout whose `HEAD` is not `origin/main`
- [x] 1.2 Run that checkout's `install.sh from <checkout>` outside the sandbox as the operator, with systemd activation and the login theme skipped, and print the installed version
- [x] 1.3 Record the install as a run Step with a reversible lever, and add the operation to `opLevers`
- [x] 1.4 Skip mise shims and mise wrappers when the launcher chooses an agent binary
- [x] 1.5 Accept a regular diff in the requester's scratch as well as in the task's scratch
- [x] 1.6 Add the prompt sentence, the help text, and the README line

## 2. Check

- [x] 2.1 Cover the install, each refusal, the mise skip, and the requester-scratch apply in harness tests
- [x] 2.2 Validate with `openspec validate broker-install-a-pushed-checkout --strict`
- [x] 2.3 Run `env -u SQLX_ENGINE GOWORK=off go test ./harness/...`
- [x] 2.4 Run `c3po version bump minor`
