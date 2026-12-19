# harness-cleanup Specification

## Purpose
Define how the harness removes ended, unused directories under its own root while keeping live work.
## Requirements
### Requirement: Harness directories are not swept by c3po
c3po SHALL NOT sweep harness session directories. k2so owns that sweep.

#### Scenario: c3po has no harness sweep command
- **WHEN** the operator runs `c3po harness`
- **THEN** the command SHALL exit 2

