## MODIFIED Requirements

### Requirement: A screen can resume
Each screen `cyclotree`, `l`, `o`, `tunnel`, `pass`, `deport`, `xl`, `looptab`, `nlp`, and `slack` SHALL store its place in the sqlx database `c3po` when it is opened on a terminal or with `--resume <id>`. The place SHALL be one row in `tui_session` keyed by the session id, holding the screen, the workspace directory, and the cursor or path the operator had open. It MUST NOT include a pass secret. While the screen runs, one row in `tui_active` keyed by that session id SHALL hold only the process id and its start time; it SHALL NOT repeat the screen or the workspace. That row SHALL be deleted with its session. `--resume <id>` SHALL restore that place. A pipe with no `--resume` id SHALL NOT write a session. Closing the screen SHALL drop the active row and SHALL keep the stored place. A missing id, a bad id, or `--resume` given twice SHALL fail without opening the screen.

#### Scenario: Resume returns to the stored place

- **GIVEN** screen `o` stored a directory and a selected path
- **WHEN** the operator runs `r2d2 o --resume <id>`
- **THEN** the navigator SHALL open in that directory at that path

#### Scenario: A pipe does not write a session

- **GIVEN** stdout is not a terminal
- **WHEN** `r2d2 l` runs with no `--resume` id
- **THEN** it MUST NOT write a TUI session

#### Scenario: The active row is only the process

- **WHEN** a screen is open
- **THEN** its `tui_active` row SHALL hold the process id and its start time
- **AND** the screen and workspace SHALL be read from its `tui_session` row

#### Scenario: NLP stores the course place

- **GIVEN** the nlp screen has a course selected
- **WHEN** it stores its place
- **THEN** the record MUST name the screen `nlp`
- **AND** the record MUST identify the course
- **AND** the record MUST NOT contain the course markdown

#### Scenario: Pass keeps the secret out of the session

- **GIVEN** the pass screen is showing an item
- **WHEN** it stores its place
- **THEN** the record MUST identify the vault and the item
- **AND** it MUST NOT contain the item secret

#### Scenario: Slack keeps the token out of the session

- **GIVEN** the slack screen has a workspace open
- **WHEN** it stores its place
- **THEN** the record MUST name the screen `slack`
- **AND** the record MUST identify the workspace
- **AND** it MUST NOT contain the user token
