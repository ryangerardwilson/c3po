package harness

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeAWS is the aws on the broker's PATH. It records each run, says
// whether it sees the Session, the home it reads, the profiles there, and a
// session-supplied secret, tries to write the home outside ~/.aws, and
// writes an object for s3 cp.
const fakeAWS = `#!/bin/sh
echo "$*" >> "$HOME/.aws/runs"
echo "broker=${C3PO_BROKER:-none} home=$HOME secret=${AWS_SECRET_ACCESS_KEY:-none}"
echo "config=$(cat "$HOME/.aws/config")"
if (: > "$HOME/escaped") 2>/dev/null; then echo escaped=yes; else echo escaped=no; fi
case "$1 $2" in
"s3 cp") echo object > "$4" ;;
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
		"ssm get-parameter --name /prod/db --with-decryption", "s3api head-object --bucket b --key k", "iam list-roles --starting-token t"} {
		if why := awsRefusal(strings.Fields(line)); why != "" {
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
		"--frob ec2 describe-instances", "ec2 describe-instances --run-x", "ec2"} {
		if awsRefusal(strings.Fields(line)) == "" {
			t.Errorf("%q was not refused", line)
		}
	}
	if why := awsRefusal([]string{"login"}); strings.Contains(why, "root") {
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
	for _, fact := range []string{"`aws --profile <name> ...`", "the operator's AWS profiles", "you do not read `~/.aws`", "`aws login` is run by the operator in their own terminal"} {
		if !strings.Contains(agentPrompt, fact) {
			t.Errorf("the prompt does not say %q", fact)
		}
	}
}
