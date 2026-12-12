## ADDED Requirements

### Requirement: The broker runs AWS reads for a Session

Each Session's bin SHALL hold an `aws` shim, beside the `nebula`, `gh`, and `tesseract` shims, that runs `c3po harness aws`. Inside a Session, `aws <args>` SHALL ask the broker with the operation `aws`. Outside a Session, `c3po harness aws` SHALL exec the real `aws`, resolved on PATH past the shims.

The broker SHALL run the real `aws <args>` outside the Session's sandbox with the operator's environment and home, so the CLI reads the operator's `~/.aws` there, with stdin empty, and SHALL return its stdout, stderr, and exit status. It SHALL run it under a Landlock fence that lets it write only the Session's scratch, build, and worktree directories and `~/.aws`. The request SHALL carry only the arguments and the working directory, so no session-supplied credential reaches it, and `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `AWS_SESSION_TOKEN`, and `AWS_SHARED_CREDENTIALS_FILE` SHALL NOT be in any Session's environment. The broker SHALL NOT choose a profile: the Session passes `--profile`.

These SHALL be reads: `help`, `--version`, `sts` operations other than those that issue a credential, `configure list-profiles`, a service operation whose name starts with `get`, `list`, `describe`, or `head`, and `s3 ls`, `s3 cp`, and `s3 sync` from an `s3://` source to a local destination or, for `s3 cp`, to `-`.

The broker MUST refuse, without starting aws:
- `login`, `logout`, `sso`, `history`, and `configure` other than `configure list-profiles`, saying that the operator runs `aws login` in their own terminal because the Session has no desktop. The refusal MUST NOT say that the config is root-owned.
- A subcommand or flag whose name starts with the word `create`, `delete`, `put`, `update`, `modify`, `terminate`, `stop`, `start`, `upload`, `deploy`, `invoke`, or `run`; `s3 mb`, `s3 rb`, `s3 rm`, and `s3 mv`; and `ssm start-session` and `ssm send-command`, which are a shell on the operator's machines.
- An operation that issues a credential or token, such as `sts assume-role`, `sts get-session-token`, or `ecr get-login-password`, and the flags `--endpoint-url` and `--debug`, which would send or print the operator's session token.
- An `s3 cp` or `s3 sync` to an `s3://` destination, and a local path in the arguments, resolved from the Session's working directory with symlinks followed, that is not inside the Session's scratch, build, or worktree directory.
- Any other operation, because the broker cannot tell that it only reads.

A refusal SHALL be a refused run Step with the guard `aws`. A read SHALL be an executed run Step whose lever is verified and whose detail is the command line; the Step MUST NOT hold secret material.

The Session's Landlock policy SHALL be unchanged: `~/.aws` SHALL stay hidden from the Session. The harness prompt SHALL say, beside the `c3po pass` sentence, that the agent reads AWS with `aws`, which the broker runs against the operator's profiles, that the agent does not read `~/.aws`, and that the operator runs `aws login` in their own terminal.

#### Scenario: An agent reads AWS

- **GIVEN** an agent in a Session
- **WHEN** it runs `aws s3 ls --profile ade`
- **THEN** the broker SHALL run the real `aws s3 ls --profile ade` outside the sandbox with the operator's environment and home
- **AND** the agent SHALL get its stdout and exit status
- **AND** `~/.aws` SHALL stay unreadable in the Session
- **AND** the run Step SHALL be verified

#### Scenario: aws login is the operator's

- **WHEN** an agent in a Session runs `aws login` or `aws sso login --profile ade`
- **THEN** the broker SHALL refuse it as a refused run Step with the guard `aws`, saying the operator runs `aws login` in their own terminal
- **AND** aws SHALL NOT run

#### Scenario: A change to the account is refused

- **WHEN** an agent in a Session runs `aws ec2 terminate-instances --instance-ids i-1`, `aws s3 rm s3://b/k`, or `aws ssm start-session --target i-1`
- **THEN** the broker SHALL refuse it and aws SHALL NOT run

#### Scenario: A download lands only in the Session

- **WHEN** an agent in a Session runs `aws s3 cp s3://b/k <path>`
- **THEN** the broker SHALL run it when `<path>` is inside the Session's scratch, build, or worktree directory
- **AND** SHALL refuse it, without starting aws, when `<path>` is anywhere else or is a symlink that leads anywhere else

#### Scenario: The prompt names aws

- **WHEN** any harnessed agent starts
- **THEN** its prompt SHALL say that the agent reads AWS with `aws`, that the broker runs it against the operator's profiles, that the agent does not read `~/.aws`, and that the operator runs `aws login` in their own terminal
