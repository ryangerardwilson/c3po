package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/ryangerardwilson/c3po/harness/internal/landlock"
	"github.com/ryangerardwilson/c3po/harness/internal/seal"
	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

// awsWait bounds one aws run; an s3 sync can take a while.
const awsWait = 30 * time.Minute

// awsCredentialEnv carry an AWS credential or point at one. They never
// reach a Session, and a request to the broker carries only arguments, so
// the broker's aws uses the operator's profiles and nothing the Session
// supplied.
var awsCredentialEnv = []string{"AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY", "AWS_SESSION_TOKEN", "AWS_SHARED_CREDENTIALS_FILE"}

var (
	// awsChangeWords begin a subcommand or flag that changes the account.
	awsChangeWords = map[string]bool{"create": true, "delete": true, "put": true, "update": true, "modify": true,
		"terminate": true, "stop": true, "start": true, "upload": true, "deploy": true, "invoke": true, "run": true}
	// awsReadWords begin a service operation that only reads.
	awsReadWords = map[string]bool{"get": true, "list": true, "describe": true, "head": true}
	// awsLoginCommands sign in, write ~/.aws, or read its history.
	awsLoginCommands = map[string]bool{"login": true, "logout": true, "configure": true, "sso": true, "history": true}
	// awsCredentialOps hand out a credential or token, which stays with
	// the broker like the operator's own.
	awsCredentialOps = map[string]bool{"get-session-token": true, "get-federation-token": true, "get-delegated-access-token": true,
		"get-web-identity-token": true, "get-login-password": true, "get-login": true, "get-token": true,
		"get-authorization-token": true, "get-credentials-for-identity": true, "get-open-id-token": true,
		"get-open-id-token-for-developer-identity": true, "get-cluster-credentials": true,
		"get-cluster-credentials-with-iam": true, "get-role-credentials": true, "export-credentials": true}
	// awsGlobalValueFlags take the next word as their value.
	awsGlobalValueFlags = map[string]bool{"--profile": true, "--region": true, "--output": true, "--query": true,
		"--color": true, "--cli-read-timeout": true, "--cli-connect-timeout": true, "--cli-binary-format": true, "--ca-bundle": true}
	// awsBoolFlags take no value.
	awsBoolFlags = map[string]bool{"--no-verify-ssl": true, "--no-paginate": true, "--no-sign-request": true,
		"--no-cli-pager": true, "--cli-auto-prompt": true, "--version": true, "--recursive": true, "--dryrun": true,
		"--dry-run": true, "--quiet": true, "--follow-symlinks": true, "--only-show-errors": true, "--exact-timestamps": true,
		"--size-only": true, "--human-readable": true, "--summarize": true, "--force-glacier-transfer": true,
		"--ignore-glacier-warnings": true}
	// awsTokenFlags would send the operator's session token to another
	// host or print it.
	awsTokenFlags = map[string]string{
		"--endpoint-url": "--endpoint-url sends the operator's signed requests and session token to another host",
		"--debug":        "--debug prints request headers, the operator's session token among them",
	}
)

// awsCall is an aws command line split into its words: the service and
// operation, the flag names, the words after the operation that are not
// a flag's first value, and every word that names a file:// input.
type awsCall struct {
	service, op string
	flags       []string
	positional  []string
	files       []string
}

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

// parseAWS splits args. Before the operation only a global flag the
// broker knows may appear, since an unknown one might take the service
// name as its value.
func parseAWS(args []string) (awsCall, string) {
	var c awsCall
	var words []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if path, ok := fileInput(a); ok {
			c.files = append(c.files, path)
		}
		if !strings.HasPrefix(a, "--") {
			words = append(words, a)
			continue
		}
		name, _, joined := strings.Cut(a, "=")
		c.flags = append(c.flags, name)
		if len(words) < 2 && !awsGlobalValueFlags[name] && !awsBoolFlags[name] && awsTokenFlags[name] == "" {
			return c, fmt.Sprintf("%s before the operation is not a global flag the broker knows", name)
		}
		if !joined && !awsBoolFlags[name] && !strings.HasPrefix(name, "--no-") && i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
			i++
			if path, ok := fileInput(args[i]); ok {
				c.files = append(c.files, path)
			}
		}
	}
	if len(words) > 0 {
		c.service = words[0]
	}
	if len(words) > 1 {
		c.op, c.positional = words[1], words[2:]
	}
	return c, ""
}

// fileInput is the local path a file:// or fileb:// word names.
func fileInput(word string) (string, bool) {
	for _, scheme := range []string{"fileb://", "file://"} {
		if _, path, ok := strings.Cut(word, scheme); ok {
			return path, true
		}
	}
	return "", false
}

// awsRefusal is why the broker will not run aws with args, or "" when
// args is a read. A local path is checked apart, by awsLocalPaths.
func awsRefusal(args []string) string {
	c, why := parseAWS(args)
	if why != "" {
		return why
	}
	for _, f := range c.flags {
		if why := awsTokenFlags[f]; why != "" {
			return why
		}
		if word, _, _ := strings.Cut(strings.TrimPrefix(f, "--"), "-"); awsChangeWords[word] {
			return fmt.Sprintf("%s changes the account; the operator runs it outside the Session", f)
		}
	}
	switch {
	case c.service == "" || c.service == "help" || c.op == "help" || len(c.positional) == 1 && c.positional[0] == "help":
		return ""
	case awsLoginCommands[c.service] && !(c.service == "configure" && c.op == "list-profiles" && len(c.positional) == 0):
		return fmt.Sprintf("aws %s signs in or writes ~/.aws, and this Session has no desktop for a browser sign-in and cannot write ~/.aws; "+
			"the operator runs aws login in their own terminal, and the Session then reads with aws --profile <name>", c.service)
	case c.service == "s3":
		return s3Refusal(c)
	case c.service == "ssm" && (c.op == "start-session" || c.op == "send-command"):
		return fmt.Sprintf("ssm %s is a shell on the operator's machines, not a read", c.op)
	}
	return awsOpRefusal(c)
}

// awsOpRefusal judges a service operation by its name.
func awsOpRefusal(c awsCall) string {
	word, _, _ := strings.Cut(c.op, "-")
	switch {
	case c.op == "":
		return fmt.Sprintf("aws %s names no operation", c.service)
	case awsChangeWords[word]:
		return fmt.Sprintf("%s %s changes the account; the operator runs it outside the Session", c.service, c.op)
	case awsCredentialOps[c.op] || word == "assume":
		return fmt.Sprintf("%s %s issues a credential, and the operator's credentials stay with the broker", c.service, c.op)
	case c.service == "sts" || awsReadWords[word]:
		return ""
	}
	return fmt.Sprintf("%s %s is not a get, list, describe, or head read, and the broker refuses what it cannot tell only reads", c.service, c.op)
}

// s3Refusal allows s3 ls, and s3 cp and s3 sync from a bucket to a local
// path or, for cp, to stdout.
func s3Refusal(c awsCall) string {
	switch c.op {
	case "ls":
		return ""
	case "mb", "rb", "rm", "mv":
		return fmt.Sprintf("s3 %s changes the account; the operator runs it outside the Session", c.op)
	case "cp", "sync":
	default:
		return fmt.Sprintf("s3 %s is not a read; the broker runs s3 ls, cp, and sync from a bucket", c.op)
	}
	if len(c.positional) != 2 {
		return fmt.Sprintf("s3 %s takes a source and a destination", c.op)
	}
	src, dst := c.positional[0], c.positional[1]
	switch {
	case strings.HasPrefix(dst, "s3://"):
		return fmt.Sprintf("s3 %s to %s uploads to a bucket; the operator runs it outside the Session", c.op, dst)
	case !strings.HasPrefix(src, "s3://"):
		return fmt.Sprintf("s3 %s reads only from an s3:// source", c.op)
	case dst == "-" && c.op == "sync":
		return "s3 sync needs a local directory"
	}
	return ""
}

// awsLocalPaths are the words of args that name a local file: a file://
// input, the destination of s3 cp or sync, and any other word after a
// service operation that is not a flag's value, such as s3api
// get-object's outfile.
func awsLocalPaths(args []string) []string {
	c, _ := parseAWS(args)
	out := c.files
	switch {
	case c.service == "s3" && (c.op == "cp" || c.op == "sync") && len(c.positional) == 2:
		if dst := c.positional[1]; dst != "-" {
			out = append(out, dst)
		}
	case c.service != "s3":
		for _, p := range c.positional {
			if p != "help" {
				out = append(out, p)
			}
		}
	}
	return out
}

// awsWritable are the directories the broker's aws may write for s: its
// scratch, build, and worktree.
func (s *Session) awsWritable() []string {
	return []string{s.Scratch, s.Build, s.Worktree}
}

// awsPathRefusal is why a local path in args, resolved from dir with
// symlinks followed as far as the path exists, is not one aws may touch,
// or "".
func (s *Session) awsPathRefusal(args []string, dir, home string) string {
	for _, p := range awsLocalPaths(args) {
		path := p
		if rest, ok := strings.CutPrefix(path, "~"); ok {
			path = home + rest
		}
		if !filepath.IsAbs(path) {
			path = filepath.Join(dir, path)
		}
		real := resolveExisting(filepath.Clean(path))
		inside := false
		for _, root := range s.awsWritable() {
			inside = inside || within(root, real)
		}
		if !inside {
			return fmt.Sprintf("%s is outside this Session's scratch, build, and worktree directories, where aws may write", p)
		}
	}
	return ""
}

// resolveExisting is path with symlinks resolved in its longest existing
// prefix, so a link that leads out of a directory is followed even when
// the file it would write does not exist yet.
func resolveExisting(path string) string {
	rest := ""
	for p := path; ; p = filepath.Dir(p) {
		if real, err := filepath.EvalSymlinks(p); err == nil {
			return filepath.Join(real, rest)
		}
		if p == filepath.Dir(p) {
			return path
		}
		rest = filepath.Join(filepath.Base(p), rest)
	}
}

// aws runs one aws read for the Session outside its sandbox, with the
// operator's environment and home, so aws reads ~/.aws there and the
// Session never sees it. It returns aws's stdout, stderr, and exit
// status. A login, a change, a credential, or a local path outside the
// Session is refused and aws is not started. The request is a run Step
// whose detail is the command line; a read is verified.
func (b *Broker) aws(s *Session, req brokerwire.Request, stdout, stderr io.Writer) int {
	detail := strings.Join(append([]string{"aws"}, req.Args...), " ")
	refuse := func(why string, code int) int {
		fmt.Fprintf(stderr, "c3po: broker: %s\n", why)
		if err := refuseStep(s.ID, "run", detail, "aws", why); err != nil {
			fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
		}
		return code
	}
	dir := or(req.Dir, s.Worktree)
	why := awsRefusal(req.Args)
	if why == "" {
		why = s.awsPathRefusal(req.Args, dir, b.Host.Home)
	}
	if why != "" {
		return refuse(detail+": "+why+"; the broker does not run it", 1)
	}
	code, err := b.runAWS(s, req.Args, dir, stdout, stderr)
	if err != nil {
		return refuse(err.Error(), 127)
	}
	checks := []Check{{Name: "aws", Result: "allowed"}, exitCheck(code), lever(leverVerified)}
	if err := recordStep(s.ID, "run", "executed", detail, checks); err != nil {
		fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
	}
	return code
}

// runAWS runs the aws on the operator's PATH with argv in dir, stdin
// empty and no pager, behind a Landlock fence that lets it write only the
// Session's scratch, build, and worktree and the CLI's own ~/.aws caches.
// It reads everything else, ~/.aws among it.
func (b *Broker) runAWS(s *Session, argv []string, dir string, stdout, stderr io.Writer) (int, error) {
	env := append(operatorEnv(b.Env), "AWS_PAGER=")
	bin, err := agentBinary("aws", envValue(env, "PATH"))
	if err != nil {
		return 0, err
	}
	fence, err := json.Marshal(landlock.Policy{
		Writable: append(s.awsWritable(), filepath.Join(b.Host.Home, ".aws")),
		Devices:  devices,
	})
	if err != nil {
		return 0, err
	}
	args := []string{"__confine"}
	if b.AllowKernelGaps {
		args = append(args, allowKernelGaps)
	}
	ctx, cancel := context.WithTimeout(context.Background(), awsWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, b.Self, append(append(args, string(fence), "--", bin), argv...)...)
	cmd.SysProcAttr = seal.Namespace()
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = stdout, stderr
	return exitCode(cmd.Run()), nil
}
