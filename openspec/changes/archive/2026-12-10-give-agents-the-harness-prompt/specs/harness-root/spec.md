## ADDED Requirements

### Requirement: A root agent is told what root is
Every root run, from `c3po harness root start` or from a released request, SHALL start with a prompt saying that root is the operator's own agent in the root session, outside the harness sandbox and started only by the operator, that other root peers may be running in the other root panes, and that nothing reaches it with `c3po harness send`.

#### Scenario: The operator starts root
- **WHEN** the operator runs `c3po harness root start` in a root pane
- **THEN** the root agent's first prompt SHALL say what root is, that other root peers may exist, and that `c3po harness send` does not reach it

### Requirement: Root takes no question
No command SHALL send a message or a question to a root peer or carry an answer from root into a peer's inbox. When the operator wants root to do something, the agent SHALL file `c3po harness jfdi`, which runs nothing until the operator's key releases it.

#### Scenario: An agent wants to ask root
- **GIVEN** an agent with a question for root
- **WHEN** it looks for a route
- **THEN** the only route SHALL be a jfdi request the operator releases
