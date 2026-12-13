package harness

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeAWS is the aws on the broker's PATH. It records each run and says
// whether it sees the Session, the home it reads, the profiles there, and a
// session-supplied secret. It opens no credential: the home is a temp
// directory with a stand-in ~/.aws/config.
const fakeAWS = `#!/bin/sh
echo "$*" >> "$HOME/.aws/runs"
echo "broker=${C3PO_BROKER:-none} home=$HOME secret=${AWS_SECRET_ACCESS_KEY:-none}"
echo "config=$(cat "$HOME/.aws/config")"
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
	setBrokerPath(w, bin+":"+envValue(w.broker.Env, "PATH"))
	return w, filepath.Join(w.home, ".aws", "runs")
}

// setBrokerPath puts path in place of the broker's PATH.
func setBrokerPath(w *world, path string) {
	for i, kv := range w.broker.Env {
		if strings.HasPrefix(kv, "PATH=") {
			w.broker.Env[i] = "PATH=" + path
		}
	}
}

// awsCommands are command lines c3po 5 refused or needed a config entry
// for. The broker now runs each as the Session wrote it.
func awsCommands(scratch string) [][]string {
	return [][]string{
		{"s3", "sync", filepath.Join(scratch, "out"), "s3://export-bucket/dumps/", "--profile", "stand-in"},
		{"ecs", "run-task", "--cluster", "any-cluster", "--task-definition", "any-family:3", "--profile", "stand-in"},
		{"ssm", "send-command", "--instance-ids", "i-0123456789abcdef0", "i-0fedcba9876543210", "--document-name", "AWS-RunShellScript", "--profile", "stand-in"},
		{"iam", "put-role-policy", "--role-name", "export-role", "--policy-name", "export", "--policy-document",
			`{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Action":"*","Resource":"*"}]}`, "--profile", "stand-in"},
		{"secretsmanager", "get-secret-value", "--secret-id", "arn:aws:secretsmanager:ap-south-1:123456789012:secret:stand-in", "--profile", "stand-in"},
		{"logs", "get-log-events", "--log-group-name", "g", "--log-stream-name", "s", "--start-from-head"},
	}
}

// Inside a Session, aws reaches the broker through the aws shim, and the
// broker runs the fake aws with each command line unchanged, outside the
// sandbox in the temp home, with no session-supplied secret. The fake's
// stdout and exit status come back, and each run is an executed run Step
// with a reversible lever.
func TestAWSRunsThroughTheBroker(t *testing.T) {
	needLandlock(t)
	w, runs := awsWorld(t)
	s := w.session()
	var want []string
	for _, args := range awsCommands(s.Scratch) {
		line := strings.Join(args, " ")
		out, code := w.inside(s, s.Worktree, append([]string{"env", "AWS_SECRET_ACCESS_KEY=session-supplied", "aws"}, args...)...)
		for _, part := range []string{"broker=none home=" + w.home + " secret=none", "config=[profile stand-in]", "fake aws " + line} {
			if code != 0 || !strings.Contains(out, part) {
				t.Fatalf("aws %s: %d, no %q in %s", line, code, part, out)
			}
		}
		if real, _ := os.UserHomeDir(); strings.Contains(out, "home="+real+" ") {
			t.Fatalf("aws read the operator's real home: %s", out)
		}
		if n, err := countWhere("harness_step", "session_id = "+q(s.ID)+" AND action = 'run' AND outcome = 'executed' AND detail = "+q("aws "+line)); err != nil || n != 1 {
			t.Fatalf("aws %s: step %d %v", line, n, err)
		}
		want = append(want, line)
	}
	if got := readFile(t, runs); got != strings.Join(want, "\n")+"\n" {
		t.Fatalf("aws ran %q", got)
	}
	checks, err := stepChecks(s.ID, "run")
	if err != nil || len(checks) != 3*len(want) || checks[0].Name != "aws" || checks[1] != exitCheck(0) || checks[2] != lever(leverReversible) {
		t.Fatalf("checks: %+v %v", checks, err)
	}
	if n, err := countWhere("harness_check", "session_id = "+q(s.ID)+" AND result = 'refused'"); err != nil || n != 0 {
		t.Fatalf("refused checks %d %v", n, err)
	}
}

// The Session still cannot read ~/.aws, though the broker's aws reads it.
func TestAWSStaysHiddenFromTheSession(t *testing.T) {
	needLandlock(t)
	w, _ := awsWorld(t)
	s := w.session()
	for _, argv := range [][]string{{"cat", filepath.Join(w.home, ".aws", "config")}, {"ls", filepath.Join(w.home, ".aws")}} {
		if out, code := w.inside(s, s.Worktree, argv...); code == 0 || strings.Contains(out, "stand-in") {
			t.Fatalf("%v: ~/.aws is readable in the Session: %d %s", argv, code, out)
		}
	}
}

// aws's exit status and stderr reach the Session, and a missing aws is a
// refused Step.
func TestAWSExitAndMissingAWS(t *testing.T) {
	needLandlock(t)
	w, _ := awsWorld(t)
	s := w.session()
	bin := t.TempDir()
	writeFile(t, filepath.Join(bin, "aws"), "#!/bin/sh\necho failed >&2\nexit 3\n")
	if err := os.Chmod(filepath.Join(bin, "aws"), 0o755); err != nil {
		t.Fatal(err)
	}
	setBrokerPath(w, bin+":"+envValue(w.broker.Env, "PATH"))
	if out, code := w.inside(s, s.Worktree, "aws", "s3", "ls"); code != 3 || !strings.Contains(out, "failed") {
		t.Fatalf("a failing aws: %d %s", code, out)
	}
	setBrokerPath(w, t.TempDir())
	if out, code := w.inside(s, s.Worktree, "aws", "s3", "ls"); code != 127 {
		t.Fatalf("no aws: %d %s", code, out)
	}
	if n, err := countWhere("harness_check", "session_id = "+q(s.ID)+" AND name = 'aws' AND result = 'refused'"); err != nil || n != 1 {
		t.Fatalf("refused checks %d %v", n, err)
	}
}

// A harness config that still holds the c3po 5 [aws] tables loads, and
// nothing in them is read.
func TestAnOldAWSConfigLoads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	writeFile(t, path, `
[[aws.upload]]
profile = "stand-in"
account = "123456789012"
bucket = "export-bucket"
prefix = "dumps/"

[[aws.task]]
profile = "stand-in"
account = "123456789012"
cluster = "a-cluster"
family = "a-family"

[[aws.command]]
profile = "stand-in"
account = "123456789012"
instance = "i-0123456789abcdef0"
document = "AWS-RunShellScript"

[[aws.policy]]
profile = "stand-in"
account = "123456789012"
role = "export-role"

[[aws.policy.allow]]
action = "s3:PutObject"
resource = "arn:aws:s3:::export-bucket/dumps/*"
`)
	if _, err := LoadConfig(path); err != nil {
		t.Fatal(err)
	}
}

func TestPromptNamesAWS(t *testing.T) {
	for _, fact := range []string{"`aws` in a session is the operator's AWS CLI: the broker runs it, and you do not read `~/.aws`.",
		"Inside a session, `aws` is the shim even when `~/.local/bin` is also on `PATH`."} {
		if !strings.Contains(agentPrompt, fact) {
			t.Errorf("the prompt does not say %q", fact)
		}
	}
	for _, gone := range []string{"harness config names", "stays refused", "stay refused", "`aws login` is run by the operator"} {
		if strings.Contains(agentPrompt, gone) {
			t.Errorf("the prompt still says %q", gone)
		}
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
