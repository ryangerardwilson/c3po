## 1. Request

- [x] 1.1 `c3po harness intervene [--step <id>] <what> [--context <text>]`, citing a refused Step of the Session
- [x] 1.2 The pending list shows the refused Step's action, guard, and detail

## 2. Check

- [x] 2.1 Tests: an intervention cites the latest refused Step; another Session's Step and an executed Step are refused; with no refused Step nothing is filed (`env -u SQLX_ENGINE GOWORK=off go test ./harness/`)
- [x] 2.2 `openspec validate add-harness-intervention-requests --strict --no-interactive`
