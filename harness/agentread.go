package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ryangerardwilson/c3po/harness/internal/landlock"
	"github.com/ryangerardwilson/c3po/harness/internal/seal"
	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

// agentReadWords are the one-word agent commands that only print: help and
// the version.
var agentReadWords = []string{"--help", "-h", "help", "--version", "version"}

// agentRead reports whether args, after the agent's name, only read: one
// of agentReadWords for any agent, or grok export with its arguments.
// Inside a Session these go to the broker and open no Session; anything
// else, a prompt among it, opens a confined child.
func agentRead(agent string, args []string) bool {
	if len(args) == 1 && slices.Contains(agentReadWords, args[0]) {
		return true
	}
	return agent == "grok" && len(args) > 0 && args[0] == "export"
}

// agentReadCall sends a read-only agent command to this Session's broker
// as agentread, from dir.
func agentReadCall(sock, agent, dir string, args []string, stdout, stderr io.Writer) int {
	req := brokerwire.Request{Op: "agentread", Args: append([]string{agent}, args...), Dir: dir}
	code, err := brokerwire.Call(sock, req, stdout, stderr)
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
	}
	return code
}

// agentReadOp runs a read-only agent command for the Session: the agent's
// real binary with the operator's environment and the agent's account
// home, so grok export reads ~/.grok, under c3po __confine with a policy
// whose only writable path is the calling Session's scratch, so nothing it
// does writes the operator's agent state. It runs in the scratch and
// opens no Session. The request is a run Step with a verified lever; a
// refusal is a refused run Step with the guard agentread.
func (b *Broker) agentReadOp(s *Session, req brokerwire.Request, stdout, stderr io.Writer) int {
	detail := strings.Join(req.Args, " ")
	refuse := func(why string, code int) int {
		fmt.Fprintf(stderr, "c3po: broker: %s\n", why)
		if err := refuseStep(s.ID, "run", detail, "agentread", why); err != nil {
			fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
		}
		return code
	}
	if len(req.Args) == 0 || !agentRead(req.Args[0], req.Args[1:]) {
		return refuse(detail+": not --help, -h, help, --version, version, or grok export; the broker does not run it", 1)
	}
	agent, args := req.Args[0], req.Args[1:]
	p, ok := b.Config.Profile(agent, b.Host.Home)
	if !ok {
		return refuse(fmt.Sprintf("unknown agent %q", agent), 2)
	}
	if agent == "grok" && args[0] == "export" {
		rest, why := grokExportArgs(s, req.Dir, args[1:])
		if why != "" {
			return refuse(detail+": "+why+"; the broker does not run it", 1)
		}
		args = append([]string{"export"}, rest...)
	}
	env := setEnv(operatorEnv(withAccount(agent, b.Env)), "TMPDIR", filepath.Join(s.Scratch, "tmp"))
	bin, err := agentBinary(p.Binary, envValue(env, "PATH"))
	if err != nil {
		return refuse(err.Error(), 127)
	}
	policy, err := json.Marshal(landlock.Policy{Writable: []string{s.Scratch}, Hidden: b.Host.Hidden(), Devices: devices})
	if err != nil {
		return refuse(err.Error(), 1)
	}
	confine := []string{"__confine"}
	if b.AllowKernelGaps {
		confine = append(confine, allowKernelGaps)
	}
	ctx, cancel := context.WithTimeout(context.Background(), awsWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, b.Self, append(append(confine, string(policy), "--", bin), args...)...)
	cmd.SysProcAttr = seal.Namespace()
	cmd.Dir = s.Scratch
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = stdout, stderr
	code := exitCode(cmd.Run())
	checks := []Check{{Name: "agentread", Result: "allowed"}, exitCheck(code), lever(leverVerified)}
	if err := recordStep(s.ID, "run", "executed", detail, checks); err != nil {
		fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
	}
	return code
}

// grokExportArgs are the arguments after grok export with every path made
// absolute, or why they are refused. grok export takes <session-id>
// [<output>], --debug, --debug-file <file>, and -h/--help. The output and
// the debug file must sit in the Session's scratch; a relative one is read
// from dir. --clipboard, -c, --leader-socket, and any other flag are
// refused.
func grokExportArgs(s *Session, dir string, args []string) ([]string, string) {
	inScratch := func(path string) (string, string) {
		if !filepath.IsAbs(path) {
			path = filepath.Join(or(dir, s.Scratch), path)
		}
		path = filepath.Clean(path)
		if !within(s.Scratch, path) {
			return "", fmt.Sprintf("%s is outside this Session's scratch %s; grok export writes only there", path, s.Scratch)
		}
		return path, ""
	}
	var out []string
	positional := 0
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, value, inline := strings.Cut(a, "=")
		switch {
		case a == "--debug" || a == "-h" || a == "--help":
			out = append(out, a)
		case name == "--debug-file":
			if !inline {
				if i+1 >= len(args) {
					return nil, "--debug-file needs a file"
				}
				i++
				value = args[i]
			}
			path, why := inScratch(value)
			if why != "" {
				return nil, why
			}
			out = append(out, "--debug-file", path)
		case a == "-c" || a == "--clipboard":
			return nil, "grok export --clipboard reaches the operator's clipboard"
		case name == "--leader-socket":
			return nil, "grok export --leader-socket names another leader"
		case strings.HasPrefix(a, "-"):
			return nil, fmt.Sprintf("the flag %q is not one grok export takes here", a)
		case positional == 0:
			positional++
			out = append(out, a)
		case positional == 1:
			positional++
			path, why := inScratch(a)
			if why != "" {
				return nil, why
			}
			out = append(out, path)
		default:
			return nil, fmt.Sprintf("grok export takes a session id and one output, not also %q", a)
		}
	}
	return out, ""
}
