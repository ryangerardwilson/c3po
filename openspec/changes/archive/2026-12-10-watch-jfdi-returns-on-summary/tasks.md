## 1. Watch

- [x] 1.1 Return from `watchJFDI` when the run's summary file has a non-blank first line, printing it after the status line
- [x] 1.2 Leave `ended_at`, the request's resolution, and the repos to `endRootRun`
- [x] 1.3 Change prompt rule 5 and the README to match the watch
- [x] 1.4 Run `c3po version bump minor`

## 2. Spec

- [x] 2.1 Add the watch's return condition to `harness-root`
- [x] 2.2 Validate with `openspec validate watch-jfdi-returns-on-summary --strict`

## 3. Check

- [x] 3.1 Run `env -u SQLX_ENGINE GOWORK=off go test ./...`
