## ADDED Requirements

### Requirement: An agent can save a Gmail draft
`c3po gmail <preset> draft` SHALL create one Gmail draft and SHALL NOT send it. Its words SHALL match send: `to`, `subject`, `body` or `body from <path>`, and optional `cc`, `bcc`, and `attach`. An alias and the signature SHALL be handled as send handles them. Stdout SHALL be `draft id=<id> message_id=<id> thread_id=<id>`. `preview draft` SHALL print `side_effects=none` and SHALL NOT create a draft. `draft in editor` SHALL exit 2. A failed create SHALL exit 1 and SHALL NOT print `draft id=`.

#### Scenario: A draft is saved and not sent
- **WHEN** the agent runs `c3po gmail <preset> draft to <alias> subject <subject> body <body>`
- **THEN** Gmail SHALL store one draft and SHALL NOT send a message
- **AND** stdout SHALL be `draft id=<id> message_id=<id> thread_id=<id>`

#### Scenario: Preview creates nothing
- **WHEN** the agent runs `c3po gmail <preset> preview draft to <alias> subject <subject> body <body>`
- **THEN** stdout SHALL contain `side_effects=none`
- **AND** no draft SHALL be created

#### Scenario: Editor mode is rejected
- **WHEN** the agent runs `c3po gmail <preset> draft in editor`
- **THEN** the command SHALL exit 2
- **AND** no draft SHALL be created
