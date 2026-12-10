## ADDED Requirements

### Requirement: The filing agent's watch returns on the root agent's summary
`c3po harness watch jfdi <request>` SHALL return 0 when the request is `declined` or `abandoned`, when the run has ended, or when the run's summary file exists and its first line is not blank. A missing or blank summary file SHALL NOT count as a summary. On a summary before the run has ended, the watch SHALL print the request's status line and then `summary: <line>`, and SHALL print `jfdi <request> ended, root run <run>` only once the run has ended. The watch SHALL NOT end the run, resolve the request, or record repositories; those SHALL still happen when the root agent's process exits. A `released` request with no summary SHALL be watched until the deadline.

#### Scenario: A summary while the pane is open
- **GIVEN** a released jfdi whose root agent wrote one line to `$C3PO_ROOT_SUMMARY` and is still running
- **WHEN** the filing agent runs `c3po harness watch jfdi <request>`
- **THEN** it SHALL exit 0 and print `summary: <line>`
- **AND** the request SHALL stay `released` and the run SHALL not be ended

#### Scenario: Released with no summary
- **GIVEN** a released jfdi with no summary file, or a blank one
- **WHEN** the filing agent watches it
- **THEN** the watch SHALL keep looking until the deadline and then exit non-zero saying the request is still `released`

#### Scenario: The run ends
- **WHEN** the root agent's process exits
- **THEN** the watch SHALL print `jfdi <request> ended, root run <run>` with the summary
