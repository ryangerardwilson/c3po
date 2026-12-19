# harness-runtime Specification

## Purpose
TBD - created by archiving change bare-agent-names-are-managed-sessions. Update Purpose after archive.
## Requirements
### Requirement: The harness is not a c3po command
`c3po harness`, `c3po claude`, `c3po codex`, `c3po grok`, and `c3po fork` SHALL be unknown commands. The harness is k2so. `c3po ast` SHALL still forward a sandbox write to the broker socket named by `C3PO_BROKER`.

#### Scenario: A harness command is unknown
- **WHEN** the operator runs `c3po harness`
- **THEN** the command SHALL exit 2

