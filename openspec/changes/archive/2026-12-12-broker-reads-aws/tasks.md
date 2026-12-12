## 1. Broker read

- [x] 1.1 Write an `aws` shim into each Session's bin that runs `c3po harness aws`: inside a Session it asks the broker, outside one it execs the real aws past the shims
- [x] 1.2 Add the broker operation `aws`: run the real aws with the operator's environment and home under a fence that writes only the Session's scratch, build, worktree, and `~/.aws`, and return its output and exit status
- [x] 1.3 Refuse login, logout, configure other than list-profiles, sso, history, an account change, a credential-issuing operation, `--endpoint-url`, `--debug`, an upload, and a local path outside the Session's writable directories, without starting aws, as a refused run Step with the guard `aws`
- [x] 1.4 Strip the AWS credential variables from every Session's environment
- [x] 1.5 Record a read as an executed run Step with a verified lever; name the lever in `opLevers`
- [x] 1.6 Say so in the harness help and one sentence of the harness prompt

## 2. Check

- [x] 2.1 Cover a read through a fake aws and a temp home, the hidden `~/.aws`, a refused `aws login` with no child process, a refused local path, the fence, and the stripped environment in `harness/aws_test.go`
- [x] 2.2 Validate with `openspec validate broker-reads-aws --strict`
- [x] 2.3 Run `env -u SQLX_ENGINE GOWORK=off go test ./...`
- [x] 2.4 Run `c3po version bump minor`
