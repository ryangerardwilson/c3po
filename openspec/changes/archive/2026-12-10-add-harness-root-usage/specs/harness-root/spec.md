## ADDED Requirements

### Requirement: The operator sees root shrink
`c3po harness root usage [--json]` SHALL print, for each ISO week with a root run, the number of interventionist runs and of jfdi runs started that week; the jfdi runs that are unexplained; and, for each guard whose refusal an intervention cited, how many interventions cited it, marking two or more as a repeat. Every number SHALL be derived and SHALL NOT be stored. It SHALL refuse inside a Session.

#### Scenario: Two weeks of root
- **GIVEN** week 49 had one interventionist and two jfdi runs, one explained, and week 50 had one jfdi run
- **WHEN** the operator runs `c3po harness root usage`
- **THEN** it SHALL show week 49 with 1 interventionist and 2 jfdi, and week 50 with 0 and 1
- **AND** it SHALL list the two unexplained jfdi runs

#### Scenario: A repeat intervention
- **GIVEN** two interventions cited refusals by the guard `git`
- **WHEN** the operator runs `c3po harness root usage`
- **THEN** `git` SHALL show 2 interventions and be marked a repeat
