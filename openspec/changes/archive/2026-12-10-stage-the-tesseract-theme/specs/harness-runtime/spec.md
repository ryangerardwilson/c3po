## ADDED Requirements

### Requirement: The broker stages the worktree's tesseract theme

`apply theme` SHALL be in the default `[tesseract] stage` list, so `tesseract apply theme` inside a Session SHALL go to the broker and SHALL NOT run in the sandbox. The broker MUST refuse it with any further argument, and MUST refuse it when the worktree has no `theme/` directory holding `colors.toml`, or when `theme/` holds a symlink or any file that is not regular. Otherwise it SHALL copy the worktree's `theme/`, without `.git`, into the Session's deploy directory, each file 0755 when it was executable and 0644 otherwise, and SHALL stage the argv `apply theme <that copy>`, replacing any earlier stage. It SHALL write a diff from `~/.config/omarchy/themes/tesseract` to the copy, SHALL keep a copy of that directory and of `~/.local/state/omarchy/current/theme` unless one is already kept, and SHALL print a sha256 over the staged argv and the path, mode, and sha256 of every staged file, with the apply line, which it SHALL copy to the operator's clipboard. Neither installed theme SHALL be written by the stage. `c3po harness tesseract apply --session <id> --expect-hash <hex>` SHALL recompute that sha256 and, when it differs, SHALL run nothing and print the current hash. When it matches, it SHALL run the staged argv with the operator's environment in the home directory, so the bytes written are the ones the agent edited and never the main checkout's, and a successful run SHALL remove the argv and the staged copy.

#### Scenario: A theme edit is staged from the worktree

- **GIVEN** an agent in a Session changed `theme/alacritty.toml` in its worktree
- **WHEN** it runs `tesseract apply theme`
- **THEN** the deploy directory SHALL hold a copy of that `theme/`, a diff against the installed theme, and a copy of both installed themes
- **AND** the installed themes SHALL be unchanged and the printed apply line SHALL name the hash

#### Scenario: The apply writes the staged bytes

- **GIVEN** a staged theme and the hash it printed
- **WHEN** the worktree's `theme/` changes and the operator runs the apply line outside the Session
- **THEN** `tesseract apply theme <staged copy>` SHALL run with the operator's environment
- **AND** the staged copy SHALL be gone afterward

#### Scenario: A staged file changed after review

- **GIVEN** a staged theme whose `alacritty.toml` changed after the hash was printed
- **WHEN** the operator applies with that hash
- **THEN** nothing SHALL run, the current hash SHALL be printed, and the refusal SHALL be recorded

#### Scenario: The agent names a directory

- **WHEN** an agent runs `tesseract apply theme /etc`
- **THEN** the broker SHALL refuse it and stage nothing

### Requirement: watch reaches the broker

`c3po harness watch <message-id>` and `c3po harness watch jfdi <request>` SHALL be sent to the Session's broker as `inbox` and `read` are. Outside a Session they SHALL fail with "not inside a harness Session", never as an unknown command.

#### Scenario: watch outside a Session

- **WHEN** the operator runs `c3po harness watch jfdi 1` outside every Session
- **THEN** it SHALL exit 1 saying it is not inside a harness Session

#### Scenario: watch inside a Session

- **WHEN** an agent runs `c3po harness watch jfdi` with no request
- **THEN** the broker SHALL answer with its usage line
