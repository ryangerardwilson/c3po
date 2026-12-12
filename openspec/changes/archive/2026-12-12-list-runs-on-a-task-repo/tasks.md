## 1. Broker

- [x] 1.1 Let `run list` and `pr list` carry `-R`/`--repo`, resolved by `ghRepo` and passed as `--repo <origin>`
- [x] 1.2 Accept `--workflow`, `--branch`, and `--commit` on `run list` only, each once with a checked value, and pass them after `--repo` and `--limit`
- [x] 1.3 Say so in the harness help, the launcher help, the README, and one sentence of the harness prompt

## 2. Check

- [x] 2.1 Cover in `harness/gh_test.go` with a fake gh: a `[[task]]` origin listed with the broker's `--repo`, another slug refused with gh not started, a list without `-R` unchanged, the filters forwarded, and a bad commit or an unknown flag refused
- [x] 2.2 Validate with `openspec validate list-runs-on-a-task-repo --strict`
- [x] 2.3 Run `env -u SQLX_ENGINE GOWORK=off go test ./...`
- [x] 2.4 Run `c3po version bump minor`
