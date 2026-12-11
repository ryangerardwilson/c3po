package harness

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

// The nebula crypt words and flags that change an item, which the operator
// runs outside every Session, and those that only read.
var (
	cryptWriteWords = map[string]bool{"create": true, "put": true, "delete": true}
	cryptWriteFlags = map[string]bool{"--create": true, "--edit": true, "--delete": true, "--template": true}
	cryptReadWords  = map[string]bool{"help": true, "-h": true, "--help": true, "version": true, "vaults": true,
		"items": true, "list": true, "get": true, "describe": true, "load": true}
	cryptReadFlags = map[string]bool{"-l": true, "--show": true, "--load": true}
)

// nebulaCommand is c3po harness nebula, which the nebula shim in a Session
// runs. Inside a Session nebula crypt is a request to the broker, the only
// party that reads the 1Password service account token. Every other
// subcommand, and nebula crypt outside a Session, runs the nebula on PATH
// past the shims in its place.
func nebulaCommand(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "crypt" && brokerwire.Socket() != "" {
		return toBroker("crypt", args[1:], stdout, stderr)
	}
	bin, err := agentBinary("nebula", os.Getenv("PATH"))
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 127
	}
	err = syscall.Exec(bin, append([]string{"nebula"}, args...), os.Environ())
	fmt.Fprintln(stderr, "c3po: exec:", err)
	return 127
}

// cryptRefusal is why the broker will not run nebula crypt with args, the
// words after crypt, or "" when args is a read: help, version, vaults,
// items, list, get, describe, load, <vault> -l, <vault> --show <name>,
// <vault> --load, or <vault> <search...>. create, put, delete, and the
// --create, --edit, --delete, and --template flags change an item and are
// refused; copy is refused because it puts the secret on the operator's
// clipboard. A read that names the service account token is refused.
func cryptRefusal(args []string) string {
	for _, a := range args {
		if cryptWriteFlags[a] {
			return fmt.Sprintf("%s changes an item; the operator runs it outside the Session", a)
		}
		for _, t := range tokenVars {
			if strings.Contains(strings.ToUpper(a), t) {
				return "the 1Password service account token stays with the broker"
			}
		}
	}
	switch {
	case len(args) == 0 || cryptReadWords[args[0]]:
		return ""
	case cryptWriteWords[args[0]]:
		return fmt.Sprintf("crypt %s changes an item; the operator runs it outside the Session", args[0])
	case args[0] == "copy":
		return "crypt copy puts the secret on the operator's clipboard; read it with c3po pass <vault> <item>"
	case strings.HasPrefix(args[0], "-") || len(args) < 2:
		return "it is not a read; the broker reads with c3po pass <vault> <item>, c3po pass load <vault>, list, describe, vaults, or items"
	case cryptReadFlags[args[1]] || !strings.HasPrefix(args[1], "-"):
		return ""
	}
	return fmt.Sprintf("the flag %q is not a read", args[1])
}

// crypt runs one nebula crypt read for the Session outside the sandbox,
// with the operator's environment in the operator's home, so nebula reads
// the service account token there and the Session never sees it. It
// returns nebula's stdout, without an export line for a token variable,
// and its exit status. A write is refused and nebula is not started. The
// request is a run Step whose detail is the command line, never the
// secret; a read is verified.
func (b *Broker) crypt(s *Session, req brokerwire.Request, stdout, stderr io.Writer) int {
	detail := strings.Join(append([]string{"nebula", "crypt"}, req.Args...), " ")
	refuse := func(why string, code int) int {
		fmt.Fprintf(stderr, "c3po: broker: %s\n", why)
		if err := refuseStep(s.ID, "run", detail, "crypt", why); err != nil {
			fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
		}
		return code
	}
	if why := cryptRefusal(req.Args); why != "" {
		return refuse(detail+": "+why+"; the broker does not run it", 1)
	}
	code, err := b.runCrypt(req.Args, stdout, stderr)
	if err != nil {
		return refuse(err.Error(), 127)
	}
	checks := []Check{{Name: "crypt", Result: "allowed"}, exitCheck(code), lever(leverVerified)}
	if err := recordStep(s.ID, "run", "executed", detail, checks); err != nil {
		fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
	}
	return code
}

// runCrypt runs the harness config's nebula (crypt, default nebula) with
// crypt and argv, stdin empty and stdout a pipe, so a secret is printed and
// not copied.
func (b *Broker) runCrypt(argv []string, stdout, stderr io.Writer) (int, error) {
	env := operatorEnv(b.Env)
	bin, err := agentBinary(or(b.Config.Crypt, "nebula"), envValue(env, "PATH"))
	if err != nil {
		return 0, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), cryptWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, append([]string{"crypt"}, argv...)...)
	cmd.Dir = b.Host.Home
	cmd.Env = env
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, stderr
	code := exitCode(cmd.Run())
	_, _ = io.WriteString(stdout, withoutTokenExports(out.String()))
	return code, nil
}

// withoutTokenExports is text without an export line for a token variable,
// whatever a vault holds.
func withoutTokenExports(text string) string {
	lines := strings.SplitAfter(text, "\n")
	out := lines[:0]
	for _, line := range lines {
		name, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimSpace(line), "export "), "=")
		if !isTokenVar(name) {
			out = append(out, line)
		}
	}
	return strings.Join(out, "")
}
