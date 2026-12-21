## MODIFIED Requirements

### Requirement: A confined Session saves its own login and cannot change its locked settings

A confined Session SHALL be able to create, write, rename onto, and remove its own files in its agent's state directory (Claude's `~/.claude`, Codex's `~/.codex`, Grok's `~/.grok`, or the account home that replaces one), including a file that was not there when the Session started, so a browser login can create a lock file beside its credential and replace the credential. The agent's locked settings, skills, plugins, and always-loaded instruction files in that directory SHALL stay immutable inside the Session: the Session MUST NOT write, truncate, add a file under, rename, or remove them. `~/.agents/skills` SHALL be locked the same way, so a Session can read a published skill and MUST NOT write, add, rename, or remove one. The Session MUST NOT be able to undo that: unsharing a mount namespace and remounting a locked path read-write SHALL fail. The operator's own copy of those files, outside every Session, SHALL stay writable while the Session runs and after it ends.

A locked path that does not exist when the Session starts SHALL be created empty and then made immutable: a name containing a dot is an empty file, and any other name is an empty directory. The Session MUST NOT be able to write that path. A locked path that exists and cannot be made immutable SHALL refuse the start: the agent SHALL NOT run, and the sandbox SHALL NOT fall back to one without that protection. The same rule SHALL hold for every agent. The 1Password token, `~/.config/c3po/pass`, `~/.config/op`, and every other hidden path SHALL stay hidden, and the worktree SHALL stay read-only.

#### Scenario: A Grok login saves the credential

- **GIVEN** `~/.grok/config.toml` and `~/.grok/skills/keep.txt` exist, and `~/.grok/auth.json` and `~/.grok/auth.json.lock` do not
- **WHEN** a Grok Session creates `auth.json.lock` and `auth.json`, writes a temporary file in `~/.grok`, and renames it onto `auth.json`
- **THEN** each step SHALL succeed and `auth.json` SHALL hold the new bytes

#### Scenario: The locked settings and skills stay as they were

- **WHEN** the same Session writes `config.toml`, creates `skills/new.txt`, or renames `skills` out of the way
- **THEN** each SHALL fail
- **AND** `config.toml` SHALL keep its bytes, `skills/new.txt` SHALL not exist, and `skills` SHALL stay in place

#### Scenario: The Session cannot undo the seal

- **WHEN** the Session runs `unshare --mount`, or remounts `config.toml` read-write
- **THEN** each SHALL fail and `config.toml` SHALL stay read-only inside the Session

#### Scenario: The operator's copy stays writable

- **WHEN** a Session has started with `config.toml` locked
- **THEN** the operator SHALL still be able to open `config.toml` for writing outside the Session

#### Scenario: Every agent gets the same seal

- **GIVEN** a Claude Session whose `~/.claude/settings.json` exists
- **WHEN** it writes `settings.json` and creates a new file in `~/.claude`
- **THEN** the write to `settings.json` SHALL fail and leave it unchanged
- **AND** the new file SHALL be created

#### Scenario: A missing locked path is created empty and sealed

- **GIVEN** `~/.claude/CLAUDE.md` and `~/.claude/rules` do not exist
- **WHEN** a Claude Session starts and tries to write either
- **THEN** the Session SHALL start
- **AND** `CLAUDE.md` SHALL exist and stay empty, and a file under `rules` SHALL not exist

#### Scenario: A locked path that cannot be sealed refuses the start

- **GIVEN** a locked path that exists but cannot be made immutable, or a sandbox that cannot keep its mounts private
- **WHEN** a Session starts
- **THEN** the agent SHALL NOT run and the start SHALL fail

#### Scenario: A published skill stays readable and unwritable

- **GIVEN** `~/.agents/skills/root/SKILL.md` exists
- **WHEN** a Session reads that file and then writes it
- **THEN** the read SHALL succeed
- **AND** the write SHALL fail
- **AND** the file SHALL keep its bytes
