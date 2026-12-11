## ADDED Requirements

### Requirement: The broker reads 1Password for a Session

Each Session's bin SHALL hold a `nebula` shim, beside the `gh` and `tesseract` shims, that runs `c3po harness nebula`. Inside a Session, `nebula crypt <args>` SHALL ask the broker with the operation `crypt`; every other `nebula` subcommand SHALL exec the real `nebula`, resolved on PATH past the shims, inside the sandbox. Outside a Session, `c3po harness nebula` SHALL exec the real `nebula` for every subcommand. `c3po pass <args>` SHALL keep running `nebula crypt <args>`, so inside a Session it SHALL reach the broker the same way.

The broker SHALL run `nebula crypt <args>`, with the harness config's `crypt` binary or `nebula`, outside the sandbox with the operator's environment in the operator's home, stdin empty and stdout a pipe, and SHALL return its stdout and exit status. Any vault and item the 1Password account can read SHALL work, not a fixed list: `<vault> <item>`, `<vault> <search...>`, `load <vault>`, `<vault> -l`, `<vault> --show <item>`, `<vault> --load`, `get`, `list`, `describe`, `vaults`, `items`, `help`, and `version` SHALL be reads. The broker MUST drop any export line for `OP_SERVICE_ACCOUNT_TOKEN` or `OP_SERVICE_ACCOUNT_TOKEN_FILE` from the output and MUST refuse a read that names either.

`create`, `put`, `delete`, `--create`, `--edit`, `--delete`, and `--template` SHALL be refused inside a Session, and so SHALL `copy`, which writes the operator's clipboard; the operator runs them outside. The broker MUST NOT start nebula for a refused request. A refusal SHALL be a refused run Step with the guard `crypt`, so an intervention can cite it. A read SHALL be an executed run Step whose lever is verified and whose detail is the command line; the Step MUST NOT hold the secret.

The Landlock policy SHALL be unchanged: the service account token file, `~/.config/op`, and the token variables SHALL stay hidden from the Session, and the token SHALL NOT be put in the Session's environment.

#### Scenario: An agent reads a vault item

- **GIVEN** an agent in a Session
- **WHEN** it runs `c3po pass Wiom GENIE_QA_ADMIN_API_TOKEN`
- **THEN** the broker SHALL run `nebula crypt Wiom GENIE_QA_ADMIN_API_TOKEN` outside the sandbox with the operator's environment
- **AND** the agent SHALL get nebula's stdout and exit status
- **AND** the service account token file SHALL stay unreadable in the Session
- **AND** the run Step SHALL be verified and SHALL NOT hold the secret

#### Scenario: An agent loads a vault

- **WHEN** an agent in a Session runs `nebula crypt load Wiom`
- **THEN** it SHALL get the vault's export lines from the broker
- **AND** no export line for `OP_SERVICE_ACCOUNT_TOKEN` SHALL reach it

#### Scenario: A write is refused

- **WHEN** an agent in a Session runs `nebula crypt Wiom --delete GENIE_QA_ADMIN_API_TOKEN`
- **THEN** the broker SHALL refuse it as a refused run Step with the guard `crypt`
- **AND** nebula SHALL NOT run

#### Scenario: Another nebula subcommand runs in the sandbox

- **WHEN** an agent in a Session runs `nebula keep status`
- **THEN** the real `nebula` SHALL run inside the sandbox and the broker SHALL record nothing
