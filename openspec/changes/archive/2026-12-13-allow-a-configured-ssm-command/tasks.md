## 1. Config

- [x] 1.1 Parse `[[aws.command]]` in the harness config and refuse an entry with an empty field, an account that is not twelve digits, an instance that is not `i-` and 8 to 17 hexadecimal digits, or a document that holds a space

## 2. Broker

- [x] 2.1 Allow `ssm send-command` for a configured instance and document, and `ssm get-command-invocation` for a configured instance, with the entry's profile, after the account check, as a reversible run Step
- [x] 2.2 Keep `ssm start-session` refused by name, and `ssm send-command` refused with no entry
- [x] 2.3 Apply the change words to the operation name only, and keep refusing the flag `--delete`
- [x] 2.4 Refuse `secretsmanager get-secret-value` as a credential operation, and allow `cloudtrail lookup-events`, `sso list-accounts`, `sso list-account-roles`, and `configure get`

## 3. Prompt and help

- [x] 3.1 Add the SSM sentence to the prompt, and describe the table in `c3po harness help` and the aws lever

## 4. Check

- [x] 4.1 Cover the configured command, another instance, another document, a second instance id, `get-command-invocation`, `start-session`, and no entry, with a fake aws and a temp config, in `harness/aws_test.go`
- [x] 4.2 Cover `--start-from-head`, `--start-time`, `get-secret-value`, `cloudtrail lookup-events`, `sso list-account-roles`, `configure get`, `configure set`, and `sso login`
- [x] 4.3 Validate with `openspec validate allow-a-configured-ssm-command --strict`
- [x] 4.4 Run `env -u SQLX_ENGINE GOWORK=off go test ./harness/...`
