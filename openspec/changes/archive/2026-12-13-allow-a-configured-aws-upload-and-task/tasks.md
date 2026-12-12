## 1. Config

- [x] 1.1 Parse `[[aws.upload]]` and `[[aws.task]]` in the harness config and refuse an entry with a missing field, an account that is not twelve digits, a bucket or prefix that is not a clean S3 name, or a family with a revision

## 2. Broker

- [x] 2.1 Allow `s3 cp` and `s3 sync` from a local source inside the Session, with no symlink leading out, to a configured bucket prefix with its profile
- [x] 2.2 Allow `ecs run-task` for a configured cluster and task family with its profile
- [x] 2.3 Check the profile's account with `aws sts get-caller-identity` before an upload or a task, and hide the Host's secrets other than `~/.aws` from that aws
- [x] 2.4 Record an upload or a task as a reversible run Step, and name the lever

## 3. PATH

- [x] 3.1 Write `path.sh` into each Session's bin and set `BASH_ENV` and `ENV` to it in `agentEnv`

## 4. Prompt and help

- [x] 4.1 Add the upload and task sentence to the prompt, and describe the tables in `c3po harness help`

## 5. Check

- [x] 5.1 Cover the allowed upload, `--dryrun`, another bucket and prefix, a source outside the Session, the allowed and another cluster, `ecs start-task`, `ssm start-session`, another account, and no config, with a fake aws and a temp config, in `harness/aws_test.go`
- [x] 5.2 Cover a script-style PATH with the real aws directory first resolving `aws` to the shim after `BASH_ENV` is sourced
- [x] 5.3 Validate with `openspec validate allow-a-configured-aws-upload-and-task --strict`
- [x] 5.4 Run `env -u SQLX_ENGINE GOWORK=off go test ./harness/...`
