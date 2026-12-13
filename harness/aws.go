package harness

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

// awsWait bounds one aws run; an s3 sync can take a while.
const awsWait = 30 * time.Minute

// awsCredentialEnv carry an AWS credential or point at one. They never
// reach a Session, and a request to the broker carries only arguments, so
// the broker's aws uses the operator's profiles and nothing the Session
// supplied.
var awsCredentialEnv = []string{"AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY", "AWS_SESSION_TOKEN", "AWS_SHARED_CREDENTIALS_FILE"}

// awsCommand is c3po harness aws, which the aws shim in a Session runs.
// Inside a Session it is a request to the broker, the only party that
// reads ~/.aws. Outside a Session it runs the aws on PATH past the shims.
func awsCommand(args []string, stdout, stderr io.Writer) int {
	if brokerwire.Socket() != "" {
		return toBroker("aws", args, stdout, stderr)
	}
	bin, err := agentBinary("aws", os.Getenv("PATH"))
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 127
	}
	err = syscall.Exec(bin, append([]string{"aws"}, args...), os.Environ())
	fmt.Fprintln(stderr, "c3po: exec:", err)
	return 127
}

// aws runs the operator's aws with the Session's arguments, outside the
// sandbox with the operator's environment and home, so aws reads ~/.aws
// there and the Session never sees it. The broker does not judge the
// command. It returns aws's stdout, stderr, and exit status. The request
// is a run Step whose detail is the command line, reversible because the
// broker ran the operator's CLI as their terminal would.
func (b *Broker) aws(s *Session, req brokerwire.Request, stdout, stderr io.Writer) int {
	detail := strings.Join(append([]string{"aws"}, req.Args...), " ")
	code, err := b.runAWS(req.Args, or(req.Dir, s.Worktree), stdout, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "c3po: broker: %s\n", err)
		if err := refuseStep(s.ID, "run", detail, "aws", err.Error()); err != nil {
			fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
		}
		return 127
	}
	checks := []Check{{Name: "aws", Result: "allowed"}, exitCheck(code), lever(leverReversible)}
	if err := recordStep(s.ID, "run", "executed", detail, checks); err != nil {
		fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
	}
	return code
}

// runAWS runs the aws on the operator's PATH with argv in dir, stdin
// empty and no pager, as the operator: no Landlock fence and no namespace.
func (b *Broker) runAWS(argv []string, dir string, stdout, stderr io.Writer) (int, error) {
	env := append(operatorEnv(b.Env), "AWS_PAGER=")
	bin, err := agentBinary("aws", envValue(env, "PATH"))
	if err != nil {
		return 0, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), awsWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, argv...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = stdout, stderr
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	return exitCode(cmd.Wait()), nil
}
