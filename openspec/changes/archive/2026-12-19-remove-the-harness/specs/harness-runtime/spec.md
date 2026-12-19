## REMOVED Requirements

### Requirement: A bare agent name is the launcher
**Reason**: The harness launcher is k2so.
**Migration**: Use `k2so claude`, `k2so codex`, and `k2so grok`. Bare names reach k2so after k2so is installed.

### Requirement: A start outside root is a managed, confined Session
**Reason**: The harness launcher is k2so.
**Migration**: Start agents with k2so.

### Requirement: The harness asks this repository's tesseract
**Reason**: The harness launcher is k2so.
**Migration**: k2so asks tesseract.

### Requirement: A child's own agent state is not its parent's grant
**Reason**: The harness launcher is k2so.
**Migration**: k2so keeps this rule.

### Requirement: watch reaches the broker
**Reason**: The harness broker is k2so.
**Migration**: Use `k2so harness watch`.

### Requirement: The broker applies the worktree's tesseract theme
**Reason**: The harness broker is k2so.
**Migration**: Use `k2so harness tesseract`.

### Requirement: A requester lands a committed task branch on the repo's checkout
**Reason**: The harness broker is k2so.
**Migration**: Use `k2so harness land`.

### Requirement: The broker reads 1Password for a Session
**Reason**: The harness broker is k2so.
**Migration**: k2so reads 1Password for a Session.

### Requirement: A confined Session saves its own login and cannot change its locked settings
**Reason**: The harness sandbox is k2so.
**Migration**: k2so keeps this rule.

### Requirement: A requester applies a task's finished patch in the task's worktree
**Reason**: The harness broker is k2so.
**Migration**: Use `k2so harness apply`.

### Requirement: A Session lists runs on its worktree's origin or a task repo
**Reason**: The harness broker is k2so.
**Migration**: Use `k2so harness`.

### Requirement: A confined Claude start never runs in bypassPermissions
**Reason**: The harness launcher is k2so.
**Migration**: k2so keeps this rule.

### Requirement: Inside a Session aws is the shim
**Reason**: The harness sandbox is k2so.
**Migration**: k2so keeps this rule.

### Requirement: The broker runs the operator's aws for a Session
**Reason**: The harness broker is k2so.
**Migration**: k2so keeps this rule.

### Requirement: A read-only agent command opens no Session
**Reason**: The harness launcher is k2so.
**Migration**: k2so keeps this rule.

### Requirement: The broker runs the operator's container CLIs
**Reason**: The harness broker is k2so.
**Migration**: k2so keeps this rule.

### Requirement: gh api runs a GET
**Reason**: The harness broker is k2so.
**Migration**: k2so keeps this rule.

### Requirement: c3po pass map names what each credential reaches
**Reason**: The harness prompt is k2so's. `c3po pass map` stays a tooling command.
**Migration**: k2so's prompt names `c3po pass map`.

### Requirement: A [[task]] repo takes a task from every agent
**Reason**: The harness broker is k2so.
**Migration**: Use `k2so harness task`.

### Requirement: A Session's environment names its directories
**Reason**: The harness sandbox is k2so.
**Migration**: k2so keeps this rule.

### Requirement: The home directory is searchable and Hidden paths stay hidden
**Reason**: The harness sandbox is k2so.
**Migration**: k2so keeps this rule.

### Requirement: A Session installs a clean pushed task checkout through the broker
**Reason**: The harness broker is k2so.
**Migration**: Use `k2so harness install`.

## ADDED Requirements

### Requirement: The harness is not a c3po command
`c3po harness`, `c3po claude`, `c3po codex`, `c3po grok`, and `c3po fork` SHALL be unknown commands. The harness is k2so. `c3po ast` SHALL still forward a sandbox write to the broker socket named by `C3PO_BROKER`.

#### Scenario: A harness command is unknown
- **WHEN** the operator runs `c3po harness`
- **THEN** the command SHALL exit 2
