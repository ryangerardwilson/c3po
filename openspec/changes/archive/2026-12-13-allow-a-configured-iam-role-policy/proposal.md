## Why

The production export runs on the NAT instance as an instance role. That role can open the database port, but it cannot read the RDS secret or write the dump to S3. The operator's admin profile could attach those two permissions with `iam put-role-policy`, but c3po 5.6.0 refuses it before AWS sees it, because `put` is a change word. The Session must not be able to attach an arbitrary policy, and it must not read the secret itself.

## What Changes

- A fourth optional table in `~/.config/c3po/harness/config.toml`, read by the existing loader: `[[aws.policy]]` with `profile`, `account`, and `role`, and one or more `[[aws.policy.allow]]` rows with `action` and `resource`. The loader refuses an empty field, no `allow` row, an account that is not twelve digits, an action that is not `service:Action` with no wildcard, and a resource that is empty, is `*` alone, holds a space, or holds `*` other than as its last character. A resource ending in `*` names that prefix. The c3po repository names no account, role, bucket, or secret.
- `iam put-role-policy` runs when `--role-name` is the entry's role, `--profile` is its profile, `--policy-name` is one plain token, and `--policy-document` is JSON or `file://` a regular file inside the Session, each given once, and no other flag of the operation is present.
- The broker reads the document itself. It must be one object whose only statement list is `Statement`; every statement is `Effect` `Allow` with only `Sid`, `Effect`, `Action`, and `Resource`; and every action and resource pair on a statement is one `allow` row of the entry, compared exactly, with a `*`-ending row covering its prefix. `NotAction`, `NotResource`, `Principal`, `Condition`, `*`, and anything the entry does not name are refused before aws starts. The broker passes aws the document it judged, encoded again, so a file swapped after the read or a repeated JSON key cannot widen it.
- Before it runs, the broker runs `aws sts get-caller-identity --profile <profile>` as it does for an upload, and refuses unless the account is the entry's. A granted policy is an executed run Step with a reversible lever. A refusal stays a refused run Step with the guard `aws`.
- `iam attach-role-policy`, `put-user-policy`, `put-group-policy`, `delete-role-policy`, and every other `put` stay refused. With no `[[aws.policy]]` entry, `put-role-policy` is refused as today. `secretsmanager get-secret-value` stays refused.
- The prompt says that `iam put-role-policy` runs only when the harness config names that role and every action and resource in the document, and that `get-secret-value` stays refused.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `harness-runtime`: the broker attaches an IAM role policy the operator's config names, and nothing wider.

## Impact

- Code: `harness/aws.go`, `harness/profile.go`, `harness/levers.go`, `harness/prompt.go`, `harness/command.go`.
- Tests: `harness/aws_test.go`.
- Migration: c3po 5.6.0 becomes 5.7.0. The operator adds the `[[aws.policy]]` entry to their own config after the install; this change does not write it.
- A Session already running keeps the broker it started with until it is restarted.
