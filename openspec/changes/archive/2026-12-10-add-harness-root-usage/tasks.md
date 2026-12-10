## 1. Report

- [x] 1.1 `c3po harness root usage [--json]`: runs per ISO week by mode, unexplained jfdi runs, interventions per guard with repeats

## 2. Check

- [x] 2.1 Test across two weeks with an explained and an unexplained jfdi run and two interventions on one guard (`env -u SQLX_ENGINE GOWORK=off go test ./harness/`)
- [x] 2.2 `openspec validate add-harness-root-usage --strict --no-interactive`
