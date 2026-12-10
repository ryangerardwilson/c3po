## ADDED Requirements

### Requirement: A blocked agent files an intervention citing its refusal
`c3po harness intervene [--step <id>] <what> [--context <text>]` inside a Session SHALL record an `intervention` request that cites a refused Step of the requesting Session: the named one, or the Session's latest refused Step. A Step that is not a refused Step of that Session SHALL be refused, and with no refused Step nothing SHALL be filed. The requesting pane SHALL be marked through tesseract. The request SHALL be released or declined only by the operator, and a release SHALL record an `interventionist` run. `c3po harness root pending` SHALL show the cited Step's action, guard, and detail.

#### Scenario: The latest refusal is cited
- **GIVEN** the broker refused the Session's push with the guard `git`
- **WHEN** the agent runs `c3po harness intervene "let the broker push tags"`
- **THEN** an intervention request SHALL cite that Step
- **AND** `root pending` SHALL show the guard `git`

#### Scenario: Nothing to cite
- **GIVEN** a Session with no refused Step
- **WHEN** its agent runs `c3po harness intervene "x"`
- **THEN** nothing SHALL be filed
