## ADDED Requirements

### Requirement: A read-only agent command opens no Session

Inside a confined Session, `claude`, `codex`, or `grok` with exactly one of `--help`, `-h`, `help`, `--version`, or `version`, and `grok export` with its arguments, SHALL go to the broker as the operation `agentread` and SHALL NOT open a child Session. The broker SHALL run the agent's real binary with the operator's environment and the agent's account home, under `c3po __confine` with a policy whose only writable path is the calling Session's scratch and whose Hidden paths are the Host's, in the scratch, and SHALL return its stdout, stderr, and exit status. The agent's state SHALL be readable to it and SHALL NOT be writable. For `grok export`, an output path or a `--debug-file` outside the calling Session's scratch, `--clipboard`, `-c`, `--leader-socket`, and any other flag SHALL be refused, and grok SHALL NOT start. A relative path SHALL be read from the request's directory. Each request SHALL be a run Step with a verified lever. A refusal SHALL be a refused run Step with the guard `agentread`. Every other argument list, a prompt among them, SHALL still open a confined child Session.

#### Scenario: grok --help and grok export open no Session

- **GIVEN** a confined Session
- **WHEN** its agent runs `grok --help`, `grok version`, and `grok export <id> <scratch>/t.md`
- **THEN** each SHALL print what the real grok printed
- **AND** the number of Sessions SHALL be unchanged

#### Scenario: An export outside the scratch is refused

- **WHEN** a Session runs `grok export <id> <worktree>/t.md` or `grok export <id> --clipboard`
- **THEN** the broker SHALL refuse it with the guard `agentread`
- **AND** grok SHALL NOT run

#### Scenario: A prompt still starts a child

- **WHEN** a Claude Session runs `grok "fix the build"`
- **THEN** the broker SHALL open a confined Grok child Session

### Requirement: The broker runs the operator's container CLIs

Each Session's bin SHALL hold `docker`, `podman`, and `supabase` shims that run `c3po harness docker`, `c3po harness podman`, and `c3po harness supabase`. Inside a Session each SHALL ask the broker with the operation `container`, the program name first. Outside a Session each SHALL exec the real program on PATH past the shims. The broker SHALL run the real program from the operator's PATH with the Session's arguments, with the operator's environment, home, and groups, stdin empty, outside any namespace and Landlock, for at most 30 minutes, in the request's directory when it is inside the Session's worktree, scratch, or build directory and otherwise in the worktree. It SHALL NOT judge the command. It SHALL return stdout, stderr, and the exit status. Each request SHALL be an executed run Step with a reversible lever. A missing program SHALL be a refused run Step with the guard `container` and exit 127. `/run/docker.sock` and `$XDG_RUNTIME_DIR/docker.sock` SHALL stay hidden from the Session, and the broker SHALL NOT proxy the socket.

#### Scenario: docker runs as the operator

- **WHEN** a Session runs `docker ps -a`, `podman run --rm alpine true`, or `supabase status`
- **THEN** the broker SHALL run the operator's program with those arguments and its output SHALL reach the Session
- **AND** each SHALL be an executed run Step with a reversible lever

#### Scenario: The socket stays hidden

- **WHEN** a Session connects to or reads the docker socket itself
- **THEN** it SHALL fail

#### Scenario: A missing program is exit 127

- **WHEN** the operator's PATH has no podman and a Session runs `podman ps`
- **THEN** the exit status SHALL be 127 and the Step SHALL be refused with the guard `container`

### Requirement: gh api runs a GET

The broker SHALL run `gh api <endpoint>` for a Session, with at most one `-X GET` or `--method GET`, as `gh api --method GET <endpoint>` with the operator's keyring, in the Session's worktree. The endpoint SHALL be one argument that does not start with `-` and MAY hold `?`, `&`, and `=`. It SHALL NOT hold `!`, `$`, a backtick, `;`, `|`, `<`, `>`, or a newline. Any other method, `-f`, `-F`, `--field`, `--raw-field`, `--input`, `--jq`, `--template`, `--paginate`, any other flag, and a second positional SHALL be refused. Every other gh shape SHALL keep its metacharacter ban. A gh request SHALL be taken from the Session's worktree, scratch, or build directory. `~/.config/gh` SHALL stay hidden and `GH_TOKEN` SHALL stay out of the Session. A `gh api` read SHALL be a verified run Step.

#### Scenario: A GET with a query string runs

- **WHEN** a Session runs `gh api 'orgs/wiom-tech/repos?sort=pushed&per_page=15'` or `gh api -X GET user`
- **THEN** the broker SHALL run gh with `api --method GET` and that endpoint

#### Scenario: A write is refused

- **WHEN** a Session runs `gh api -X POST repos/o/r/issues`, `gh api repos/o/r/issues -f title=x`, or `gh api user extra`
- **THEN** the broker SHALL refuse it and gh SHALL NOT run

### Requirement: c3po pass map names what each credential reaches

`c3po pass map` SHALL read `~/.config/c3po/github.toml` (`$XDG_CONFIG_HOME/c3po/github.toml` when that is absolute), a list of `[[credential]]` tables each with `name`, `orgs`, and `repos`, and print one line per credential: the name, then the orgs, then the repos. It SHALL NOT read a token or run nebula. A missing file SHALL exit 0 and print one line saying no map has been written and naming the path. A file that does not parse, a credential with no name, or a key other than `name`, `orgs`, and `repos` SHALL exit 1. Inside a Session the command SHALL go to the broker as the operation `passmap`, which reads the operator's file outside the sandbox and records a verified run Step. `~/.config/c3po/pass` SHALL stay hidden.

#### Scenario: The map prints names only

- **GIVEN** a map naming `GH_PERSONAL_PAT` with org `wiom-labs` and repo `wiom-labs/monorepo`
- **WHEN** a Session runs `c3po pass map`
- **THEN** it SHALL print `GH_PERSONAL_PAT`, `wiom-labs`, and `wiom-labs/monorepo` and no secret

#### Scenario: No map

- **WHEN** the file is missing
- **THEN** `c3po pass map` SHALL exit 0 and print that no map has been written, with the path

#### Scenario: A malformed map

- **WHEN** the file holds a `token` key or does not parse
- **THEN** `c3po pass map` SHALL exit 1

### Requirement: A [[task]] repo takes a task from every agent

A Session SHALL open a task on a repo listed under `[[task]]` with claude, codex, or grok. The `agents` field SHALL still parse and SHALL NOT grant or refuse. A repo not listed under `[[task]]` SHALL still be refused with the guard `task_scope`. The prompt SHALL say that a repo not listed under `[[task]]` is read-only.

#### Scenario: Claude opens a task on a repo listed for grok

- **GIVEN** `[[task]] repo = R` with `agents = ["grok"]`
- **WHEN** a Claude Session asks for a task on R with claude
- **THEN** the broker SHALL open the task Session

### Requirement: A Session's environment names its directories

`agentEnv` SHALL export `C3PO_SCRATCH` and `C3PO_WORKTREE` as absolute paths, `MISE_STATE_DIR` as `<build>/mise-state`, and `BUN_INSTALL_CACHE_DIR` as `<build>/bun-cache`. It SHALL NOT change `HOME` or `XDG_STATE_HOME`.

#### Scenario: The variables are set

- **WHEN** an agent starts in a Session
- **THEN** its environment SHALL hold those four variables and the operator's `HOME`

### Requirement: The home directory is searchable and Hidden paths stay hidden

Inside a Session, a directory owned by the operator with mode `0700` SHALL be searchable, so `getcwd` SHALL work when the working directory is under it. Every Hidden path SHALL stay `EACCES`. The Session's worktree and scratch SHALL be readable. A directory that holds a Hidden path SHALL NOT be granted `READ_DIR`, so `ls ~` SHALL fail.

#### Scenario: A cwd under a 0700 directory

- **GIVEN** a `0700` directory the operator owns, with a directory beneath it
- **WHEN** a confined process changes into that directory and calls `getcwd`
- **THEN** it SHALL get the path
- **AND** reading a Hidden file SHALL fail with `EACCES`
