## Why

Production reads work through the `aws` shim, but the production export cannot run, and some reads are refused while a secret read is allowed.

- The database is private. The only host that can open it is one NAT instance, reached with `ssm send-command`. The broker refuses `ssm send-command` by name before `[[aws.upload]]` and `[[aws.task]]` are considered, and neither table can name an instance.
- The classifier applies the change words to every flag's first word, so `logs get-log-events --start-from-head` and any read with `--start-time` are refused as changes.
- `cloudtrail lookup-events`, `sso list-accounts`, `sso list-account-roles`, and `configure get` only read, and are refused.
- `secretsmanager get-secret-value` is allowed as a get, so the secret comes back into the Session. The export reads that secret on the instance, not in the Session.

## What Changes

- A third optional table in `~/.config/c3po/harness/config.toml`, read by the existing loader: `[[aws.command]]` with `profile`, `account`, `instance`, and `document`. The loader refuses an entry with an empty field, an account that is not twelve digits, an instance that is not `i-` and 8 to 17 hexadecimal digits, or a document that holds a space. The c3po repository names no account or instance.
- `ssm send-command` runs when `--profile` is an entry's profile given once, `--instance-ids` is exactly that entry's instance and no other id, and `--document-name` is exactly that entry's document. `--parameters` and `--comment` may be present. A target, another instance, another document, `--cli-input-json`, `--cli-input-yaml`, and any other flag of the operation are refused.
- `ssm get-command-invocation` runs when `--profile` is an entry's profile, `--instance-id` is exactly that entry's instance, and `--command-id` is given once. With no matching entry it is refused.
- Before either, the broker runs `aws sts get-caller-identity --profile <profile>` as it does for an upload or a task, and refuses unless the account is the entry's. A granted command is an executed run Step with a reversible lever. A refusal stays a refused run Step with the guard `aws`.
- `ssm start-session` stays refused by name, with or without an entry. With no `[[aws.command]]` entry, `ssm send-command` is refused as today.
- The change words apply to the operation name only. `--start-from-head` and `--start-time` are allowed on a read. The flag `--delete` stays refused.
- `secretsmanager get-secret-value` is a credential operation, like `sts get-session-token`, and is refused. `rds generate-db-auth-token` stays refused, now as a credential operation.
- `cloudtrail lookup-events`, `sso list-accounts`, `sso list-account-roles`, and `configure get <name>` are reads. `configure get` of `aws_access_key_id`, `aws_secret_access_key`, or `aws_session_token` stays refused. `sso login`, the other `sso` operations, `configure set`, and the rest of `configure` stay refused.
- The prompt says that `ssm send-command` runs only when the harness config names that instance and document and the profile's account matches, that `ssm start-session` stays refused, and that `get-secret-value` stays with the broker.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `harness-runtime`: the broker runs an SSM command the operator's config names, judges a change by the operation name, and refuses a secret read.

## Impact

- Code: `harness/aws.go`, `harness/profile.go`, `harness/levers.go`, `harness/prompt.go`, `harness/command.go`.
- Tests: `harness/aws_test.go`.
- Migration: c3po 5.5.0 becomes 5.6.0. The operator adds the `[[aws.command]]` entry to their own config after the install; this change does not write it and adds no IAM policy.
- A Session already running keeps the broker it started with until it is restarted.
