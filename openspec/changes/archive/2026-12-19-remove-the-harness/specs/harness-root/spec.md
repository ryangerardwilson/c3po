## REMOVED Requirements

### Requirement: Every broker operation names its lever
**Reason**: The harness broker is k2so.
**Migration**: k2so keeps the lever table.

### Requirement: A root agent is told what root is
**Reason**: The harness launcher is k2so.
**Migration**: k2so gives the root prompt.

### Requirement: Root takes no question
**Reason**: The harness is k2so.
**Migration**: k2so keeps this rule.

### Requirement: An agent started in the root session is recorded and unconfined
**Reason**: The harness launcher is k2so.
**Migration**: Bare names in a root pane start through k2so.

## ADDED Requirements

### Requirement: Root launch is not a c3po command
A bare `claude`, `codex`, or `grok` in the root session SHALL NOT be started by c3po. The harness is k2so.

#### Scenario: c3po does not start a root agent
- **WHEN** the operator runs `c3po grok`
- **THEN** the command SHALL exit 2
