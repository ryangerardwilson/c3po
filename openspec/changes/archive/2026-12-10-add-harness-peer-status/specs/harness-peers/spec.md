## ADDED Requirements

### Requirement: c3po answers for every open peer
`c3po harness peer status [--json]` SHALL print, for each open peer, its id, its kind, its open Session and agent when it has one, the number of messages to it that are unread, and the number of its running assignments. The counts SHALL be derived from the messages, receipts, assignments, and Sessions and SHALL NOT be stored. It SHALL refuse inside a Session.

#### Scenario: Counts follow the inbox and the task
- **GIVEN** peer p2 received one unread report and one task whose child is running
- **WHEN** tesseract runs `c3po harness peer status --json`
- **THEN** p2's row SHALL show `unread` 2 and `assignments` 1
- **AND** after p2 reads both and the child closes, they SHALL be 0
