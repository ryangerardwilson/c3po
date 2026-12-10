## MODIFIED Requirements

### Requirement: Root takes no question
No command SHALL send a message, a question, or an ask to a root peer or carry an answer from root into a peer's inbox. An ask to a root peer SHALL be refused, and no ask link SHALL have a root peer on either end. A peer's ask is answered by that pane's own confined agent and SHALL NOT be a route to root. When the operator wants root to do something, the agent SHALL file `c3po harness jfdi`, which runs nothing until the operator's key releases it, and when the harness refuses the agent, it SHALL file `c3po harness intervene`.

#### Scenario: An agent wants to ask root
- **GIVEN** an agent with a question for root
- **WHEN** it looks for a route
- **THEN** the only route SHALL be a jfdi request the operator releases

#### Scenario: An ask sent to root
- **WHEN** an agent runs `c3po harness send root 1 ask`
- **THEN** the send SHALL be refused and nothing SHALL reach root
