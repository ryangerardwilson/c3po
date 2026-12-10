## ADDED Requirements

### Requirement: A refusal names what is missing and who fixes it
Every reason the broker gives for refusing `c3po harness send`, `inbox`, or `read` SHALL name what is missing and who fixes it, the operator with the command to run or the agent with what to change. A send to a session that is not a live managed session SHALL say `session <name> is not managed; the operator runs tesseract manage session <name>`. A send with no link SHALL name the `tesseract grant link` command that grants it. A send from a Session with no peer SHALL say why it has none and the operator command. The refusal SHALL stay the refused `message` Step with its guard and the `c3po: send refused:` line. No other error channel SHALL be added.

#### Scenario: A send to an unmanaged session
- **GIVEN** no managed session named `r2d2`
- **WHEN** an agent sends `r2d2 1` a report
- **THEN** the send SHALL be refused with `session r2d2 is not managed; the operator runs tesseract manage session r2d2`
- **AND** it SHALL be a refused `message` Step with the check `address`

#### Scenario: A send without a link names the grant
- **GIVEN** no link from abc 3's peer to xyz 1's peer
- **WHEN** abc 3's agent sends xyz 1 a report
- **THEN** the refusal SHALL name `tesseract grant link abc 3 xyz 1 report`
