## 1. Config

- [x] 1.1 Parse `[[aws.policy]]` and `[[aws.policy.allow]]` in the harness config and refuse an empty field, no `allow` row, an account that is not twelve digits, an action that is not `service:Action` with no wildcard, and a resource that is empty, `*` alone, holds a space, or holds `*` other than last

## 2. Broker

- [x] 2.1 Allow `iam put-role-policy` for a configured role and profile, with one plain policy name and one document, JSON or `file://` a regular file inside the Session
- [x] 2.2 Judge the document: one object, `Statement` only, `Allow` statements with only `Sid`, `Effect`, `Action`, and `Resource`, and every action and resource pair one row of the entry; pass aws the judged document encoded again
- [x] 2.3 Run the account check first, record a reversible run Step, and keep every other `put`, `attach-role-policy`, and `get-secret-value` refused

## 3. Prompt and help

- [x] 3.1 Add the role policy sentence to the prompt, and describe the table in `c3po harness help` and the aws lever

## 4. Check

- [x] 4.1 Cover the configured document, a wider action, `*`, another resource, another role, `put-user-policy`, `get-secret-value`, and no entry, with a fake aws and a temp config, in `harness/aws_test.go`
- [x] 4.2 Validate with `openspec validate allow-a-configured-iam-role-policy --strict`
- [x] 4.3 Run `env -u SQLX_ENGINE GOWORK=off go test ./harness/...`
