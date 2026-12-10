## Decisions

- **ISO weeks in Go.** A run's week is `time.Unix(started_at).UTC().ISOWeek()`, written `YYYY-Www`, so the report does not depend on the sqlite build's `strftime` week codes.
- **A guard is the refused Check's name** on the Step an intervention cites. A repeat is a guard cited by two or more interventions: the first fix did not hold, or the guard keeps blocking work.
- **Unexplained** is every jfdi run with no `explained_by`, operator-started ones included.
- **Derived, never stored**, like every other count in the harness.
