package harness

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ryangerardwilson/c3po/ast"
	"github.com/ryangerardwilson/c3po/harness/internal/seal"
	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

// Broker runs outside every sandbox and is the only writer of its Sessions'
// worktrees. It listens on one socket per Session, so a request names its
// Session by the socket it arrives on, and it records each request as a
// Step with its Checks.
type Broker struct {
	// Self is the c3po binary; c3po __confine starts each sandbox.
	Self string
	// Root holds each Session's worktree, scratch, and build directories.
	Root string
	// Sockets holds one directory per Session with its broker socket.
	Sockets string
	Host    Host
	Config  Config
	// Env is the environment an agent's is made from.
	Env []string
	// AllowKernelGaps is the operator's --allow-kernel-gaps: every sandbox
	// this broker starts runs on a kernel whose Landlock has Gaps.
	AllowKernelGaps bool
	// Desk is how the broker asks tesseract about panes; nil is the
	// tesseract on the operator's PATH.
	Desk Desk

	mu        sync.Mutex // one write at a time
	listeners map[string]net.Listener
}

// listen starts serving the Session's socket.
func (b *Broker) listen(s *Session) error {
	_ = os.Remove(s.Socket)
	l, err := net.Listen("unix", s.Socket)
	if err != nil {
		return err
	}
	b.mu.Lock()
	if b.listeners == nil {
		b.listeners = map[string]net.Listener{}
	}
	b.listeners[s.ID] = l
	b.mu.Unlock()
	go func() { _ = brokerwire.Serve(l, b.handler(s)) }()
	return nil
}

func (b *Broker) stop(s *Session) {
	b.mu.Lock()
	l := b.listeners[s.ID]
	delete(b.listeners, s.ID)
	b.mu.Unlock()
	if l != nil {
		_ = l.Close()
	}
	_ = os.RemoveAll(filepath.Dir(s.Socket))
}

func (b *Broker) handler(s *Session) brokerwire.Handler {
	return func(req brokerwire.Request, stdout, stderr io.Writer) int {
		if s.Unconfined && !rootPeerOps[req.Op] {
			return refuseRootOp(s, req.Op, stderr)
		}
		switch req.Op {
		case "patch", "create", "append", "delete", "move", "apply":
			if s.ReadOnly {
				return readOnly(s, req, stderr)
			}
			return b.write(s, req, stdout, stderr)
		case "spawn":
			return b.spawn(s, req, stdout, stderr)
		case "task":
			return b.task(s, req, stdout, stderr)
		case "merge":
			if s.ReadOnly {
				return readOnly(s, req, stderr)
			}
			return b.merge(s, req, stdout, stderr)
		case "commit":
			if s.ReadOnly {
				return readOnly(s, req, stderr)
			}
			return b.commit(s, req, stdout, stderr)
		case "land":
			return b.land(s, req, stdout, stderr)
		case "install":
			return b.install(s, req, stdout, stderr)
		case "taskapply":
			return b.taskApply(s, req, stdout, stderr)
		case "fetch", "rebase", "push":
			return b.publish(s, req, stdout, stderr)
		case "lease":
			return b.lease(s, req.Args, stdout, stderr)
		case "release":
			return b.release(s, req.Args, stdout, stderr)
		case "tesseract":
			return b.tesseract(s, req, stdout, stderr)
		case "gh":
			return b.gh(s, req, stdout, stderr)
		case "crypt":
			return b.crypt(s, req, stdout, stderr)
		case "aws":
			return b.aws(s, req, stdout, stderr)
		case "container":
			return b.container(s, req, stdout, stderr)
		case "agentread":
			return b.agentReadOp(s, req, stdout, stderr)
		case "passmap":
			return b.passMap(s, req, stdout, stderr)
		case "launcher":
			return b.launcher(s, req, stdout, stderr)
		case "send":
			return b.send(s, req, stdout, stderr)
		case "inbox":
			return b.inbox(s, req, stdout, stderr)
		case "read":
			return b.read(s, req, stdout, stderr)
		case "watch":
			return b.watch(s, req, stdout, stderr)
		case "reply":
			return b.reply(s, req, stdout, stderr)
		case "tasks":
			return b.tasks(s, req, stdout, stderr)
		case "whoami":
			return b.whoami(s, req, stdout, stderr)
		case "links":
			return b.links(s, req, stdout, stderr)
		case "jfdi":
			return b.jfdi(s, req, stdout, stderr)
		case "intervene":
			return b.intervene(s, req, stdout, stderr)
		}
		fmt.Fprintf(stderr, "c3po: the broker does not do %q\n", req.Op)
		return 2
	}
}

// write runs one c3po ast write command (patch, create, append, delete,
// move, or apply) for the Session with the same output and exit status it
// has outside a sandbox. The request's Op is the only command it runs. The
// broker writes only inside the Session's worktree, and records the request
// as a Step: delete for a delete, edit for the rest.
func (b *Broker) write(s *Session, req brokerwire.Request, stdout, stderr io.Writer) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	var targets []string
	var refusal string
	confine := func(path, expectHash string) error {
		targets = append(targets, path)
		if !within(s.Worktree, path) {
			refusal = "worktree"
			return fmt.Errorf("%s is outside this Session's worktree %s; the broker writes only there%s", path, s.Worktree, otherRepoHint(s, path))
		}
		if gitPointer(s.Worktree, path) {
			refusal = "git_pointer"
			return fmt.Errorf("%s is the worktree's .git pointer; the broker does not write it", path)
		}
		if refusal == "" && fileHash(path) != expectHash {
			refusal = "hash"
		}
		return nil
	}
	code := ast.Serve(req.Op, req.Args, req.Dir, bytes.NewReader(req.Stdin), confine, stdout, stderr)
	written := code == 0 && !hasArg(req.Args, "--dry-run")
	if err := b.recordWrite(s, req.Op, targets, refusal, code, written); err != nil {
		fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
	}
	return code
}

// gitPointer reports whether path is the worktree's .git file or beneath
// it, as given or with symlinks resolved.
func gitPointer(worktree, path string) bool {
	resolve := func(p string) string {
		if real, err := filepath.EvalSymlinks(p); err == nil {
			return real
		}
		return p
	}
	for _, pair := range [][2]string{{worktree, path}, {resolve(worktree), resolve(path)}} {
		rel, err := filepath.Rel(pair[0], pair[1])
		if err == nil && (rel == ".git" || strings.HasPrefix(rel, ".git"+string(filepath.Separator))) {
			return true
		}
	}
	return false
}

// otherRepoHint names the way to change path when it sits in a git
// repository other than the Session's: c3po harness apply when it is the
// worktree of a task this Session requested, and otherwise a task Session
// on that repo.
func otherRepoHint(s *Session, path string) string {
	dir := path
	for {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
	root, err := git(dir, "rev-parse", "--show-toplevel")
	if err != nil || root == "" || (within(s.Repo, root) && within(root, s.Repo)) {
		return ""
	}
	if task := requestedTask(s, root); task != "" {
		return fmt.Sprintf("; %s is the worktree of task session %s, which this Session requested: to apply a diff the task left in its scratch, run `c3po harness apply --session %s <diff>`", root, task, task)
	}
	return fmt.Sprintf("; to change %s, run `c3po harness task --repo %s <agent>`", root, root)
}

// readOnly refuses a write, a merge, or a commit from a read-only Session, as a
// refused Step with the guard read_only.
func readOnly(s *Session, req brokerwire.Request, stderr io.Writer) int {
	action := "edit"
	switch req.Op {
	case "delete", "merge", "commit":
		action = req.Op
	}
	why := fmt.Sprintf("session %s is read-only; the broker does not %s for it", s.ID, req.Op)
	if err := refuseStep(s.ID, action, strings.Join(req.Args, " "), "read_only", why); err != nil {
		fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
	}
	fmt.Fprintf(stderr, "c3po: %s refused: %s\n", req.Op, why)
	return 1
}

// recordWrite writes the request's Step. When the command wrote, each file
// it named gets its hash now as the last hash the broker recorded: the new
// bytes, or "" for a file a delete or move took away. A refusal the broker
// did not make itself is named for the command.
func (b *Broker) recordWrite(s *Session, op string, targets []string, refusal string, code int, written bool) error {
	action := "edit"
	if op == "delete" {
		action = "delete"
	}
	rels := make([]string, len(targets))
	for i, target := range targets {
		rels[i] = target
		if r, err := filepath.Rel(s.Worktree, target); err == nil && within(s.Worktree, target) {
			rels[i] = r
		}
	}
	detail := strings.Join(rels, ", ")
	if code == 0 {
		checks := []Check{{Name: "worktree", Result: "allowed"}, {Name: "hash", Result: "passed"}, {Name: "cc_gate", Result: "passed"}}
		if err := recordStep(s.ID, action, "executed", detail, checks); err != nil {
			return err
		}
		if !written {
			return nil
		}
		hashes := map[string]string{}
		for i, target := range targets {
			hashes[rels[i]] = fileHash(target)
		}
		return recordFiles(s.ID, hashes)
	}
	switch {
	case len(targets) == 0:
		refusal = "usage"
	case refusal == "":
		refusal = op
	}
	return refuseStep(s.ID, action, detail, refusal, fmt.Sprintf("exit %d", code))
}

func hasArg(args []string, want string) bool {
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}

// confined is the command that runs argv inside the Session's sandbox, in
// dir, with env.
func (b *Broker) confined(s *Session, dir string, env, argv []string) (*exec.Cmd, error) {
	policy, err := json.Marshal(s.policy(b.Host, b.Config.othersState(s.profile.Name, b.Host.Home)))
	if err != nil {
		return nil, err
	}
	args := []string{"__confine"}
	if b.AllowKernelGaps {
		args = append(args, allowKernelGaps)
	}
	cmd := exec.Command(b.Self, append(append(args, string(policy), "--"), argv...)...)
	cmd.SysProcAttr = seal.Namespace()
	cmd.Dir = dir
	cmd.Env = env
	return cmd, nil
}

// sessionEnv is the agent environment for s, with its credentials.
func (b *Broker) sessionEnv(s *Session) ([]string, error) {
	creds, err := loadCredentials(or(b.Config.Crypt, "nebula"), s.profile)
	if err != nil {
		return nil, err
	}
	return s.agentEnv(withAccount(s.profile.Name, b.Env), b.Config.allCredentials(b.Host.Home), creds), nil
}

// exitCode is the exit status of a finished command.
func exitCode(err error) int {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode()
	}
	if err != nil {
		return 1
	}
	return 0
}

// Closed is what the broker found when a Session closed.
type Closed struct {
	Bypass []string
	Checks []Check
}

// close stops the Session's socket, reports every worktree file the broker
// did not write as a bypass, runs the closing checks, and closes the
// Session and its Leases.
func (b *Broker) close(s *Session) (Closed, error) {
	b.stop(s)
	var out Closed
	bypass, err := reconcile(s)
	if err != nil {
		return out, err
	}
	out.Bypass = bypass
	out.Checks = b.runChecks(s, s.Worktree)
	if len(out.Checks) > 0 {
		if err := recordStep(s.ID, "run", "executed", "closing checks", out.Checks); err != nil {
			return out, err
		}
	}
	return out, endSession(s)
}

// runChecks runs each configured check confined to s, in dir.
func (b *Broker) runChecks(s *Session, dir string) []Check {
	var out []Check
	for _, check := range b.Config.Checks {
		env := s.agentEnv(b.Env, b.Config.allCredentials(b.Host.Home), nil)
		cmd, err := b.confined(s, dir, env, []string{"/bin/sh", "-c", check})
		result, detail := "passed", ""
		if err == nil {
			var buf bytes.Buffer
			cmd.Stdout, cmd.Stderr = &buf, &buf
			err = cmd.Run()
			detail = tail(buf.String(), 400)
		}
		if err != nil {
			result = "failed"
			detail = err.Error() + ": " + detail
		}
		out = append(out, Check{Name: check, Result: result, Detail: detail})
	}
	return out
}

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

// report prints what a close found.
func report(w io.Writer, s *Session, c Closed) {
	for _, path := range c.Bypass {
		fmt.Fprintf(w, "c3po: session %s: bypass: %s changed outside the broker\n", s.ID, path)
	}
	for _, check := range c.Checks {
		fmt.Fprintf(w, "c3po: session %s: check %s: %s\n", s.ID, check.Name, check.Result)
	}
}
