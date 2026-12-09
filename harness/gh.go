package harness

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

// ghRevealsLogin reports whether argv would print the operator's gh token
// or replace that login. auth status is allowed; -t and --show-token are not.
func ghRevealsLogin(argv []string) bool {
	for _, a := range argv {
		if a == "-t" || a == "--show-token" {
			return true
		}
	}
	if len(argv) >= 2 && argv[0] == "auth" {
		switch argv[1] {
		case "token", "login", "logout", "refresh", "switch":
			return true
		}
	}
	return false
}

// ghCommand is c3po harness gh. Inside a Session it asks the broker, which
// runs the real gh outside the sandbox. Outside a Session it execs gh here.
func ghCommand(args []string, stdout, stderr io.Writer) int {
	if brokerwire.Socket() != "" {
		return toBroker("gh", args, stdout, stderr)
	}
	bin, err := agentBinary("gh", os.Getenv("PATH"))
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 127
	}
	err = syscall.Exec(bin, append([]string{"gh"}, args...), os.Environ())
	fmt.Fprintln(stderr, "c3po: exec:", err)
	return 127
}

// gh runs one gh command for the Session outside the sandbox, with the
// operator's environment so the keyring login is visible. A command that
// would print or replace that login is refused and gh is not started. The
// request is recorded as a run Step.
func (b *Broker) gh(s *Session, req brokerwire.Request, stdout, stderr io.Writer) int {
	detail := strings.Join(append([]string{"gh"}, req.Args...), " ")
	refuse := func(why string, code int) int {
		fmt.Fprintf(stderr, "c3po: broker: %s\n", why)
		if err := refuseStep(s.ID, "run", detail, "gh", why); err != nil {
			fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
		}
		return code
	}
	if ghRevealsLogin(req.Args) {
		return refuse(detail+" would print or replace the personal gh login; the broker does not run it", 1)
	}
	env := operatorEnv(b.Env)
	bin, err := agentBinary("gh", envValue(env, "PATH"))
	if err != nil {
		return refuse(err.Error(), 127)
	}
	cmd := exec.Command(bin, req.Args...)
	cmd.Dir = s.Worktree
	if info, err := os.Stat(req.Dir); err == nil && info.IsDir() && filepath.IsAbs(req.Dir) {
		cmd.Dir = req.Dir
	}
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = stdout, stderr
	code := exitCode(cmd.Run())
	exit := Check{Name: "exit", Result: "passed", Detail: "exit 0"}
	if code != 0 {
		exit = Check{Name: "exit", Result: "failed", Detail: fmt.Sprintf("exit %d", code)}
	}
	if err := recordStep(s.ID, "run", "executed", detail, []Check{{Name: "gh", Result: "allowed"}, exit}); err != nil {
		fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
	}
	return code
}
