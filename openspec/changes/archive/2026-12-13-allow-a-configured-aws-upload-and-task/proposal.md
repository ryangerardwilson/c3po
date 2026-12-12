## Why

A rebuild Session logs in and reads through the `aws` shim, but it cannot finish `import:legacy`. Three things stop it.

- `command -v aws` in the Session is `~/.local/bin/aws`, a symlink to the real CLI. A shell that prepends `~/.local/bin` after the harness set PATH (a bashrc, mise) hides the shim. The real CLI cannot read `~/.aws`, so `--profile rebuild` fails with "The config profile (rebuild) could not be found".
- `s3 cp` and `s3 sync` to an `s3://` destination are refused as uploads, `--dryrun` included. The rebuild task reads `s3://rebuild-uploads-386c363/legacy-import/`, and the source files are in the Session's scratch.
- `ecs run-task` is refused because the operation starts with `run`. The database is private and the task role is what the rebuild config accepts, so `import:legacy` has to run as that ECS task.

## What Changes

- Two optional tables in `~/.config/c3po/harness/config.toml`, read by the existing loader: `[[aws.upload]]` with `profile`, `account`, `bucket`, and `prefix`, and `[[aws.task]]` with `profile`, `account`, `cluster`, and `family`. The c3po repository names no bucket, cluster, or account. With neither table, every upload and every `run` stays refused as today.
- `s3 cp` and `s3 sync`, `--dryrun` included, upload when the source is a local path inside the Session's scratch, build, or worktree directory that neither is nor holds a symlink leading out of them, the destination is `s3://<bucket>/<prefix>...` for one `[[aws.upload]]` entry, and `--profile` is that entry's profile.
- `ecs run-task` runs when `--cluster` is an `[[aws.task]]` cluster, `--task-definition` is that entry's family or `family:revision`, and `--profile` is that entry's profile. Other flags, such as `--region`, `--launch-type`, `--network-configuration`, and `--overrides`, may be present. `ecs start-task`, `ecs stop-task`, `ec2 run-instances`, `ssm start-session`, and every other `run` stay refused.
- Before an upload or a task, the broker runs `aws sts get-caller-identity --profile <profile>` with the operator's environment and refuses unless the account is exactly the entry's.
- The broker runs an upload or a task with the Host's secrets other than `~/.aws` hidden from aws.
- An upload or a task is an executed run Step whose detail is the command line and whose lever is reversible. A refusal stays a refused run Step with the guard `aws`.
- Each Session's bin holds `path.sh`, which puts the bin back first on PATH. The Session's environment sets `BASH_ENV` and `ENV` to it, so a bash or sh script started after a shell prepended `~/.local/bin` still finds the shim. `agentEnv` keeps the bin first on PATH.
- The prompt says that an upload and `ecs run-task` run only when the operator's harness config names that bucket prefix or that cluster and task family and the profile's account matches, that every other upload and every other `run` stay refused, and that inside a Session `aws` is the shim even when `~/.local/bin` is also on PATH.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `harness-runtime`: the broker runs an upload or an ECS task the operator's config names, and a Session's scripts find the `aws` shim before `~/.local/bin/aws`.

## Impact

- Code: `harness/aws.go`, `harness/profile.go`, `harness/policy.go`, `harness/session.go`, `harness/shim.go`, `harness/levers.go`, `harness/prompt.go`, `harness/command.go`.
- Tests: `harness/aws_test.go`.
- The operator adds the `[[aws.upload]]` and `[[aws.task]]` entries to their own config after the install; this change does not write them.
- A Session already running keeps the broker and the PATH it started with until it is restarted.
