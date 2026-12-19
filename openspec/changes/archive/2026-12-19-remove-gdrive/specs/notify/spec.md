## MODIFIED Requirements

### Requirement: Notify help, version, and plugin
`c3po notify help`, `c3po notify --help`, and `c3po notify -h` SHALL print help that names `c3po notify heading` and SHALL exit 0 without sending a toast. `c3po notify version` SHALL print `c3po <version>` and SHALL exit 0. There SHALL be no notify screen. The overlay plugin source SHALL be `notify/plugin/` with id `ryan.notify`. `install.sh` SHALL copy `manifest.json` and `Overlay.qml` to `${XDG_CONFIG_HOME:-$HOME/.config}/omarchy/plugins/ryan.notify/`. `install.sh` SHALL remove `~/.local/bin/notify` when it is a regular file or a symlink, and SHALL NOT install a `notify` link. The gmail timer unit SHALL toast through `c3po notify heading '<title>' body '<message>'` from the same c3po binary, with `--urgency critical` for the failure toast, and SHALL NOT define a shell `notify` function or call `notify-send`.

#### Scenario: Help
- **WHEN** the operator runs `c3po notify help`
- **THEN** the process SHALL exit 0
- **AND** the text SHALL name `c3po notify heading`
- **AND** no toast SHALL be sent

#### Scenario: Version
- **WHEN** the operator runs `c3po notify version`
- **THEN** stdout SHALL start with `c3po `

#### Scenario: Install replaces the standalone binary
- **GIVEN** `~/.local/bin/notify` is a regular file or a symlink
- **WHEN** the operator runs `install.sh`
- **THEN** `~/.local/bin/notify` SHALL be gone
- **AND** `~/.config/omarchy/plugins/ryan.notify/manifest.json` SHALL have id `ryan.notify`

#### Scenario: The gdrive timer calls c3po notify
- **WHEN** c3po is installed
- **THEN** no gdrive timer unit SHALL be written
- **AND** the gmail timer SHALL still toast through `c3po notify`


