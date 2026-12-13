## 1. Broker

- [x] 1.1 Run every `aws` request with the operator's aws, environment, and home, outside any Landlock fence, and drop the refusals, the grants, the account check, the policy-document parser, the change words, and the local-path fence
- [x] 1.2 Drop the `[aws]` config tables and the broker's config reread, keeping a config that still holds them loadable
- [x] 1.3 Record each request as an executed run Step with a reversible lever

## 2. Prompt and help

- [x] 2.1 Replace the aws prompt sentences with the one sentence, and update `c3po harness help` and the aws lever

## 3. Check

- [x] 3.1 Cover `s3 sync` to `s3://`, `ecs run-task`, `ssm send-command`, `iam put-role-policy`, `secretsmanager get-secret-value`, and `logs get-log-events --start-from-head` with a fake aws, its stdout in the Session, `~/.aws` unreadable in the sandbox, and an old config loading, in `harness/aws_test.go`
- [x] 3.2 Validate with `openspec validate run-the-operators-aws --strict`
- [x] 3.3 Run `env -u SQLX_ENGINE GOWORK=off go test ./harness/...`
