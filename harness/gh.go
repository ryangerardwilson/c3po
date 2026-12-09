package harness

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"syscall"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

var (
	ghNumber = regexp.MustCompile(`^[0-9]+$`)
	ghLimit  = regexp.MustCompile(`^[1-9][0-9]*$`)
)

// ghRefusal is why the broker will not run gh with argv, or "" when argv is
// one of the allowed shapes: run list [--limit N], run view <run-id>, pr
// list [--limit N], pr view, checks, or diff [<number>], and pr status. No
// argument may hold a shell metacharacter, and no argument may start with
// - except --limit followed by a positive integer. Everything else, the
// token, the login, aliases, gists, repos, keys, and the API among it, is
// refused.
func ghRefusal(argv []string) string {
	for _, a := range argv {
		if strings.ContainsAny(a, "!$`;|&<>\n") {
			return fmt.Sprintf("%q holds a shell metacharacter", a)
		}
	}
	var words []string
	limit := false
	for i := 0; i < len(argv); i++ {
		a := argv[i]
		if !strings.HasPrefix(a, "-") {
			words = append(words, a)
			continue
		}
		if a != "--limit" || limit || i+1 >= len(argv) || !ghLimit.MatchString(argv[i+1]) {
			return fmt.Sprintf("the flag %q is not allowed; only --limit <n> is", a)
		}
		limit = true
		i++
	}
	shape := strings.Join(words[:min(2, len(words))], " ")
	rest := words[min(2, len(words)):]
	ok := false
	switch shape {
	case "run list", "pr list":
		ok = len(rest) == 0
	case "run view":
		ok = len(rest) == 1 && ghNumber.MatchString(rest[0]) && !limit
	case "pr view", "pr checks", "pr diff":
		ok = (len(rest) == 0 || len(rest) == 1 && ghNumber.MatchString(rest[0])) && !limit
	case "pr status":
		ok = len(rest) == 0 && !limit
	}
	if !ok {
		return "it is not run list, run view <run-id>, pr list, pr view, pr checks, pr diff, or pr status"
	}
	return ""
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

// gh runs one allowed gh command for the Session outside the sandbox, with
// the operator's environment so the keyring login is visible, always in the
// Session's worktree. A command ghRefusal names, or a request made from
// outside the worktree, is refused and gh is not started. The request is
// recorded as a run Step; the allowlist is its lever.
func (b *Broker) gh(s *Session, req brokerwire.Request, stdout, stderr io.Writer) int {
	detail := strings.Join(append([]string{"gh"}, req.Args...), " ")
	refuse := func(why string, code int) int {
		fmt.Fprintf(stderr, "c3po: broker: %s\n", why)
		if err := refuseStep(s.ID, "run", detail, "gh", why); err != nil {
			fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
		}
		return code
	}
	if why := ghRefusal(req.Args); why != "" {
		return refuse(detail+": "+why+"; the broker does not run it", 1)
	}
	if req.Dir != "" && !within(s.Worktree, req.Dir) {
		return refuse(fmt.Sprintf("%s was asked from %s, outside this Session's worktree; the broker does not run it", detail, req.Dir), 1)
	}
	env := operatorEnv(b.Env)
	bin, err := agentBinary("gh", envValue(env, "PATH"))
	if err != nil {
		return refuse(err.Error(), 127)
	}
	cmd := exec.Command(bin, req.Args...)
	cmd.Dir = s.Worktree
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = stdout, stderr
	code := exitCode(cmd.Run())
	if err := recordStep(s.ID, "run", "executed", detail, []Check{{Name: "gh", Result: "allowed"}, exitCheck(code), lever(leverVerified)}); err != nil {
		fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
	}
	return code
}
