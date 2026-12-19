## REMOVED Requirements

### Requirement: A peer is a stable id owned by c3po
**Reason**: Peers are owned by k2so.
**Migration**: Use `k2so harness peer`.

### Requirement: A top-level Session records its peer
**Reason**: The harness is k2so.
**Migration**: k2so records the peer.

### Requirement: The peer migration keeps every Session
**Reason**: The harness schema stays in the c3po sqlite file, and k2so applies it.
**Migration**: k2so keeps the rows.

### Requirement: A link is the operator's permission to message
**Reason**: The harness is k2so.
**Migration**: Use `k2so harness link`.

### Requirement: A report waits in the inbox
**Reason**: The harness is k2so.
**Migration**: Use `k2so harness send` and `inbox`.

### Requirement: A task runs in a child Session under the recipient
**Reason**: The harness is k2so.
**Migration**: Use `k2so harness send`.

### Requirement: A finished task replies to the sender
**Reason**: The harness is k2so.
**Migration**: k2so keeps this rule.

### Requirement: A task child sends no task
**Reason**: The harness is k2so.
**Migration**: k2so keeps this rule.

### Requirement: c3po answers for every open peer
**Reason**: k2so answers for every open peer.
**Migration**: Use `k2so harness peer status`.

### Requirement: Each Session records its harness version
**Reason**: The harness is k2so.
**Migration**: k2so records its version.

### Requirement: An agent asks who it is
**Reason**: The harness is k2so.
**Migration**: Use `k2so harness whoami`.

### Requirement: An agent lists the addresses it may send to
**Reason**: The harness is k2so.
**Migration**: Use `k2so harness links`.

### Requirement: A refusal names what is missing and who fixes it
**Reason**: The harness is k2so.
**Migration**: k2so keeps this rule.

### Requirement: The launcher gives every harnessed agent the harness prompt
**Reason**: The harness launcher is k2so.
**Migration**: k2so gives the prompt.

### Requirement: The store is the one source of a Session's peer
**Reason**: The harness is k2so.
**Migration**: k2so keeps this rule.

### Requirement: A Grok task child starts in a trusted folder
**Reason**: The harness is k2so.
**Migration**: k2so keeps this rule.

### Requirement: A sender sees how its tasks are doing
**Reason**: The harness is k2so.
**Migration**: Use `k2so harness tasks`.

### Requirement: A task that did no work reports its failure
**Reason**: The harness is k2so.
**Migration**: k2so keeps this rule.

### Requirement: The broker reaps the task runner
**Reason**: The harness is k2so.
**Migration**: k2so keeps this rule.

### Requirement: An ask is answered by the pane it names
**Reason**: The harness is k2so.
**Migration**: Use `k2so harness send` and `reply`.

### Requirement: The asked peer answers with c3po harness reply
**Reason**: The harness is k2so.
**Migration**: Use `k2so harness reply`.

### Requirement: The ask migration keeps every link and message
**Reason**: The harness schema stays in the c3po sqlite file, and k2so applies it.
**Migration**: k2so keeps the rows.

### Requirement: Agents start each other as confined children
**Reason**: The harness launcher is k2so.
**Migration**: k2so keeps this rule.

### Requirement: c3po fork forks a peer's agent into this pane
**Reason**: Fork is a k2so command.
**Migration**: Use `k2so fork`.

## ADDED Requirements

### Requirement: Peers are not a c3po command
`c3po harness peer`, `c3po harness send`, and `c3po fork` SHALL be unknown commands. Peers, links, and messages are k2so.

#### Scenario: A peer command is unknown
- **WHEN** the operator runs `c3po harness peer list`
- **THEN** the command SHALL exit 2
