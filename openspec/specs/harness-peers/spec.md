# harness-peers Specification

## Purpose
TBD - created by archiving change add-harness-peers. Update Purpose after archive.
## Requirements
### Requirement: Peers are not a c3po command
`c3po harness peer`, `c3po harness send`, and `c3po fork` SHALL be unknown commands. Peers, links, and messages are k2so.

#### Scenario: A peer command is unknown
- **WHEN** the operator runs `c3po harness peer list`
- **THEN** the command SHALL exit 2

