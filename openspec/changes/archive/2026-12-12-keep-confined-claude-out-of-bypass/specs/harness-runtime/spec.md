## REMOVED Requirements

### Requirement: A headless Claude start runs without a person
**Reason**: It took the bypass away only from a headless start, so a bare interactive `claude` inherited `bypassPermissions` from the operator's settings and Claude refused it as uid 0.
**Migration**: The requirement "A confined Claude start never runs in bypassPermissions" covers every confined start and keeps the headless allow-list.

## ADDED Requirements

### Requirement: A confined Claude start never runs in bypassPermissions

When the broker starts the claude agent confined, as a launch, a child, a task, or an assignment runner, it SHALL prepare its arguments before any `--` before it confines the agent, whether or not they include `-p` or `--print`:

- It SHALL remove `--dangerously-skip-permissions`.
- It SHALL remove `--permission-mode bypassPermissions`, both the flag and the `bypassPermissions` value that belongs to it, and `--permission-mode=bypassPermissions`.
- When no other `--permission-mode` remains, it SHALL add one before any `--`: `--permission-mode default` when the arguments include neither `-p` nor `--print`, so the person at the keyboard gets Claude's own prompts, and `--permission-mode dontAsk` when they include `-p` or `--print`, so a tool that is not allowed fails closed instead of waiting for nobody. A mode the requester passed, other than `bypassPermissions`, such as `acceptEdits`, `plan`, or `default`, SHALL stay, and the broker SHALL NOT add a mode on top of it.
- When the arguments include `-p` or `--print`, for each of Bash, Read, Glob, and Grep that the arguments do not already allow through `--allowedTools` or `--allowed-tools`, it SHALL add it, as one `--allowedTools=<tools>` argument before any `--`. A tool with a rule, such as `Bash(git *)`, SHALL NOT count as allowing the whole tool. Edit, Write, and every other argument SHALL stay as the requester passed them.

Claude reads a permission mode from the operator's settings only when `--permission-mode` gives none, so the added mode is what keeps a `defaultMode` of `bypassPermissions` in `~/.claude/settings.json` from reaching a confined start. The broker SHALL NOT copy or rewrite that settings file, SHALL NOT set `CLAUDE_CONFIG_DIR`, and SHALL NOT write a settings file that contains `bypassPermissions`. The user namespace, the read-only mounts, the capability drop, and the Landlock policy SHALL be unchanged, and the agent SHALL stay uid 0 inside its namespace, so the worktree stays read-only and a repo edit goes through `c3po ast`.

The root session's unconfined agent SHALL get its arguments unchanged, with no permission mode added: its uid is the operator's real uid, and the settings bypass is wanted there. Codex and Grok arguments SHALL be unchanged.

The harness prompt SHALL say that Claude inside the harness does not run in `bypassPermissions`, because the process is uid 0 and the harness is the gate, and that a bare `claude` starts in `default` mode. It SHALL say that the harness allows a headless Claude task Bash so `c3po ast`, `c3po harness`, and `aws` run, and that the sandbox and the broker decide what those commands may do. It SHALL say that a task does not read another session's scratch, that it copies an object it needs with `aws s3 sync` into its own scratch, and that it learns the profile names with `aws configure list-profiles`.

#### Scenario: A bare claude starts in default mode

- **GIVEN** the operator's `~/.claude/settings.json` has `permissions.defaultMode` set to `bypassPermissions`
- **WHEN** the operator types `claude` with no arguments in a managed tmux session
- **THEN** Claude's arguments SHALL NOT include `--dangerously-skip-permissions` or `bypassPermissions`
- **AND** they SHALL include `--permission-mode default` after the harness prompt
- **AND** Claude SHALL start instead of refusing the bypass as uid 0

#### Scenario: A headless task drops the bypass and fails closed

- **GIVEN** a Session that asks for a task with `claude -- -p "map the export" --dangerously-skip-permissions --permission-mode bypassPermissions`
- **WHEN** the broker starts the task's Claude
- **THEN** Claude's arguments SHALL NOT include `--dangerously-skip-permissions` or `bypassPermissions`
- **AND** they SHALL allow Bash, Read, Glob, and Grep
- **AND** they SHALL include `--permission-mode dontAsk`
- **AND** `-p "map the export"` SHALL be passed unchanged

#### Scenario: A requester's own permission mode is kept

- **WHEN** a confined Claude start, interactive or headless, passes `--permission-mode acceptEdits`
- **THEN** its arguments SHALL keep `--permission-mode acceptEdits`
- **AND** the broker SHALL NOT add `--permission-mode default` or `--permission-mode dontAsk`

#### Scenario: A requester's own allowed tools are kept

- **WHEN** a headless Claude start passes `--allowedTools Bash,Edit`
- **THEN** its arguments SHALL keep `--allowedTools Bash,Edit`
- **AND** the broker SHALL add only Read, Glob, and Grep

#### Scenario: The root session's Claude keeps the operator's settings

- **WHEN** the root session runs its Claude unconfined
- **THEN** Claude SHALL get its arguments unchanged after the root prompt, with no `--permission-mode` added

#### Scenario: Codex and Grok are unchanged

- **WHEN** the broker starts Codex or Grok confined
- **THEN** the agent SHALL get its arguments unchanged after the harness prompt, including `--dangerously-skip-permissions` or `--permission-mode bypassPermissions` when the requester passed them

#### Scenario: The sandbox still bounds a headless task

- **WHEN** a headless Claude task tries to read a path the sandbox hides, such as `~/.aws` or an SSH key
- **THEN** the read SHALL fail
- **AND** an `aws s3 sync` from an `s3://` source into the task's own scratch SHALL go to the broker

#### Scenario: The prompt names the confined-Claude rule

- **WHEN** any harnessed agent starts
- **THEN** its prompt SHALL say that Claude inside the harness does not run in `bypassPermissions` because the process is uid 0 and the harness is the gate, and that a bare `claude` starts in `default` mode
- **AND** it SHALL say that the harness allows a headless task Bash, that a task copies an object with `aws s3 sync` into its own scratch, and that `aws configure list-profiles` names the profiles
