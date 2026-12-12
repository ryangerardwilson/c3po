## ADDED Requirements

### Requirement: A headless Claude start runs without a person

When the broker starts the claude agent, as a launch, a child, a task, or an assignment runner, and its arguments before any `--` include `-p` or `--print`, the broker SHALL prepare those arguments before it confines the agent:

- It SHALL remove `--dangerously-skip-permissions`.
- It SHALL remove `--permission-mode bypassPermissions`, both the flag and the `bypassPermissions` value that belongs to it, and `--permission-mode=bypassPermissions`. Another permission mode SHALL stay.
- For each of Bash, Read, Glob, and Grep that the arguments do not already allow through `--allowedTools` or `--allowed-tools`, it SHALL add it, as one `--allowedTools=<tools>` argument before any `--`. A tool with a rule, such as `Bash(git *)`, SHALL NOT count as allowing the whole tool. Edit, Write, and every other argument SHALL stay as the requester passed them.

The broker SHALL NOT set `CLAUDE_CONFIG_DIR` to a settings file for this, and SHALL NOT write a settings file that contains `bypassPermissions`. The user namespace, the read-only mounts, the capability drop, and the Landlock policy SHALL be unchanged, and the agent SHALL stay uid 0 inside its namespace, so the worktree stays read-only and a repo edit goes through `c3po ast`.

A claude start whose arguments do not include `-p` or `--print` before any `--` SHALL get its arguments unchanged. Codex and Grok arguments SHALL be unchanged.

The harness prompt SHALL say that a headless Claude task does not pass `--dangerously-skip-permissions` or `--permission-mode bypassPermissions`, that the harness allows Bash so `c3po ast`, `c3po harness`, and `aws` run, and that the sandbox and the broker decide what those commands may do. It SHALL say that a task does not read another session's scratch, that it copies an object it needs with `aws s3 sync` into its own scratch, and that it learns the profile names with `aws configure list-profiles`.

#### Scenario: A headless task drops the bypass and allows the shell

- **GIVEN** a Session that asks for a task with `claude -- -p "map the export" --dangerously-skip-permissions --permission-mode bypassPermissions`
- **WHEN** the broker starts the task's Claude
- **THEN** Claude's arguments SHALL NOT include `--dangerously-skip-permissions`, `--permission-mode`, or `bypassPermissions`
- **AND** they SHALL allow Bash, Read, Glob, and Grep
- **AND** `-p "map the export"` SHALL be passed unchanged

#### Scenario: A requester's own allowed tools are kept

- **WHEN** a headless Claude start passes `--allowedTools Bash,Edit`
- **THEN** its arguments SHALL keep `--allowedTools Bash,Edit`
- **AND** the broker SHALL add only Read, Glob, and Grep

#### Scenario: An interactive Claude is unchanged

- **WHEN** the broker starts Claude with arguments that include neither `-p` nor `--print`
- **THEN** Claude SHALL get those arguments unchanged after the harness prompt

#### Scenario: The sandbox still bounds a headless task

- **WHEN** a headless Claude task tries to read a path the sandbox hides, such as `~/.aws` or an SSH key
- **THEN** the read SHALL fail
- **AND** an `aws s3 sync` from an `s3://` source into the task's own scratch SHALL go to the broker

#### Scenario: The prompt names the headless rule

- **WHEN** any harnessed agent starts
- **THEN** its prompt SHALL say that a headless Claude task does not pass `--dangerously-skip-permissions` or `--permission-mode bypassPermissions`, that the harness allows Bash, that a task copies an object with `aws s3 sync` into its own scratch, and that `aws configure list-profiles` names the profiles
