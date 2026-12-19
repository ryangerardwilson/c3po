# harness-root Specification

## Purpose
TBD - created by archiving change add-harness-root-and-jfdi. Update Purpose after archive.
## Requirements
### Requirement: Root launch is not a c3po command
A bare `claude`, `codex`, or `grok` in the root session SHALL NOT be started by c3po. The harness is k2so.

#### Scenario: c3po does not start a root agent
- **WHEN** the operator runs `c3po grok`
- **THEN** the command SHALL exit 2

