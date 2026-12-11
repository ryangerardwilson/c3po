## 1. Broker read

- [x] 1.1 Write a `nebula` shim into each Session's bin that runs `c3po harness nebula`: `crypt` goes to the broker inside a Session, everything else execs the real nebula past the shims
- [x] 1.2 Add the broker operation `crypt`: run `nebula crypt` outside the sandbox with the operator's environment and return its stdout and exit status, without a token export line
- [x] 1.3 Refuse create, put, delete, copy, `--create`, `--edit`, `--delete`, `--template`, and a read naming the token, without starting nebula, as a refused run Step
- [x] 1.4 Record a read as an executed run Step with a verified lever and the command, never the secret; name the lever in `opLevers`
- [x] 1.5 Say so in the harness help, the launcher help, and one sentence of the harness prompt

## 2. Check

- [x] 2.1 Cover `c3po pass Wiom GENIE_QA_ADMIN_API_TOKEN` and `nebula crypt load Wiom` in a Session with a fake nebula, the hidden token file, the refused writes with no child process, and the passthrough in `harness/crypt_test.go`
- [x] 2.2 Validate with `openspec validate broker-reads-1password --strict`
- [x] 2.3 Run `env -u SQLX_ENGINE GOWORK=off go test ./harness ./pass/... ./internal/version ./ast/internal/version`
- [x] 2.4 Run `c3po version bump minor`
