package harness

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeAWS is the aws on the broker's PATH. It records each run, answers
// sts get-caller-identity --profile <p> with the account in
// ~/.aws/account-<p>, says whether it sees the Session, the home it reads,
// the profiles there, and a session-supplied secret, tries to write the
// home outside ~/.aws, and writes an object for a download with s3 cp.
const fakeAWS = `#!/bin/sh
echo "$*" >> "$HOME/.aws/runs"
if [ "$1 $2 $3" = "sts get-caller-identity --profile" ]; then
	echo "{\"Account\": \"$(cat "$HOME/.aws/account-$4")\"}"
	exit 0
fi
echo "broker=${C3PO_BROKER:-none} home=$HOME secret=${AWS_SECRET_ACCESS_KEY:-none}"
echo "config=$(cat "$HOME/.aws/config")"
echo "ssh=$(cat "$HOME/.ssh/id_ed25519" 2>/dev/null || echo hidden)"
if (: > "$HOME/escaped") 2>/dev/null; then echo escaped=yes; else echo escaped=no; fi
case "$1 $2 $4" in
"s3 cp s3://"*) ;;
"s3 cp "*) echo object > "$4" ;;
esac
echo "fake aws $*"
`

// awsWorld is a world whose broker PATH has the fake aws and whose home
// has a stand-in ~/.aws/config; runs is the file the fake records in.
func awsWorld(t *testing.T) (*world, string) {
	t.Helper()
	w := newWorld(t)
	bin := t.TempDir()
	writeFile(t, filepath.Join(bin, "aws"), fakeAWS)
	if err := os.Chmod(filepath.Join(bin, "aws"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(w.home, ".aws", "config"), "[profile stand-in]\n")
	for i, kv := range w.broker.Env {
		if strings.HasPrefix(kv, "PATH=") {
			w.broker.Env[i] = "PATH=" + bin + ":" + strings.TrimPrefix(kv, "PATH=")
		}
	}
	return w, filepath.Join(w.home, ".aws", "runs")
}

// Inside a Session, aws reaches the broker through the aws shim. The fake
// aws runs outside the sandbox in the temp home, reads its ~/.aws, gets no
// session-supplied secret, and cannot write the home outside ~/.aws; the
// Session cannot read ~/.aws; the Step is verified.
func TestAWSReadRunsThroughTheBroker(t *testing.T) {
	needLandlock(t)
	w, runs := awsWorld(t)
	s := w.session()
	out, code := w.inside(s, s.Worktree, "sh", "-c", "AWS_SECRET_ACCESS_KEY=session-supplied aws s3 ls --profile stand-in")
	for _, want := range []string{"broker=none home=" + w.home + " secret=none", "config=[profile stand-in]", "escaped=no", "fake aws s3 ls --profile stand-in"} {
		if code != 0 || !strings.Contains(out, want) {
			t.Fatalf("aws s3 ls: %d, no %q in %s", code, want, out)
		}
	}
	if real, _ := os.UserHomeDir(); strings.Contains(out, "home="+real+" ") {
		t.Fatalf("aws read the operator's real home: %s", out)
	}
	if got := readFile(t, runs); got != "s3 ls --profile stand-in\n" {
		t.Fatalf("aws ran %q", got)
	}
	for _, argv := range [][]string{{"cat", filepath.Join(w.home, ".aws", "config")}, {"ls", filepath.Join(w.home, ".aws")}} {
		if out, code := w.inside(s, s.Worktree, argv...); code == 0 || strings.Contains(out, "stand-in") {
			t.Fatalf("%v: ~/.aws is readable in the Session: %d %s", argv, code, out)
		}
	}
	if n, err := countWhere("harness_step", "session_id = "+q(s.ID)+" AND action = 'run' AND outcome = 'executed' AND detail = 'aws s3 ls --profile stand-in'"); err != nil || n != 1 {
		t.Fatalf("step %d %v", n, err)
	}
	checks, err := stepChecks(s.ID, "run")
	if err != nil || len(checks) != 3 || checks[0].Name != "aws" || checks[2] != lever(leverVerified) {
		t.Fatalf("checks: %+v %v", checks, err)
	}
}

// aws login and every other write to ~/.aws or the account is refused
// with the guard aws, and the fake aws never starts.
func TestAWSLoginAndChangesAreRefused(t *testing.T) {
	needLandlock(t)
	w, runs := awsWorld(t)
	s := w.session()
	logins := []string{"aws login", "aws sso login --profile stand-in", "aws configure set region x", "aws configure", "aws logout"}
	changes := []string{"aws s3 rm s3://b/k", "aws ec2 terminate-instances --instance-ids i-1", "aws ssm start-session --target i-1",
		"aws ssm send-command --instance-ids i-1", "aws s3 cp ./a.txt s3://b/k", "aws s3 sync s3://b/p . --delete",
		"aws sts assume-role --role-arn r --role-session-name x", "aws s3 ls --endpoint-url https://example.com"}
	for _, line := range append(append([]string{}, logins...), changes...) {
		out, code := w.inside(s, s.Worktree, "sh", "-c", line)
		if code == 0 || !strings.Contains(out, "does not run it") || strings.Contains(out, "fake aws") || strings.Contains(out, "root-owned") {
			t.Fatalf("%s: %d %s", line, code, out)
		}
		if strings.Contains(line, "log") && !strings.Contains(out, "the operator runs aws login in their own terminal") {
			t.Fatalf("%s does not send the operator to their terminal: %s", line, out)
		}
	}
	if _, err := os.Stat(runs); !os.IsNotExist(err) {
		t.Fatalf("aws ran for a refusal: %q", readFile(t, runs))
	}
	want := len(logins) + len(changes)
	if n, err := countWhere("harness_check", "session_id = "+q(s.ID)+" AND name = 'aws' AND result = 'refused'"); err != nil || n != want {
		t.Fatalf("refused checks %d, want %d: %v", n, want, err)
	}
}

// s3 cp writes only inside the Session's writable directories: a path
// outside, a relative path that climbs out, and a symlink that leads out
// are refused before aws starts.
func TestAWSLocalPathOutsideTheSessionIsRefused(t *testing.T) {
	needLandlock(t)
	w, runs := awsWorld(t)
	s := w.session()
	inside := filepath.Join(s.Scratch, "k.csv")
	if out, code := w.inside(s, s.Worktree, "sh", "-c", "aws s3 cp s3://b/k "+inside); code != 0 || readFile(t, inside) != "object\n" {
		t.Fatalf("a download into scratch: %d %s", code, out)
	}
	link := filepath.Join(s.Scratch, "link")
	if out, code := w.inside(s, s.Worktree, "ln", "-s", w.home, link); code != 0 {
		t.Fatalf("ln: %d %s", code, out)
	}
	for _, line := range []string{
		"aws s3 cp s3://b/k " + filepath.Join(w.home, "k.csv"),
		"aws s3 cp s3://b/k ../../../k.csv",
		"aws s3 cp s3://b/k " + filepath.Join(link, "k.csv"),
		"aws s3 sync s3://b/p " + w.home,
		"aws s3api get-object --bucket b --key k " + filepath.Join(w.home, "k.csv"),
		"aws dynamodb get-item --cli-input-json file://" + filepath.Join(w.home, ".ssh", "id_ed25519"),
	} {
		out, code := w.inside(s, s.Worktree, "sh", "-c", line)
		if code == 0 || !strings.Contains(out, "outside this Session's scratch, build, and worktree") || strings.Contains(out, "fake aws") {
			t.Fatalf("%s: %d %s", line, code, out)
		}
	}
	if _, err := os.Stat(filepath.Join(w.home, "k.csv")); !os.IsNotExist(err) {
		t.Fatalf("aws wrote the home: %v", err)
	}
	if got := readFile(t, runs); got != "s3 cp s3://b/k "+inside+"\n" {
		t.Fatalf("aws ran %q", got)
	}
}

func TestAWSOutsideASessionRunsAWS(t *testing.T) {
	w, runs := awsWorld(t)
	shims := t.TempDir()
	self, _ := os.Executable()
	if err := writeShim(shims, "aws", self, "harness aws"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", shims+":"+envValue(w.broker.Env, "PATH"))
	t.Setenv("HOME", w.home)
	out, err := exec.Command(filepath.Join(shims, "aws"), "login").CombinedOutput()
	if err != nil || !strings.Contains(string(out), "fake aws login") {
		t.Fatalf("outside a Session: %v %s", err, out)
	}
	if got := readFile(t, runs); got != "login\n" {
		t.Fatalf("aws ran %q", got)
	}
}

func TestAWSRefusal(t *testing.T) {
	for _, line := range []string{"", "help", "--version", "s3 help", "ec2 describe-instances help", "configure list-profiles",
		"sts get-caller-identity --profile ade", "--profile ade sts get-caller-identity", "s3 ls --profile ade",
		"s3 ls s3://b/p --recursive", "s3 cp s3://b/k out.csv --profile ade", "s3 cp s3://b/k -", "s3 sync s3://b/p ./data --exclude *.tmp",
		"ec2 describe-instances --instance-ids i-1 i-2", "logs get-log-events --log-group-name /aws/lambda/x --log-stream-name s",
		"ssm get-parameter --name /prod/db --with-decryption", "s3api head-object --bucket b --key k", "iam list-roles --starting-token t",
		"ec2 describe-instances --run-x", "logs get-log-events --log-group-name g --log-stream-name s --start-from-head",
		"logs get-log-events --log-group-name g --log-stream-name s --start-time 1765000000000", "cloudtrail lookup-events --start-time 2026-12-01",
		"sso list-accounts --access-token t", "sso list-account-roles --account-id 123456789012 --access-token t",
		"configure get sso_role_name", "configure get region --profile ade"} {
		if why, _ := awsRefusal(strings.Fields(line), awsConfig{}); why != "" {
			t.Errorf("%q refused: %s", line, why)
		}
	}
	for _, line := range []string{"login", "logout", "sso login", "configure", "configure set region x", "configure list",
		"configure export-credentials --profile ade", "history list", "s3 rm s3://b/k", "s3 mb s3://b", "s3 rb s3://b", "s3 mv s3://b/k x",
		"s3 cp x s3://b/k", "s3 cp s3://a/k s3://b/k", "s3 sync . s3://b", "s3 sync s3://b/p . --delete", "s3 presign s3://b/k",
		"ec2 run-instances", "ec2 stop-instances", "ec2 start-instances", "ec2 terminate-instances", "ec2 modify-instance-attribute",
		"lambda invoke --function-name f out", "s3api put-object --bucket b", "s3api upload-part", "deploy create-deployment",
		"cloudformation deploy", "cloudformation update-stack", "ssm start-session --target i", "ssm send-command",
		"sts assume-role --role-arn r", "sts get-session-token", "ecr get-login-password", "eks get-token --cluster-name c",
		"kms decrypt --ciphertext-blob x", "ec2 describe-instances --endpoint-url http://x", "--debug sts get-caller-identity",
		"--frob ec2 describe-instances", "ec2", "secretsmanager get-secret-value --secret-id prod/db",
		"rds generate-db-auth-token --hostname h --port 5432 --username u", "logs start-export-task --log-group-name g",
		"ssm get-command-invocation --command-id c --instance-id i-0123456789abcdef0", "sso get-role-credentials",
		"configure get aws_secret_access_key", "configure get profile.ade.aws_session_token", "configure get", "configure list-profiles x"} {
		if why, _ := awsRefusal(strings.Fields(line), awsConfig{}); why == "" {
			t.Errorf("%q was not refused", line)
		}
	}
	if why, _ := awsRefusal([]string{"login"}, awsConfig{}); strings.Contains(why, "root") {
		t.Errorf("the login refusal blames ownership: %s", why)
	}
}

func TestSessionEnvHasNoAWSCredential(t *testing.T) {
	w := newWorld(t)
	s := w.session()
	base := []string{"PATH=/usr/bin", "AWS_ACCESS_KEY_ID=a", "AWS_SECRET_ACCESS_KEY=b", "AWS_SESSION_TOKEN=c",
		"AWS_SHARED_CREDENTIALS_FILE=d", "AWS_REGION=ap-south-1"}
	env := strings.Join(s.agentEnv(base, nil, nil), "\n")
	for _, name := range awsCredentialEnv {
		if strings.Contains(env, name+"=") {
			t.Errorf("%s reaches the Session", name)
		}
	}
	if !strings.Contains(env, "AWS_REGION=ap-south-1") {
		t.Errorf("AWS_REGION was dropped")
	}
	if _, err := os.Stat(filepath.Join(s.bin(), "aws")); err != nil {
		t.Errorf("no aws shim: %v", err)
	}
}

func TestPromptNamesAWS(t *testing.T) {
	for _, fact := range []string{"`aws --profile <name> ...`", "the operator's AWS profiles", "you do not read `~/.aws`", "`aws login` is run by the operator in their own terminal",
		"An upload and `ecs run-task` run only when the operator's harness config names that bucket prefix or that cluster and task family, and the profile's account matches.",
		"Every other upload and every other `run` stay refused.", "Inside a session, `aws` is the shim even when `~/.local/bin` is also on `PATH`.",
		"`ssm send-command` runs only when the harness config names that instance and document and the profile's account matches, and `ssm start-session` stays refused.",
		"`get-secret-value` stays with the broker."} {
		if !strings.Contains(agentPrompt, fact) {
			t.Errorf("the prompt does not say %q", fact)
		}
	}
}

// awsGrantConfig is the harness config the upload and task tests load: an
// upload prefix and a task for the profile rebuild, and an upload prefix
// for the profile other, whose fake identity is another account.
const awsGrantConfig = `
[[aws.upload]]
profile = "rebuild"
account = "490164024017"
bucket = "rebuild-uploads-386c363"
prefix = "legacy-import/"

[[aws.upload]]
profile = "other"
account = "490164024017"
bucket = "rebuild-uploads-386c363"
prefix = "other-import/"

[[aws.task]]
profile = "rebuild"
account = "490164024017"
cluster = "ade-rebuild"
family = "ade-rebuild-api"

[[aws.task]]
profile = "other"
account = "490164024017"
cluster = "other-cluster"
family = "ade-rebuild-api"
`

// awsGrantWorld is awsWorld with awsGrantConfig loaded from a temp config
// file, the fake identities of rebuild and other, and a Session whose
// scratch holds legacy/a.csv.
func awsGrantWorld(t *testing.T) (*world, *Session, string) {
	t.Helper()
	w, runs := awsWorld(t)
	path := filepath.Join(t.TempDir(), "config.toml")
	writeFile(t, path, awsGrantConfig)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	w.broker.Config.AWS = cfg.AWS
	writeFile(t, filepath.Join(w.home, ".aws", "account-rebuild"), "490164024017\n")
	writeFile(t, filepath.Join(w.home, ".aws", "account-other"), "111111111111\n")
	s := w.session()
	writeFile(t, filepath.Join(s.Scratch, "legacy", "a.csv"), "id\n1\n")
	return w, s, runs
}

// An upload to the configured prefix, --dryrun too, runs after the
// identity check, and its Step is reversible with the account checked.
func TestAWSConfiguredUploadRuns(t *testing.T) {
	needLandlock(t)
	w, s, runs := awsGrantWorld(t)
	src := filepath.Join(s.Scratch, "legacy")
	sync := []string{"s3", "sync", src, "s3://rebuild-uploads-386c363/legacy-import/", "--profile", "rebuild"}
	dry := []string{"s3", "cp", "legacy/a.csv", "s3://rebuild-uploads-386c363/legacy-import/a.csv", "--dryrun", "--profile", "rebuild"}
	for _, args := range [][]string{sync, dry} {
		if out, code := w.inside(s, s.Scratch, append([]string{"aws"}, args...)...); code != 0 || !strings.Contains(out, "fake aws "+strings.Join(args, " ")) || !strings.Contains(out, "ssh=hidden") {
			t.Fatalf("%v: %d %s", args, code, out)
		}
	}
	identity := "sts get-caller-identity --profile rebuild --output json\n"
	if got, want := readFile(t, runs), identity+strings.Join(sync, " ")+"\n"+identity+strings.Join(dry, " ")+"\n"; got != want {
		t.Fatalf("aws ran %q, want %q", got, want)
	}
	checks, err := stepChecks(s.ID, "run")
	if err != nil || len(checks) != 8 || checks[1] != (Check{Name: "account", Result: "passed", Detail: "490164024017"}) || checks[3] != lever(leverReversible) {
		t.Fatalf("checks: %+v %v", checks, err)
	}
}

// An upload to another bucket or prefix, from outside the Session, through
// a symlink out of it, or with the wrong profile does not start aws.
func TestAWSUploadOutsideTheConfigIsRefused(t *testing.T) {
	needLandlock(t)
	w, s, runs := awsGrantWorld(t)
	src := filepath.Join(s.Scratch, "legacy")
	writeFile(t, filepath.Join(s.Scratch, "leaky", "a.csv"), "id\n")
	if err := os.Symlink(filepath.Join(w.home, ".ssh"), filepath.Join(s.Scratch, "leaky", "keys")); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"s3", "sync", src, "s3://another-bucket/legacy-import/", "--profile", "rebuild"},
		{"s3", "sync", src, "s3://rebuild-uploads-386c363/elsewhere/", "--profile", "rebuild"},
		{"s3", "sync", src, "s3://rebuild-uploads-386c363/legacy-import/../elsewhere/", "--profile", "rebuild"},
		{"s3", "sync", src, "s3://rebuild-uploads-386c363/legacy-import/", "--profile", "other"},
		{"s3", "sync", src, "s3://rebuild-uploads-386c363/legacy-import/"},
		{"s3", "sync", filepath.Join(w.home, ".ssh"), "s3://rebuild-uploads-386c363/legacy-import/", "--profile", "rebuild"},
		{"s3", "sync", filepath.Join(s.Scratch, "leaky"), "s3://rebuild-uploads-386c363/legacy-import/", "--profile", "rebuild"},
		{"s3", "cp", "s3://another-bucket/k", "s3://rebuild-uploads-386c363/legacy-import/k", "--profile", "rebuild"},
		{"s3", "sync", src, "s3://rebuild-uploads-386c363/legacy-import/", "--profile", "rebuild", "--delete"},
		{"s3", "mv", src + "/a.csv", "s3://rebuild-uploads-386c363/legacy-import/a.csv", "--profile", "rebuild"},
	} {
		awsRefused(t, w, s, args)
	}
	if _, err := os.Stat(runs); !os.IsNotExist(err) {
		t.Fatalf("aws ran for a refusal: %q", readFile(t, runs))
	}
}

// awsRefused runs aws args in s and fails unless the broker refused it.
func awsRefused(t *testing.T, w *world, s *Session, args []string) {
	t.Helper()
	out, code := w.inside(s, s.Scratch, append([]string{"aws"}, args...)...)
	if code == 0 || !strings.Contains(out, "does not run it") || strings.Contains(out, "fake aws") {
		t.Fatalf("%v: %d %s", args, code, out)
	}
}

// A profile whose identity is another account runs only the identity
// check, for an upload and for a task.
func TestAWSOtherAccountIsRefused(t *testing.T) {
	needLandlock(t)
	w, s, runs := awsGrantWorld(t)
	upload := []string{"s3", "sync", filepath.Join(s.Scratch, "legacy"), "s3://rebuild-uploads-386c363/other-import/", "--profile", "other"}
	task := []string{"ecs", "run-task", "--cluster", "other-cluster", "--task-definition", "ade-rebuild-api", "--profile", "other"}
	for _, args := range [][]string{upload, task} {
		out, _ := w.inside(s, s.Scratch, append([]string{"aws"}, args...)...)
		if !strings.Contains(out, "--profile other is account 111111111111, not the account 490164024017") {
			t.Fatalf("%v: %s", args, out)
		}
		awsRefused(t, w, s, args)
	}
	identity := "sts get-caller-identity --profile other --output json\n"
	if got := readFile(t, runs); got != strings.Repeat(identity, 4) {
		t.Fatalf("aws ran %q", got)
	}
	if n, err := countWhere("harness_check", "session_id = "+q(s.ID)+" AND name = 'aws' AND result = 'refused'"); err != nil || n != 4 {
		t.Fatalf("refused checks %d: %v", n, err)
	}
}

// ecs run-task for the configured cluster and family runs with the
// script's other flags; another cluster, family, start-task, stop-task,
// run-instances, and ssm start-session do not start aws.
func TestAWSConfiguredTaskRuns(t *testing.T) {
	needLandlock(t)
	w, s, runs := awsGrantWorld(t)
	task := []string{"ecs", "run-task", "--cluster", "ade-rebuild", "--task-definition", "ade-rebuild-api:7", "--launch-type", "FARGATE",
		"--network-configuration", "awsvpcConfiguration={subnets=[subnet-1],assignPublicIp=DISABLED}",
		"--overrides", `{"containerOverrides":[{"name":"api","command":["npm","run","import:legacy"]}]}`, "--region", "ap-south-1", "--profile", "rebuild"}
	for _, args := range [][]string{
		{"ecs", "run-task", "--cluster", "another", "--task-definition", "ade-rebuild-api", "--profile", "rebuild"},
		{"ecs", "run-task", "--cluster", "ade-rebuild", "--task-definition", "another-family", "--profile", "rebuild"},
		{"ecs", "run-task", "--cluster", "ade-rebuild", "--task-definition", "arn:aws:ecs:ap-south-1:490164024017:task-definition/ade-rebuild-api:7", "--profile", "rebuild"},
		{"ecs", "run-task", "--cluster", "ade-rebuild", "--task-definition", "ade-rebuild-api"},
		{"ecs", "start-task", "--cluster", "ade-rebuild", "--task-definition", "ade-rebuild-api", "--container-instances", "c", "--profile", "rebuild"},
		{"ecs", "stop-task", "--cluster", "ade-rebuild", "--task", "t", "--profile", "rebuild"},
		{"ec2", "run-instances", "--image-id", "ami-1", "--profile", "rebuild"},
		{"ssm", "start-session", "--target", "i-1", "--profile", "rebuild"},
	} {
		awsRefused(t, w, s, args)
	}
	if _, err := os.Stat(runs); !os.IsNotExist(err) {
		t.Fatalf("aws ran for a refusal: %q", readFile(t, runs))
	}
	if out, code := w.inside(s, s.Scratch, append([]string{"aws"}, task...)...); code != 0 || !strings.Contains(out, "fake aws ecs run-task --cluster ade-rebuild") {
		t.Fatalf("run-task: %d %s", code, out)
	}
	if got := readFile(t, runs); got != "sts get-caller-identity --profile rebuild --output json\n"+strings.Join(task, " ")+"\n" {
		t.Fatalf("aws ran %q", got)
	}
	if n, err := countWhere("harness_step", "session_id = "+q(s.ID)+" AND action = 'run' AND outcome = 'executed' AND detail = "+q("aws "+strings.Join(task, " "))); err != nil || n != 1 {
		t.Fatalf("step %d %v", n, err)
	}
}

// With no [[aws.upload]] or [[aws.task]], an upload and run-task are
// refused as before and aws never starts.
func TestAWSWithNoEntryRefusesUploadAndTask(t *testing.T) {
	needLandlock(t)
	w, runs := awsWorld(t)
	writeFile(t, filepath.Join(w.home, ".aws", "account-rebuild"), "490164024017\n")
	s := w.session()
	writeFile(t, filepath.Join(s.Scratch, "legacy", "a.csv"), "id\n")
	for _, args := range [][]string{
		{"s3", "sync", filepath.Join(s.Scratch, "legacy"), "s3://rebuild-uploads-386c363/legacy-import/", "--profile", "rebuild"},
		{"s3", "cp", filepath.Join(s.Scratch, "legacy", "a.csv"), "s3://rebuild-uploads-386c363/legacy-import/a.csv", "--dryrun", "--profile", "rebuild"},
		{"ecs", "run-task", "--cluster", "ade-rebuild", "--task-definition", "ade-rebuild-api", "--profile", "rebuild"},
	} {
		awsRefused(t, w, s, args)
	}
	if _, err := os.Stat(runs); !os.IsNotExist(err) {
		t.Fatalf("aws ran for a refusal: %q", readFile(t, runs))
	}
}

func TestAWSConfigCheck(t *testing.T) {
	good := awsUpload{Profile: "p", Account: "490164024017", Bucket: "b-1", Prefix: "x/"}
	task := awsTask{Profile: "p", Account: "490164024017", Cluster: "c", Family: "f"}
	command := awsSSMCommand{Profile: "p", Account: "123456789012", Instance: "i-0123456789abcdef0", Document: "AWS-RunShellScript"}
	if err := (awsConfig{Uploads: []awsUpload{good}, Tasks: []awsTask{task}, Commands: []awsSSMCommand{command}}).check(); err != nil {
		t.Fatal(err)
	}
	bad := []awsConfig{
		{Uploads: []awsUpload{{Profile: "p", Account: "490164024017", Bucket: "b-1"}}},
		{Uploads: []awsUpload{{Profile: "p", Account: "4901", Bucket: "b-1", Prefix: "x/"}}},
		{Uploads: []awsUpload{{Profile: "p", Account: "490164024017", Bucket: "B_1", Prefix: "x/"}}},
		{Uploads: []awsUpload{{Profile: "p", Account: "490164024017", Bucket: "b-1", Prefix: "x"}}},
		{Uploads: []awsUpload{{Profile: "p", Account: "490164024017", Bucket: "b-1", Prefix: "x/../"}}},
		{Uploads: []awsUpload{{Profile: "p", Account: "490164024017", Bucket: "b-1", Prefix: "/"}}},
		{Tasks: []awsTask{{Profile: "p", Account: "490164024017", Cluster: "c"}}},
		{Tasks: []awsTask{{Profile: "p", Account: "490164024017", Cluster: "c", Family: "f:3"}}},
		{Commands: []awsSSMCommand{{Profile: "p", Account: "123456789012", Instance: "i-0123456789abcdef0"}}},
		{Commands: []awsSSMCommand{{Profile: "p", Account: "1234", Instance: "i-0123456789abcdef0", Document: "d"}}},
		{Commands: []awsSSMCommand{{Profile: "p", Account: "123456789012", Instance: "i-0123", Document: "d"}}},
		{Commands: []awsSSMCommand{{Profile: "p", Account: "123456789012", Instance: "i-0123456789abcdefg", Document: "d"}}},
		{Commands: []awsSSMCommand{{Profile: "p", Account: "123456789012", Instance: "0123456789abcdef0", Document: "d"}}},
		{Commands: []awsSSMCommand{{Profile: "p", Account: "123456789012", Instance: "i-0123456789abcdef0", Document: "AWS RunShellScript"}}},
	}
	for _, c := range bad {
		if err := c.check(); err == nil {
			t.Errorf("%+v was not refused", c)
		}
	}
}

// A script started with a PATH that puts the real aws first, as after a
// bashrc prepends ~/.local/bin, finds the Session's shim once bash sources
// BASH_ENV; without BASH_ENV it would find the real aws.
func TestAScriptFindsTheAWSShimFirst(t *testing.T) {
	w := newWorld(t)
	s := w.session()
	local := t.TempDir()
	writeFile(t, filepath.Join(local, "aws"), "#!/bin/sh\necho real aws\n")
	if err := os.Chmod(filepath.Join(local, "aws"), 0o755); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(t.TempDir(), "script.sh")
	writeFile(t, script, "command -v aws\n")
	env := s.agentEnv([]string{"PATH=/usr/bin:/bin", "BASH_ENV=/elsewhere", "ENV=/elsewhere"}, nil, nil)
	file := filepath.Join(s.bin(), pathFile)
	if envValue(env, "BASH_ENV") != file || envValue(env, "ENV") != file || !strings.HasPrefix(envValue(env, "PATH"), s.bin()+":") {
		t.Fatalf("env: %v", env)
	}
	if info, err := os.Stat(file); err != nil || info.Mode()&0o111 != 0 {
		t.Fatalf("%s: %v %v", file, info, err)
	}
	prepended := "PATH=" + local + ":" + envValue(env, "PATH")
	for _, c := range []struct{ bashEnv, want string }{{file, filepath.Join(s.bin(), "aws")}, {"", filepath.Join(local, "aws")}} {
		cmd := exec.Command("bash", script)
		cmd.Env = append(append([]string{}, env...), prepended, "BASH_ENV="+c.bashEnv)
		out, err := cmd.CombinedOutput()
		if err != nil || strings.TrimSpace(string(out)) != c.want {
			t.Fatalf("BASH_ENV=%q: %v %q, want %s", c.bashEnv, err, out, c.want)
		}
	}
}

func TestAWSGrant(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	writeFile(t, path, awsGrantConfig)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"s3 sync legacy s3://rebuild-uploads-386c363/legacy-import/ --profile rebuild",
		"--profile rebuild s3 cp a.csv s3://rebuild-uploads-386c363/legacy-import/x/a.csv --dryrun",
		"ecs run-task --cluster ade-rebuild --task-definition ade-rebuild-api --profile rebuild",
		"ecs run-task --cluster=ade-rebuild --task-definition=ade-rebuild-api:12 --profile=rebuild --launch-type FARGATE --count 1"} {
		if why, grant := awsRefusal(strings.Fields(line), cfg.AWS); why != "" || grant == nil || grant.profile != "rebuild" || grant.account != "490164024017" {
			t.Errorf("%q: %q %+v", line, why, grant)
		}
	}
	for _, line := range []string{"s3 sync legacy s3://rebuild-uploads-386c363/legacy-import --profile rebuild",
		"s3 sync legacy s3://rebuild-uploads-386c363/legacy-import/ --profile rebuild --profile other",
		"s3 sync legacy s3://rebuild-uploads-386c363/legacy-import//x --profile rebuild",
		"s3 cp - s3://rebuild-uploads-386c363/legacy-import/a --profile rebuild",
		"ecs run-task --cluster ade-rebuild --task-definition ade-rebuild-api:latest --profile rebuild",
		"ecs run-task --cluster ade-rebuild --task-definition ade-rebuild-api --profile rebuild --cluster another",
		"ecs run-task --cli-input-json file://t.json --cluster ade-rebuild --task-definition ade-rebuild-api --profile rebuild"} {
		if why, grant := awsRefusal(strings.Fields(line), cfg.AWS); why == "" || grant != nil {
			t.Errorf("%q was not refused", line)
		}
	}
}

// awsCommandConfig is the harness config the SSM tests load: one instance
// and document for the profile prod, whose fake identity is the account.
const awsCommandConfig = `
[[aws.command]]
profile = "prod"
account = "123456789012"
instance = "i-0123456789abcdef0"
document = "AWS-RunShellScript"
`

// awsCommandWorld is awsWorld with awsCommandConfig loaded from a temp
// config file and the fake identity of prod.
func awsCommandWorld(t *testing.T) (*world, *Session, string) {
	t.Helper()
	w, runs := awsWorld(t)
	path := filepath.Join(t.TempDir(), "config.toml")
	writeFile(t, path, awsCommandConfig)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	w.broker.Config.AWS = cfg.AWS
	writeFile(t, filepath.Join(w.home, ".aws", "account-prod"), "123456789012\n")
	return w, w.session(), runs
}

// ssm send-command for the configured instance and document, with its
// parameters and comment, and get-command-invocation for that instance run
// after the identity check, and each Step is reversible with the account
// checked.
func TestAWSConfiguredCommandRuns(t *testing.T) {
	needLandlock(t)
	w, s, runs := awsCommandWorld(t)
	send := []string{"ssm", "send-command", "--instance-ids", "i-0123456789abcdef0", "--document-name", "AWS-RunShellScript",
		"--parameters", `commands=["/opt/export/run.sh"]`, "--comment", "export", "--region", "ap-south-1", "--profile", "prod"}
	get := []string{"ssm", "get-command-invocation", "--command-id", "c-1", "--instance-id", "i-0123456789abcdef0", "--profile", "prod"}
	for _, args := range [][]string{send, get} {
		if out, code := w.inside(s, s.Scratch, append([]string{"aws"}, args...)...); code != 0 || !strings.Contains(out, "fake aws "+strings.Join(args, " ")) {
			t.Fatalf("%v: %d %s", args, code, out)
		}
	}
	identity := "sts get-caller-identity --profile prod --output json\n"
	if got, want := readFile(t, runs), identity+strings.Join(send, " ")+"\n"+identity+strings.Join(get, " ")+"\n"; got != want {
		t.Fatalf("aws ran %q, want %q", got, want)
	}
	checks, err := stepChecks(s.ID, "run")
	if err != nil || len(checks) != 8 || checks[1] != (Check{Name: "account", Result: "passed", Detail: "123456789012"}) || checks[3] != lever(leverReversible) {
		t.Fatalf("checks: %+v %v", checks, err)
	}
}

// Another instance, a second instance id, a target, another document,
// input JSON, another flag, another profile, another instance's
// invocation, and start-session, even for the configured instance, do not
// start aws.
func TestAWSCommandOutsideTheConfigIsRefused(t *testing.T) {
	needLandlock(t)
	w, s, runs := awsCommandWorld(t)
	send := []string{"ssm", "send-command", "--document-name", "AWS-RunShellScript", "--profile", "prod"}
	for _, args := range [][]string{
		append([]string{"--instance-ids", "i-0fedcba9876543210"}, send...),
		append([]string{"--instance-ids", "i-0123456789abcdef0", "i-0fedcba9876543210"}, send...),
		append([]string{"--instance-ids", "i-0123456789abcdef0", "--instance-ids", "i-0fedcba9876543210"}, send...),
		append([]string{"--instance-ids", "i-0123456789abcdef0", "--targets", "Key=tag:Name,Values=nat"}, send...),
		append([]string{"--instance-ids", "i-0123456789abcdef0", "--document-name", "AWS-RunPowerShellScript"}, send...),
		append([]string{"--instance-ids", "i-0123456789abcdef0", "--cli-input-json", `{"InstanceIds":["i-0fedcba9876543210"]}`}, send...),
		append([]string{"--instance-ids", "i-0123456789abcdef0", "--output-s3-bucket-name", "elsewhere"}, send...),
		{"ssm", "send-command", "--instance-ids", "i-0123456789abcdef0", "--document-name", "AWS-RunShellScript", "--profile", "other"},
		{"ssm", "send-command", "--instance-ids", "i-0123456789abcdef0", "--document-name", "AWS-RunShellScript"},
		{"ssm", "send-command", "--instance-ids", "i-0123456789abcdef0", "--document-name", "AWS-RunShellScript", "--profile", "prod", "--profile", "prod"},
		{"ssm", "get-command-invocation", "--command-id", "c-1", "--instance-id", "i-0fedcba9876543210", "--profile", "prod"},
		{"ssm", "start-session", "--target", "i-0123456789abcdef0", "--profile", "prod"},
	} {
		awsRefused(t, w, s, args)
	}
	if _, err := os.Stat(runs); !os.IsNotExist(err) {
		t.Fatalf("aws ran for a refusal: %q", readFile(t, runs))
	}
}

// With no [[aws.command]], send-command is refused as before and aws never
// starts.
func TestAWSWithNoEntryRefusesCommand(t *testing.T) {
	needLandlock(t)
	w, runs := awsWorld(t)
	writeFile(t, filepath.Join(w.home, ".aws", "account-prod"), "123456789012\n")
	s := w.session()
	awsRefused(t, w, s, []string{"ssm", "send-command", "--instance-ids", "i-0123456789abcdef0", "--document-name", "AWS-RunShellScript", "--profile", "prod"})
	if _, err := os.Stat(runs); !os.IsNotExist(err) {
		t.Fatalf("aws ran for a refusal: %q", readFile(t, runs))
	}
}

// A read is judged by its operation, not by a flag that starts with a
// change word; a secret read, configure set, and sso login do not start
// aws.
func TestAWSReadsAndSecretsThroughTheBroker(t *testing.T) {
	needLandlock(t)
	w, runs := awsWorld(t)
	s := w.session()
	reads := [][]string{
		{"logs", "get-log-events", "--log-group-name", "/aws/lambda/x", "--log-stream-name", "s", "--start-from-head", "--profile", "prod"},
		{"logs", "get-log-events", "--log-group-name", "/aws/lambda/x", "--log-stream-name", "s", "--start-time", "1765000000000", "--profile", "prod"},
		{"cloudtrail", "lookup-events", "--start-time", "2026-12-01T00:00:00Z", "--profile", "prod"},
		{"sso", "list-account-roles", "--account-id", "123456789012", "--access-token", "t"},
		{"configure", "get", "sso_role_name", "--profile", "prod"},
	}
	var want string
	for _, args := range reads {
		if out, code := w.inside(s, s.Scratch, append([]string{"aws"}, args...)...); code != 0 || !strings.Contains(out, "fake aws "+strings.Join(args, " ")) {
			t.Fatalf("%v: %d %s", args, code, out)
		}
		want += strings.Join(args, " ") + "\n"
	}
	for _, args := range [][]string{
		{"secretsmanager", "get-secret-value", "--secret-id", "prod/db", "--profile", "prod"},
		{"configure", "set", "region", "ap-south-1"},
		{"sso", "login", "--profile", "prod"},
	} {
		awsRefused(t, w, s, args)
	}
	if got := readFile(t, runs); got != want {
		t.Fatalf("aws ran %q, want %q", got, want)
	}
}
