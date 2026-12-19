## ADDED Requirements

### Requirement: A background Gmail run does not wait for a sign-in
When the database has no Gmail token and the leftover JSON token file exists, Gmail SHALL adopt that file. When a sign-in is still required and stdin is not a terminal, `c3po gmail` SHALL fail and SHALL NOT wait for a browser authorization. The same refusal SHALL apply to `c3po gcal`.

#### Scenario: A background tidy fails instead of waiting
- **GIVEN** a preset has no usable token
- **WHEN** `c3po gmail tidy` runs with stdin that is not a terminal
- **THEN** the command SHALL fail
- **AND** it SHALL NOT print a Google sign-in URL
