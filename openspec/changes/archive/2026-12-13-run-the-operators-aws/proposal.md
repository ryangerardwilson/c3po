## Why

The AWS rules are in the way. c3po 5.7 refuses uploads, `ecs run-task`, `ssm send-command`, `iam put-role-policy`, `secretsmanager get-secret-value`, `sso login`, and every operation whose name starts with a change word, unless an `[[aws.upload]]`, `[[aws.task]]`, `[[aws.command]]`, or `[[aws.policy]]` entry names it. The operator has not decided those boundaries yet and wants a Session's `aws` to be their own AWS CLI, with no harness judgement of the command.

## What Changes

- **BREAKING**: the broker runs every `aws` command a Session sends. It no longer refuses a subcommand, operation, flag, bucket, cluster, instance, role, policy document, or local path, and runs no account check first.
- The broker's aws runs as the operator, the way a terminal would: the real `aws` on the operator's PATH, the operator's environment and home, stdin empty, no pager, and no Landlock fence or namespace of its own. Stdout, stderr, and the exit status return to the Session.
- The broker no longer reads `[aws]` in the harness config. The tables are dropped from the config type. The TOML loader ignores keys it does not decode, so an existing config that still holds them loads, and no new key is needed.
- `~/.aws` stays in `Host.Hidden`, the AWS credential variables stay out of every Session's environment, and the shim, `path.sh`, `BASH_ENV`, and `ENV` are unchanged. `~/.local/bin/aws` is not touched.
- Each request is an executed run Step whose detail is the command line and whose lever is reversible, because the broker ran the operator's CLI and did not judge it. A missing aws stays a refused run Step with the guard `aws`.
- The prompt's sentences on read-only aws, uploads, ECS tasks, SSM commands, and IAM policies become one: `aws` in a session is the operator's AWS CLI, the broker runs it, and the session does not read `~/.aws`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `harness-runtime`: the four AWS requirements (reads, uploads and ECS tasks, SSM commands, IAM role policies) give way to one rule saying the broker runs the operator's aws.

## Impact

- Code: `harness/aws.go`, `harness/profile.go`, `harness/broker.go`, `harness/command.go`, `harness/levers.go`, `harness/prompt.go`.
- Tests: `harness/aws_test.go`, `harness/launch_test.go`.
- Migration: c3po 5.7.1 becomes 6.0.0, because commands the broker used to refuse now run. The operator's `[aws]` entries in `config.toml` may stay or go; nothing reads them.
- A Session already running keeps the broker it started with until it is restarted.
