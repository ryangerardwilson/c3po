package harness

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

// containerCLIs are the operator's container programs a Session reaches
// through the broker. The namespace maps one uid and one gid, so the
// docker group is gone inside a Session, and as uid 0 podman takes itself
// to be rootful. The broker runs them as the operator instead.
var containerCLIs = []string{"docker", "podman", "supabase"}

// containerCommand is c3po harness docker, podman, or supabase, which the
// shims of those names in a Session run. Inside a Session it is a request
// to the broker. Outside a Session it runs the program on PATH past the
// shims.
func containerCommand(name string, args []string, stdout, stderr io.Writer) int {
	if brokerwire.Socket() != "" {
		return toBroker("container", append([]string{name}, args...), stdout, stderr)
	}
	bin, err := agentBinary(name, os.Getenv("PATH"))
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 127
	}
	err = syscall.Exec(bin, append([]string{name}, args...), os.Environ())
	fmt.Fprintln(stderr, "c3po: exec:", err)
	return 127
}

// container runs the operator's docker, podman, or supabase with the
// Session's arguments, as aws runs: outside the sandbox with the
// operator's environment, home, and groups, so the daemon socket and the
// container store are the operator's and the Session never dials the
// socket. The broker does not judge the command. The request is a run
// Step whose detail is the command line, reversible because the broker
// ran the operator's CLI as their terminal would.
func (b *Broker) container(s *Session, req brokerwire.Request, stdout, stderr io.Writer) int {
	if len(req.Args) == 0 || !slices.Contains(containerCLIs, req.Args[0]) {
		fmt.Fprintf(stderr, "c3po: broker: container runs only %s\n", strings.Join(containerCLIs, ", "))
		return 2
	}
	name, argv := req.Args[0], req.Args[1:]
	detail := strings.Join(req.Args, " ")
	code, err := b.runOperator(name, argv, s.requestDir(req.Dir), stdout, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "c3po: broker: %s\n", err)
		if err := refuseStep(s.ID, "run", detail, "container", err.Error()); err != nil {
			fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
		}
		return 127
	}
	checks := []Check{{Name: "container", Result: "allowed"}, exitCheck(code), lever(leverReversible)}
	if err := recordStep(s.ID, "run", "executed", detail, checks); err != nil {
		fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
	}
	return code
}

// runOperator runs name from the operator's PATH with argv in dir, stdin
// empty, with the operator's environment, for at most awsWait.
func (b *Broker) runOperator(name string, argv []string, dir string, stdout, stderr io.Writer) (int, error) {
	env := operatorEnv(b.Env)
	bin, err := agentBinary(name, envValue(env, "PATH"))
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

// requestDir is dir when it is inside the Session's worktree, scratch, or
// build directory, and the worktree otherwise. None of those is Hidden.
func (s *Session) requestDir(dir string) string {
	if dir != "" && s.ownsDir(dir) {
		return dir
	}
	return s.Worktree
}

// ownsDir reports whether dir is inside the Session's worktree, scratch,
// or build directory.
func (s *Session) ownsDir(dir string) bool {
	for _, root := range []string{s.Worktree, s.Scratch, s.Build} {
		if root != "" && within(root, dir) {
			return true
		}
	}
	return false
}
