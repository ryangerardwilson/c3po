## REMOVED Requirements

### Requirement: The broker stages the worktree's tesseract theme
**Reason**: A theme is only copied files and a background reload, so the broker applies it in the same request instead of staging it for the operator.
**Migration**: Run `tesseract apply theme` in the Session again. It writes the installed theme itself. `c3po harness tesseract apply` refuses a theme stage left by an older c3po.

## ADDED Requirements

### Requirement: The broker applies the worktree's tesseract theme

`apply theme` SHALL be in the default `[tesseract] stage` list, so `tesseract apply theme` inside a Session SHALL go to the broker and SHALL NOT run in the sandbox. The broker MUST refuse it with any further argument, and MUST refuse it when the worktree has no `theme/` directory holding `colors.toml`, or when `theme/` holds a symlink or any file that is not regular. Otherwise it SHALL copy the worktree's `theme/`, without `.git`, into the Session's deploy directory, each file 0755 when it was executable and 0644 otherwise. It SHALL write a diff from `~/.config/omarchy/themes/tesseract` to the copy, and SHALL keep a copy of that directory and of `~/.local/state/omarchy/current/theme` unless one is already kept. Then, in the same request, it SHALL run `tesseract apply theme <that copy>` outside the sandbox with the operator's environment in the home directory, so the bytes written are the ones the agent edited and never the main checkout's. It SHALL print what was written and where the backup is kept. It SHALL NOT print an operator apply line or copy one to the clipboard, and SHALL NOT stage or replace a stage. The run Step SHALL record a sha256 over the argv and the path, mode, and sha256 of every copied file. When the apply fails, the broker SHALL put back every file of the theme under both installed themes as it was before the apply, and SHALL say that the previous theme is left. The copy SHALL be removed afterward.

Every other staged command, including the desktop, launcher, and `gh` stages, SHALL still wait for the operator. `c3po harness tesseract apply` SHALL still refuse inside a Session, and SHALL refuse a staged `apply theme` left by an older c3po.

#### Scenario: A theme edit is applied from the worktree

- **GIVEN** an agent in a Session changed `theme/alacritty.toml` in its worktree
- **WHEN** it runs `tesseract apply theme`
- **THEN** `tesseract apply theme <copy>` SHALL run outside the sandbox with the operator's environment
- **AND** both installed themes SHALL hold the edited bytes
- **AND** the deploy directory SHALL hold a diff and a copy of both themes as they were
- **AND** no operator apply line SHALL be printed

#### Scenario: A failed apply leaves the previous theme

- **GIVEN** `tesseract apply theme` fails after writing the installed theme
- **WHEN** the broker sees the failure
- **THEN** both installed themes SHALL be as they were before the apply
- **AND** the broker SHALL say that the previous theme is left

#### Scenario: A desktop stage still waits

- **GIVEN** an agent in a Session staged `tesseract apply desktop`
- **WHEN** it runs `tesseract apply theme`, and then `c3po harness tesseract apply` with the desktop hash
- **THEN** the desktop stage SHALL be unchanged
- **AND** the apply inside the Session SHALL be refused

#### Scenario: The agent names a directory

- **WHEN** an agent runs `tesseract apply theme /etc`
- **THEN** the broker SHALL refuse it and write nothing
