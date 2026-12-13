## ADDED Requirements

### Requirement: The broker runs the operator's aws for a Session

Each Session's bin SHALL hold an `aws` shim, beside the `nebula`, `gh`, and `tesseract` shims, that runs `c3po harness aws`. Inside a Session, `aws <args>` SHALL ask the broker with the operation `aws`. Outside a Session, `c3po harness aws` SHALL exec the real `aws`, resolved on PATH past the shims.

The broker SHALL run the real `aws` from the operator's PATH with the Session's arguments, in the request's working directory or else the Session's worktree, with the operator's environment and home, stdin empty, and no pager, so the CLI reads the operator's `~/.aws` there. It SHALL return aws's stdout, stderr, and exit status to the Session. It SHALL run aws as the operator, the way a terminal would, with no Landlock fence or namespace of its own.

The broker SHALL NOT judge the command. It SHALL NOT refuse a subcommand, an operation, a flag, a bucket, a cluster, an instance, a role, a policy document, or a local path, and it SHALL NOT run an account check first. The request SHALL carry only the arguments and the working directory, so no session-supplied credential reaches the broker's aws. `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `AWS_SESSION_TOKEN`, and `AWS_SHARED_CREDENTIALS_FILE` SHALL NOT be in any Session's environment.

The broker SHALL NOT read an `[aws]` table in the harness config. A config that still holds `[[aws.upload]]`, `[[aws.task]]`, `[[aws.command]]`, or `[[aws.policy]]` entries SHALL load, and no new key SHALL be required.

Each request SHALL be an executed run Step whose detail is the command line, with an `aws` check, the exit, and a reversible lever: the broker ran the operator's CLI and did not judge it. When the broker cannot find or start aws, the request SHALL be a refused run Step with the guard `aws`. The Step SHALL NOT hold aws's output.

The Session's Landlock policy SHALL be unchanged: `~/.aws` SHALL stay hidden from the Session. Beside the `c3po pass` sentence, the harness prompt SHALL say in one sentence that `aws` in a session is the operator's AWS CLI, that the broker runs it, and that the session does not read `~/.aws`. The prompt SHALL NOT describe uploads, ECS tasks, SSM commands, IAM policies, or read-only aws.

#### Scenario: An agent runs the operator's aws

- **WHEN** an agent in a Session runs `aws s3 sync <scratch>/out s3://b/p --profile p`, `aws ecs run-task --cluster c --task-definition f --profile p`, `aws ssm send-command --instance-ids i-1 --document-name d --profile p`, `aws iam put-role-policy --role-name r --policy-name n --policy-document <json> --profile p`, `aws secretsmanager get-secret-value --secret-id s --profile p`, or `aws logs get-log-events --log-group-name g --log-stream-name s --start-from-head`
- **THEN** the broker SHALL run that aws command line unchanged with the operator's environment and home
- **AND** aws's stdout and exit status SHALL reach the Session
- **AND** each SHALL be an executed run Step with a reversible lever

#### Scenario: ~/.aws stays hidden from the Session

- **WHEN** a Session reads `~/.aws/config` or lists `~/.aws`
- **THEN** the read SHALL fail
- **AND** the Session's environment SHALL hold no AWS credential variable, even when the operator's does

#### Scenario: An old aws table still loads

- **GIVEN** a harness config that holds `[[aws.upload]]`, `[[aws.task]]`, `[[aws.command]]`, and `[[aws.policy]]` entries with `[[aws.policy.allow]]` rows
- **WHEN** the broker loads it
- **THEN** it SHALL load
- **AND** an `ecs run-task` on a cluster no entry names SHALL run all the same

#### Scenario: The prompt names aws

- **WHEN** any harnessed agent starts
- **THEN** its prompt SHALL say that `aws` in a session is the operator's AWS CLI, that the broker runs it, and that the session does not read `~/.aws`
- **AND** it SHALL NOT say that an upload, `ecs run-task`, `ssm send-command`, or `iam put-role-policy` needs the harness config

## REMOVED Requirements

### Requirement: The broker runs AWS reads for a Session
**Reason**: The broker no longer sorts aws commands into reads and refusals. The operator wants a Session's `aws` to be their own AWS CLI.
**Migration**: The shim, the operator environment, the hidden `~/.aws`, and the prompt sentence move to "The broker runs the operator's aws for a Session". A command that used to be refused now runs.

### Requirement: The broker runs an upload or an ECS task the operator's config names
**Reason**: Uploads and ECS tasks run without a config entry or an account check.
**Migration**: None needed. `[[aws.upload]]` and `[[aws.task]]` entries are ignored and may be deleted from `config.toml`.

### Requirement: The broker runs an SSM command the operator's config names
**Reason**: `ssm send-command`, `ssm get-command-invocation`, `ssm start-session`, and `secretsmanager get-secret-value` run without a config entry or an account check.
**Migration**: None needed. `[[aws.command]]` entries are ignored and may be deleted from `config.toml`.

### Requirement: The broker attaches an IAM role policy the operator's config names
**Reason**: `iam put-role-policy` and every other IAM operation run without a config entry, an account check, or a judged policy document. The broker passes the document as the Session wrote it.
**Migration**: None needed. `[[aws.policy]]` entries are ignored and may be deleted from `config.toml`.
