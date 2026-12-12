## MODIFIED Requirements

### Requirement: The broker runs AWS reads for a Session

Each Session's bin SHALL hold an `aws` shim, beside the `nebula`, `gh`, and `tesseract` shims, that runs `c3po harness aws`. Inside a Session, `aws <args>` SHALL ask the broker with the operation `aws`. Outside a Session, `c3po harness aws` SHALL exec the real `aws`, resolved on PATH past the shims.

The broker SHALL run the real `aws <args>` outside the Session's sandbox with the operator's environment and home, so the CLI reads the operator's `~/.aws` there, with stdin empty, and SHALL return its stdout, stderr, and exit status. It SHALL run it under a Landlock fence that lets it write only the Session's scratch, build, and worktree directories and `~/.aws`. The request SHALL carry only the arguments and the working directory, so no session-supplied credential reaches it, and `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `AWS_SESSION_TOKEN`, and `AWS_SHARED_CREDENTIALS_FILE` SHALL NOT be in any Session's environment. The broker SHALL NOT choose a profile: the Session passes `--profile`.

These SHALL be reads: `help`, `--version`, `sts` operations other than those that issue a credential, `configure list-profiles`, a service operation whose name starts with `get`, `list`, `describe`, or `head`, and `s3 ls`, `s3 cp`, and `s3 sync` from an `s3://` source to a local destination or, for `s3 cp`, to `-`. A read needs no entry in the harness config.

The broker MUST refuse, without starting aws:
- `login`, `logout`, `sso`, `history`, and `configure` other than `configure list-profiles`, saying that the operator runs `aws login` in their own terminal because the Session has no desktop. The refusal MUST NOT say that the config is root-owned.
- A subcommand or flag whose name starts with the word `create`, `delete`, `put`, `update`, `modify`, `terminate`, `stop`, `start`, `upload`, `deploy`, `invoke`, or `run`, other than an `ecs run-task` the harness config names; `s3 mb`, `s3 rb`, `s3 rm`, and `s3 mv`; and `ssm start-session` and `ssm send-command`, which are a shell on the operator's machines.
- An operation that issues a credential or token, such as `sts assume-role`, `sts get-session-token`, or `ecr get-login-password`, and the flags `--endpoint-url` and `--debug`, which would send or print the operator's session token.
- An `s3 cp` or `s3 sync` to an `s3://` destination that the harness config does not name, and a local path in the arguments, resolved from the Session's working directory with symlinks followed, that is not inside the Session's scratch, build, or worktree directory.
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
- **THEN** the broker SHALL run it when `<path>` is inside the Session's scratch, build, or worktree directory, with no `[[aws.upload]]` entry in the harness config
- **AND** SHALL refuse it, without starting aws, when `<path>` is anywhere else or is a symlink that leads anywhere else

#### Scenario: The prompt names aws

- **WHEN** any harnessed agent starts
- **THEN** its prompt SHALL say that the agent reads AWS with `aws`, that the broker runs it against the operator's profiles, that the agent does not read `~/.aws`, and that the operator runs `aws login` in their own terminal

## ADDED Requirements

### Requirement: The broker runs an upload or an ECS task the operator's config names

The harness config MAY hold `[[aws.upload]]` entries, each with `profile`, `account`, `bucket`, and `prefix`, and `[[aws.task]]` entries, each with `profile`, `account`, `cluster`, and `family`. The config loader SHALL refuse an entry with an empty field, an `account` that is not twelve digits, a `bucket` that is not an S3 bucket name, a `prefix` that does not end in `/` or holds an empty, `.`, or `..` segment, or a `family` that holds `:`. The c3po repository SHALL NOT name a bucket, cluster, family, or account.

The broker SHALL run `aws s3 cp` or `aws s3 sync`, `--dryrun` included, to an `s3://` destination only when all of these hold:
- the source is a local path, resolved from the Session's working directory with symlinks followed, inside the Session's scratch, build, or worktree directory, and no symlink under it leads out of those directories
- the destination is `s3://<bucket>/<prefix>` followed by a key with no `.` or `..` segment, for one `[[aws.upload]]` entry
- `--profile` is given once and is that entry's profile

The broker SHALL run `aws ecs run-task` only when all of these hold:
- `--cluster` is given once and is an `[[aws.task]]` entry's cluster
- `--task-definition` is given once and is that entry's family or `<family>:<revision>` with a numeric revision
- `--profile` is given once and is that entry's profile

Other flags, such as `--region`, `--launch-type`, `--network-configuration`, and `--overrides`, MAY be present, and a `file://` input among them SHALL stay inside the Session. The broker SHALL NOT keep a second list of subnets or security groups.

Before it runs an allowed upload or task, the broker SHALL run `aws sts get-caller-identity --profile <profile> --output json` with the operator's environment and SHALL refuse, without running the upload or task, unless that command succeeds and its `Account` is exactly the entry's `account`. The broker SHALL run the upload or task with every path the Host hides from a sandbox, other than `~/.aws`, hidden from aws as well.

Every other upload, `ecs start-task`, `ecs stop-task`, `ec2 run-instances`, `ssm start-session`, and every other operation that starts with `run` SHALL stay refused. With no `[[aws.upload]]` or `[[aws.task]]` entry, the broker SHALL refuse every upload and every `run` as it does a change.

An allowed upload or task SHALL be an executed run Step whose detail is the command line, with an `account` check, and whose lever is reversible: the broker uploaded objects or started a task and did not judge them. A refusal SHALL be a refused run Step with the guard `aws`.

The harness prompt SHALL say that an upload and `ecs run-task` run only when the operator's harness config names that bucket prefix or that cluster and task family, and the profile's account matches, and that every other upload and every other `run` stay refused.

#### Scenario: An upload to a configured prefix runs

- **GIVEN** an `[[aws.upload]]` entry with profile `rebuild`, account `490164024017`, bucket `rebuild-uploads-386c363`, and prefix `legacy-import/`, and the profile `rebuild` is account `490164024017`
- **WHEN** an agent in a Session runs `aws s3 sync <scratch>/legacy s3://rebuild-uploads-386c363/legacy-import/ --profile rebuild`, with or without `--dryrun`
- **THEN** the broker SHALL run `aws sts get-caller-identity --profile rebuild` and then the sync
- **AND** the run Step SHALL be executed with a reversible lever

#### Scenario: An upload anywhere else is refused

- **GIVEN** the same entry
- **WHEN** an agent uploads to another bucket, to `s3://rebuild-uploads-386c363/other/`, from a source outside the Session, from a source holding a symlink that leads outside it, or with another profile
- **THEN** the broker SHALL refuse it with the guard `aws`
- **AND** aws SHALL NOT start

#### Scenario: A configured ECS task runs

- **GIVEN** an `[[aws.task]]` entry with profile `rebuild`, account `490164024017`, cluster `ade-rebuild`, and family `ade-rebuild-api`, and the profile `rebuild` is account `490164024017`
- **WHEN** an agent in a Session runs `aws ecs run-task --cluster ade-rebuild --task-definition ade-rebuild-api:7 --launch-type FARGATE --network-configuration <json> --overrides <json> --profile rebuild`
- **THEN** the broker SHALL run it after the identity check, as an executed run Step with a reversible lever

#### Scenario: Any other task or shell is refused

- **GIVEN** the same entry
- **WHEN** an agent runs `ecs run-task` on another cluster or another family, `ecs start-task`, `ecs stop-task`, `ec2 run-instances`, or `ssm start-session`
- **THEN** the broker SHALL refuse it and aws SHALL NOT start

#### Scenario: Another account is refused

- **GIVEN** an entry whose account is `490164024017`
- **WHEN** `aws sts get-caller-identity --profile rebuild` reports another account, or fails
- **THEN** the broker SHALL refuse the upload or task with the guard `aws`
- **AND** the upload or task SHALL NOT run

#### Scenario: No entry, no upload or task

- **GIVEN** a harness config with no `[[aws.upload]]` and no `[[aws.task]]`
- **WHEN** an agent uploads to any `s3://` destination or runs `ecs run-task`
- **THEN** the broker SHALL refuse it as before and aws SHALL NOT start

### Requirement: Inside a Session aws is the shim

The Session's bin SHALL be first on its agent's PATH. The bin SHALL also hold `path.sh`, a file that is not executable and that puts the bin first on PATH when it is not already first, and the agent's environment SHALL set `BASH_ENV` and `ENV` to it, in place of any inherited value. A bash script, or an `sh` that reads `ENV`, SHALL then find the bin's `aws` before `~/.local/bin/aws` even when the PATH it inherits has `~/.local/bin` first. `~/.local/bin/aws` SHALL NOT be changed. The harness prompt SHALL say that inside a Session `aws` is the shim even when `~/.local/bin` is also on PATH.

#### Scenario: A script finds the shim after a shell prepends ~/.local/bin

- **GIVEN** a Session and a PATH whose first directory holds the real `aws`, followed by the Session's PATH
- **WHEN** bash starts a script with the Session's `BASH_ENV`
- **THEN** `command -v aws` in the script SHALL be the Session's `aws` shim
