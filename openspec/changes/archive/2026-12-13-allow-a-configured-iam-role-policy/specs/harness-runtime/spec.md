## MODIFIED Requirements

### Requirement: The broker runs AWS reads for a Session

Each Session's bin SHALL hold an `aws` shim, beside the `nebula`, `gh`, and `tesseract` shims, that runs `c3po harness aws`. Inside a Session, `aws <args>` SHALL ask the broker with the operation `aws`. Outside a Session, `c3po harness aws` SHALL exec the real `aws`, resolved on PATH past the shims.

The broker SHALL run the real `aws <args>` outside the Session's sandbox with the operator's environment and home, so the CLI reads the operator's `~/.aws` there, with stdin empty, and SHALL return its stdout, stderr, and exit status. It SHALL run it under a Landlock fence that lets it write only the Session's scratch, build, and worktree directories and `~/.aws`. The request SHALL carry only the arguments and the working directory, so no session-supplied credential reaches it, and `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `AWS_SESSION_TOKEN`, and `AWS_SHARED_CREDENTIALS_FILE` SHALL NOT be in any Session's environment. The broker SHALL NOT choose a profile: the Session passes `--profile`.

These SHALL be reads: `help`, `--version`, `sts` operations other than those that issue a credential, `configure list-profiles`, `configure get <name>` for a name other than `aws_access_key_id`, `aws_secret_access_key`, and `aws_session_token`, `sso list-accounts`, `sso list-account-roles`, `cloudtrail lookup-events`, a service operation whose name starts with `get`, `list`, `describe`, or `head` and that does not issue a credential or return a secret, and `s3 ls`, `s3 cp`, and `s3 sync` from an `s3://` source to a local destination or, for `s3 cp`, to `-`. A flag whose name starts with a change word, such as `--start-from-head` or `--start-time`, SHALL NOT make a read a change. A read needs no entry in the harness config.

The broker MUST refuse, without starting aws:
- `login`, `logout`, `history`, `sso` other than `sso list-accounts` and `sso list-account-roles`, and `configure` other than `configure list-profiles` and `configure get`, saying that the operator runs `aws login` in their own terminal because the Session has no desktop. The refusal MUST NOT say that the config is root-owned.
- An operation whose name starts with the word `create`, `delete`, `put`, `update`, `modify`, `terminate`, `stop`, `start`, `upload`, `deploy`, `invoke`, or `run`, other than an `ecs run-task` or an `iam put-role-policy` the harness config names; the flag `--delete`; `s3 mb`, `s3 rb`, `s3 rm`, and `s3 mv`; `iam attach-role-policy`, which is not a read; `ssm start-session`, which is a shell on the operator's machines; and `ssm send-command` and `ssm get-command-invocation` other than those an `[[aws.command]]` entry names.
- An operation that issues a credential or token or returns a secret, such as `sts assume-role`, `sts get-session-token`, `ecr get-login-password`, `rds generate-db-auth-token`, and `secretsmanager get-secret-value`, and the flags `--endpoint-url` and `--debug`, which would send or print the operator's session token.
- An `s3 cp` or `s3 sync` to an `s3://` destination that the harness config does not name, and a local path in the arguments, resolved from the Session's working directory with symlinks followed, that is not inside the Session's scratch, build, or worktree directory.
- Any other operation, because the broker cannot tell that it only reads.

A refusal SHALL be a refused run Step with the guard `aws`. A read SHALL be an executed run Step whose lever is verified and whose detail is the command line; the Step MUST NOT hold secret material.

The Session's Landlock policy SHALL be unchanged: `~/.aws` SHALL stay hidden from the Session. The harness prompt SHALL say, beside the `c3po pass` sentence, that the agent reads AWS with `aws`, which the broker runs against the operator's profiles, that the agent does not read `~/.aws`, and that the operator runs `aws login` in their own terminal.

#### Scenario: An agent reads AWS

- **GIVEN** an agent in a Session
- **WHEN** it runs `aws s3 ls --profile ade`, `aws logs get-log-events --start-from-head ...`, a read with `--start-time`, `aws cloudtrail lookup-events`, `aws sso list-account-roles`, or `aws configure get sso_role_name`
- **THEN** the broker SHALL run the real command outside the sandbox with the operator's environment and home
- **AND** the agent SHALL get its stdout and exit status
- **AND** `~/.aws` SHALL stay unreadable in the Session
- **AND** the run Step SHALL be verified

#### Scenario: aws login is the operator's

- **WHEN** an agent in a Session runs `aws login`, `aws sso login --profile ade`, or `aws configure set region x`
- **THEN** the broker SHALL refuse it as a refused run Step with the guard `aws`, saying the operator runs `aws login` in their own terminal
- **AND** aws SHALL NOT run

#### Scenario: A change to the account is refused

- **WHEN** an agent in a Session runs `aws ec2 terminate-instances --instance-ids i-1`, `aws s3 rm s3://b/k`, `aws s3 sync s3://b/p . --delete`, `aws logs start-export-task ...`, or `aws ssm start-session --target i-1`
- **THEN** the broker SHALL refuse it and aws SHALL NOT run

#### Scenario: A download lands only in the Session

- **WHEN** an agent in a Session runs `aws s3 cp s3://b/k <path>`
- **THEN** the broker SHALL run it when `<path>` is inside the Session's scratch, build, or worktree directory, with no `[[aws.upload]]` entry in the harness config
- **AND** SHALL refuse it, without starting aws, when `<path>` is anywhere else or is a symlink that leads anywhere else

#### Scenario: The prompt names aws

- **WHEN** any harnessed agent starts
- **THEN** its prompt SHALL say that the agent reads AWS with `aws`, that the broker runs it against the operator's profiles, that the agent does not read `~/.aws`, and that the operator runs `aws login` in their own terminal

### Requirement: The broker runs an SSM command the operator's config names

The harness config MAY hold `[[aws.command]]` entries, each with `profile`, `account`, `instance`, and `document`. The config loader SHALL refuse an entry with an empty field, an `account` that is not twelve digits, an `instance` that is not `i-` followed by 8 to 17 hexadecimal digits, or a `document` that holds a space. The c3po repository SHALL NOT name an account or an instance.

The broker SHALL run `aws ssm send-command` only when all of these hold, for one `[[aws.command]]` entry:
- `--profile` is given once and is the entry's profile
- `--instance-ids` is given once with one value, the entry's instance, and no other instance id follows it
- `--document-name` is given once and is the entry's document
- every other flag is `--parameters`, `--comment`, or a global flag such as `--region` or `--output`, so the command names no target, no other instance, and no other document

The broker SHALL run `aws ssm get-command-invocation` only when `--profile` is given once and is an `[[aws.command]]` entry's profile, `--instance-id` is given once and is that entry's instance, `--command-id` is given once, and every other flag is `--plugin-name` or a global flag.

`--cli-input-json` and `--cli-input-yaml` SHALL be refused for both. A `file://` input among the flags SHALL stay inside the Session.

Before it runs an allowed command, the broker SHALL run `aws sts get-caller-identity --profile <profile> --output json` with the operator's environment and SHALL refuse, without running the command, unless that command succeeds and its `Account` is exactly the entry's `account`.

`ssm start-session` SHALL stay refused by name, whether or not an entry exists. With no `[[aws.command]]` entry, the broker SHALL refuse `ssm send-command` and `ssm get-command-invocation` as it does a change. An `[[aws.command]]` entry SHALL NOT let the broker add an IAM policy; only an `[[aws.policy]]` entry names one.

An allowed command SHALL be an executed run Step whose detail is the command line, with an `account` check, and whose lever is reversible. A refusal SHALL be a refused run Step with the guard `aws`.

The harness prompt SHALL say that `ssm send-command` runs only when the harness config names that instance and document and the profile's account matches, and that `ssm start-session` stays refused. It SHALL say that `get-secret-value` stays refused.

#### Scenario: A configured SSM command runs

- **GIVEN** an `[[aws.command]]` entry with profile `prod-admin`, account `123456789012`, instance `i-0123456789abcdef0`, and document `AWS-RunShellScript`, and the profile `prod-admin` is account `123456789012`
- **WHEN** an agent in a Session runs `aws ssm send-command --instance-ids i-0123456789abcdef0 --document-name AWS-RunShellScript --parameters <commands> --comment export --profile prod-admin`
- **THEN** the broker SHALL run `aws sts get-caller-identity --profile prod-admin` and then the command
- **AND** the run Step SHALL be executed with a reversible lever

#### Scenario: The configured instance's invocation is read

- **GIVEN** the same entry
- **WHEN** an agent runs `aws ssm get-command-invocation --command-id <id> --instance-id i-0123456789abcdef0 --profile prod-admin`
- **THEN** the broker SHALL run it after the identity check

#### Scenario: Another instance, document, or target is refused

- **GIVEN** the same entry
- **WHEN** an agent runs `ssm send-command` with another instance, a second instance id, another document, `--targets`, `--cli-input-json`, or another profile, or `ssm get-command-invocation` for another instance
- **THEN** the broker SHALL refuse it with the guard `aws`
- **AND** aws SHALL NOT start

#### Scenario: start-session stays refused

- **GIVEN** the same entry
- **WHEN** an agent runs `aws ssm start-session --target i-0123456789abcdef0 --profile prod-admin`
- **THEN** the broker SHALL refuse it and aws SHALL NOT start

#### Scenario: No entry, no SSM command

- **GIVEN** a harness config with no `[[aws.command]]`
- **WHEN** an agent runs `ssm send-command`
- **THEN** the broker SHALL refuse it as before and aws SHALL NOT start

#### Scenario: A secret stays with the broker

- **WHEN** an agent in a Session runs `aws secretsmanager get-secret-value --secret-id <id>`
- **THEN** the broker SHALL refuse it as a credential operation and aws SHALL NOT start

## ADDED Requirements

### Requirement: The broker attaches an IAM role policy the operator's config names

The harness config MAY hold `[[aws.policy]]` entries, each with `profile`, `account`, and `role`, and one or more `[[aws.policy.allow]]` rows, each with `action` and `resource`. The config loader SHALL refuse an entry with an empty field or no `allow` row, an `account` that is not twelve digits, an `action` that is not `service:Action` with no wildcard, or a `resource` that is empty, is `*` alone, holds a space, or holds `*` anywhere but as its last character. A `resource` that ends in `*` SHALL name the prefix before the `*`. The c3po repository SHALL NOT name an account, role, bucket, or secret.

The broker SHALL run `aws iam put-role-policy` only when all of these hold, for one `[[aws.policy]]` entry:
- `--role-name` is given once and is the entry's role
- `--profile` is given once and is the entry's profile
- `--policy-name` is given once and is one token of letters, digits, and `+=,.@_-`
- `--policy-document` is given once and is a JSON document, or `file://` followed by a regular file inside the Session's scratch, build, or worktree directory, resolved from the Session's working directory with symlinks followed
- every other flag is a global flag, and no word follows the operation that is not a flag's value
- the document is one JSON object whose keys are only `Version`, `Id`, and `Statement`, and `Statement` is a non-empty list of objects
- every statement has `Effect` `Allow`, an `Action` and a `Resource` that are each a string or a non-empty list of strings, and no key but `Sid`, `Effect`, `Action`, and `Resource`
- for every statement, every pair of one of its actions and one of its resources is one `allow` row of that entry: the action is the row's action exactly, and the resource is the row's resource exactly or, when the row's resource ends in `*`, starts with the text before that `*`

The broker SHALL refuse, without starting aws, a document with `NotAction`, `NotResource`, `Principal`, `Condition`, an `Effect` other than `Allow`, an action with a wildcard, `*` among them, a resource the entry does not cover, a pair of action and resource that no one row names, a symlink out of the Session, or a file that is not regular. The broker SHALL read a `file://` document itself and SHALL pass aws the document it judged, encoded again as JSON, in place of the argument, so a file changed after the broker read it, or a key repeated in the JSON, cannot change what aws sends.

Before it runs an allowed policy, the broker SHALL run `aws sts get-caller-identity --profile <profile> --output json` with the operator's environment and SHALL refuse, without running the policy, unless that command succeeds and its `Account` is exactly the entry's `account`.

`iam attach-role-policy`, `iam put-user-policy`, `iam put-group-policy`, `iam delete-role-policy`, and every other operation that starts with `put` SHALL stay refused. With no `[[aws.policy]]` entry, the broker SHALL refuse `iam put-role-policy` as it does a change. `secretsmanager get-secret-value` SHALL stay refused whether or not a policy names it.

An allowed policy SHALL be an executed run Step whose detail is the command line, with an `account` check, and whose lever is reversible. A refusal SHALL be a refused run Step with the guard `aws`.

The harness prompt SHALL say that `iam put-role-policy` runs only when the harness config names that role and every action and resource in the document, and that `get-secret-value` stays refused.

#### Scenario: A configured role policy runs

- **GIVEN** an `[[aws.policy]]` entry with profile `prod-admin`, account `123456789012`, role `export-role`, and `allow` rows `secretsmanager:GetSecretValue` on a secret ARN and `s3:PutObject` on `arn:aws:s3:::export-bucket/dumps/*`, and the profile `prod-admin` is account `123456789012`
- **WHEN** an agent in a Session runs `aws iam put-role-policy --role-name export-role --policy-name export --policy-document file://<scratch>/policy.json --profile prod-admin`, and the document allows only those two rows
- **THEN** the broker SHALL run `aws sts get-caller-identity --profile prod-admin` and then the policy, with the document inline
- **AND** the run Step SHALL be executed with a reversible lever

#### Scenario: A document wider than the config is refused

- **GIVEN** the same entry
- **WHEN** the document adds `s3:GetObject`, `*`, another resource, `NotAction`, `Principal`, `Condition`, or `Deny`, or pairs an action with a resource that no one row names
- **THEN** the broker SHALL refuse it with the guard `aws`
- **AND** aws SHALL NOT start

#### Scenario: Another role or another policy operation is refused

- **GIVEN** the same entry
- **WHEN** an agent runs `iam put-role-policy` for another role or profile, or `iam put-user-policy`, `iam attach-role-policy`, or `iam delete-role-policy`
- **THEN** the broker SHALL refuse it and aws SHALL NOT start

#### Scenario: A document outside the Session is refused

- **GIVEN** the same entry
- **WHEN** `--policy-document` is `file://` a path outside the Session or a symlink in scratch that leads out of it
- **THEN** the broker SHALL refuse it and aws SHALL NOT start

#### Scenario: No entry, no role policy

- **GIVEN** a harness config with no `[[aws.policy]]`
- **WHEN** an agent runs `iam put-role-policy`
- **THEN** the broker SHALL refuse it as before and aws SHALL NOT start

#### Scenario: The secret stays refused

- **GIVEN** the same entry, whose rows name `secretsmanager:GetSecretValue`
- **WHEN** an agent in a Session runs `aws secretsmanager get-secret-value --secret-id <id>`
- **THEN** the broker SHALL refuse it as a credential operation and aws SHALL NOT start
