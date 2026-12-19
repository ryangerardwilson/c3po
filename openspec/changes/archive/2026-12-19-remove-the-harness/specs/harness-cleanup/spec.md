## REMOVED Requirements

### Requirement: Defunct harness directories are swept when a Session starts
**Reason**: Session directories live under k2so.
**Migration**: k2so sweeps `$XDG_STATE_HOME/k2so/harness`.

## ADDED Requirements

### Requirement: Harness directories are not swept by c3po
c3po SHALL NOT sweep harness session directories. k2so owns that sweep.

#### Scenario: c3po has no harness sweep command
- **WHEN** the operator runs `c3po harness`
- **THEN** the command SHALL exit 2
