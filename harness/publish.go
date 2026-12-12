package harness

import (
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
	"github.com/ryangerardwilson/c3po/internal/sqlxdb"
)

// The publish commands fetch, rebase, and push one Session's branch: c3po
// harness fetch [--session <id>] <remote> <branch>, rebase [--session <id>]
// <upstream>, and push [--session <id>] <remote> <branch>. Inside a Session
// the broker runs them; outside one the c3po process runs the same checks
// and the same git itself, since it is already outside every sandbox. They
// spawn nothing and do not change fan-out.

var (
	remoteRE = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	branchRE = regexp.MustCompile(`^[A-Za-z0-9._/-]+$`)
)

var publishUsage = map[string]string{
	"fetch":  "usage: c3po harness fetch [--session <id>] <remote> <branch>",
	"rebase": "usage: c3po harness rebase [--session <id>] <upstream>",
	"push":   "usage: c3po harness push [--session <id>] <remote> <branch>",
}

// publishRequest is one parsed publish command. remote is empty for a
// rebase, and ref is its upstream.
type publishRequest struct {
	op, session, remote, ref string
}

// publishTarget is the Session a publish command runs on, from its row.
type publishTarget struct {
	ID          string `json:"id"`
	Worktree    string `json:"worktree"`
	Branch      string `json:"branch"`
	RequestedBy string `json:"requested_by"`
	BaseBranch  string `json:"base_branch"`
	Jobs        int    `json:"jobs"`
}

// parsePublish reads the arguments of op. Each name is one token; no other
// argument is taken.
func parsePublish(op string, args []string) (publishRequest, error) {
	r := publishRequest{op: op}
	var pos []string
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--session" && i+1 < len(args) && r.session == "" && args[i+1] != "":
			i++
			r.session = args[i]
		case a == "" || a[0] == '-':
			return r, fmt.Errorf("unexpected argument %q; %s", a, publishUsage[op])
		default:
			pos = append(pos, a)
		}
	}
	want := 2
	if op == "rebase" {
		want = 1
	}
	if len(pos) != want {
		return r, errors.New(publishUsage[op])
	}
	if op == "rebase" {
		r.ref = pos[0]
		return r, refName("upstream", r.ref)
	}
	r.remote, r.ref = pos[0], pos[1]
	if !remoteRE.MatchString(r.remote) || strings.Contains(r.remote, "..") {
		return r, fmt.Errorf("remote %q is not one plain name: letters, digits, '.', '_', and '-'", r.remote)
	}
	return r, refName("branch", r.ref)
}

// refName refuses a branch or upstream that is not one plain ref token.
func refName(what, name string) error {
	if !branchRE.MatchString(name) || name[0] == '-' || strings.Contains(name, "..") || strings.HasPrefix(name, "/") ||
		strings.HasSuffix(name, "/") || strings.Contains(name, "//") || strings.HasSuffix(name, ".lock") {
		return fmt.Errorf("%s %q is not one plain name: letters, digits, '.', '_', '-', and '/'", what, name)
	}
	return nil
}

// publish is c3po harness fetch, rebase, or push from inside s. The broker
// holds its write lock for the git it runs.
func (b *Broker) publish(s *Session, req brokerwire.Request, stdout, stderr io.Writer) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return runPublish(s, req.Op, req.Args, stdout, stderr)
}

// publishCommand is a publish command run outside a Session, where
// --session is required.
func publishCommand(op string, args []string, stdout, stderr io.Writer) int {
	r, err := parsePublish(op, args)
	if err == nil && r.session == "" {
		err = fmt.Errorf("outside a harness Session, --session <id> is required; %s", publishUsage[op])
	}
	if err != nil {
		fmt.Fprintf(stderr, "c3po harness %s: %s\n", op, err)
		return 2
	}
	return runPublish(nil, op, args, stdout, stderr)
}

// runPublish resolves the target Session for caller (nil outside a
// Session), checks it, and runs op's git in its worktree. Each outcome is a
// Step on the target and, when the caller is another Session, on the
// caller with the target's id.
func runPublish(caller *Session, op string, args []string, stdout, stderr io.Writer) int {
	r, err := parsePublish(op, args)
	id := r.session
	if id == "" && caller != nil {
		id = caller.ID
	}
	steps := publishSteps{op: op, caller: caller, target: sessionExists(id)}
	if err != nil {
		steps.refuse(stderr, strings.Join(args, " "), "usage", err.Error())
		return 2
	}
	t, why := publishTargetFor(caller, id)
	if why != "" {
		steps.refuse(stderr, strings.Join(args, " "), "publish", why)
		return 1
	}
	var out string
	switch op {
	case "fetch":
		out, err = fetchBranch(t, r)
	case "rebase":
		out, err = rebaseBranch(t, r)
	default:
		out, err = pushBranch(t, r)
	}
	if err != nil {
		var usage usageErr
		guard, code := "git", 1
		if errors.As(err, &usage) {
			guard, code = "usage", 2
		}
		steps.refuse(stderr, strings.Join(args, " "), guard, err.Error())
		return code
	}
	steps.executed(stderr, out, t.Branch)
	fmt.Fprintln(stdout, out)
	return 0
}

// usageErr is a bad argument found only once the worktree is known: a
// remote it does not have.
type usageErr struct{ error }

// publishSteps records a publish command's Step on its target and on a
// different calling Session.
type publishSteps struct {
	op string
	// name is the command a refusal names, when it is not op.
	name   string
	caller *Session
	target string // "" when no Session has the id
}

func (p publishSteps) ids() [][2]string {
	var out [][2]string
	if p.target != "" {
		out = append(out, [2]string{p.target, ""})
	}
	if p.caller != nil && p.caller.ID != p.target {
		out = append(out, [2]string{p.caller.ID, p.target})
	}
	return out
}

func detailFor(target, detail string) string {
	if target == "" {
		return detail
	}
	return "session " + target + ": " + detail
}

func (p publishSteps) refuse(stderr io.Writer, detail, guard, why string) {
	for _, id := range p.ids() {
		if err := refuseStep(id[0], p.op, detailFor(id[1], detail), guard, why); err != nil {
			fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
		}
	}
	fmt.Fprintf(stderr, "c3po: %s refused: %s\n", or(p.name, p.op), why)
}

func (p publishSteps) executed(stderr io.Writer, detail, branch string) {
	p.executedWith(stderr, detail, []Check{{Name: "publish", Result: "allowed", Detail: branch}})
}

func (p publishSteps) executedWith(stderr io.Writer, detail string, checks []Check) {
	for _, id := range p.ids() {
		if err := recordStep(id[0], p.op, "executed", detailFor(id[1], detail), checks); err != nil {
			fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
		}
	}
}

// sessionExists is id when a Session row has it, or "".
func sessionExists(id string) string {
	if id == "" {
		return ""
	}
	if n, err := countWhere("harness_session", "id = "+q(id)); err != nil || n == 0 {
		return ""
	}
	return id
}

// publishTargetFor is the Session id names for caller, or why it is
// refused, for a publish command or a commit. A read-only caller is
// refused. Inside a Session the target is
// the caller or a task Session the caller requested, ended or open. A task
// Session that never held a job Lease was opened read-only and is refused.
func publishTargetFor(caller *Session, id string) (publishTarget, string) {
	if caller != nil && caller.ReadOnly {
		return publishTarget{}, fmt.Sprintf("session %s is read-only; it cannot commit, fetch, rebase, or push", caller.ID)
	}
	var rows []publishTarget
	err := sqlxdb.Query("SELECT s.id, s.worktree, s.branch, COALESCE(t.requested_by, '') AS requested_by, COALESCE(t.base_branch, '') AS base_branch, "+
		"(SELECT COUNT(*) FROM harness_lease l WHERE l.session_id = s.id AND l.kind = 'job') AS jobs "+
		"FROM harness_session s JOIN harness_task t ON t.id = s.task_id WHERE s.id = "+q(id), &rows)
	if err != nil {
		return publishTarget{}, err.Error()
	}
	if len(rows) == 0 {
		return publishTarget{}, fmt.Sprintf("there is no session %s", id)
	}
	t := rows[0]
	if caller != nil && t.ID != caller.ID && t.RequestedBy != caller.ID {
		return t, fmt.Sprintf("session %s is neither session %s nor a task it requested", t.ID, caller.ID)
	}
	if t.RequestedBy != "" && t.Jobs == 0 && (caller == nil || t.ID != caller.ID) {
		return t, fmt.Sprintf("session %s is a read-only task; it never held a writer Lease", t.ID)
	}
	return t, ""
}

// onBranch checks that the target's HEAD is its own branch and that remote,
// when given, is one of its worktree's remotes.
func onBranch(t publishTarget, remote string) error {
	head, err := git(t.Worktree, "symbolic-ref", "-q", "HEAD")
	if err != nil || head != "refs/heads/"+t.Branch {
		return fmt.Errorf("HEAD of %s is not refs/heads/%s", t.Worktree, t.Branch)
	}
	if remote == "" {
		return nil
	}
	remotes, err := git(t.Worktree, "remote")
	if err != nil {
		return err
	}
	if !slices.Contains(strings.Fields(remotes), remote) {
		return usageErr{fmt.Errorf("%s is not a remote of %s", remote, t.Worktree)}
	}
	return nil
}

// fetchBranch updates only refs/remotes/<remote>/<branch>.
func fetchBranch(t publishTarget, r publishRequest) (string, error) {
	if err := onBranch(t, r.remote); err != nil {
		return "", err
	}
	if _, err := git(t.Worktree, "fetch", "--no-tags", r.remote, "refs/heads/"+r.ref+":refs/remotes/"+r.remote+"/"+r.ref); err != nil {
		return "", err
	}
	return "fetched " + r.remote + "/" + r.ref, nil
}

// rebaseBranch rebases the target's branch onto upstream with hooks off
// and the unsigned identity commit uses. It refuses, and leaves alone, a
// rebase already in progress; one of its own that fails is aborted.
func rebaseBranch(t publishTarget, r publishRequest) (string, error) {
	for _, dir := range []string{"rebase-merge", "rebase-apply"} {
		path, err := git(t.Worktree, "rev-parse", "--path-format=absolute", "--git-path", dir)
		if err != nil {
			return "", err
		}
		if _, err := os.Stat(path); err == nil {
			return "", fmt.Errorf("a rebase is already in progress in %s (%s); it is left as it is", t.Worktree, dir)
		}
	}
	if err := onBranch(t, ""); err != nil {
		return "", err
	}
	up, err := git(t.Worktree, "rev-parse", "--verify", "--quiet", r.ref+"^{commit}")
	if err != nil || up == "" {
		return "", usageErr{fmt.Errorf("%s is not a commit in %s", r.ref, t.Worktree)}
	}
	old, err := git(t.Worktree, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	ahead, err := git(t.Worktree, "rev-list", "--count", "HEAD.."+up)
	if err != nil {
		return "", err
	}
	if ahead == "0" {
		return "already on " + r.ref, nil
	}
	if _, err := git(t.Worktree, identity(t.Worktree, "-c", "core.hooksPath=/dev/null", "rebase", up)...); err != nil {
		_, _ = git(t.Worktree, "rebase", "--abort")
		return "", err
	}
	head, err := git(t.Worktree, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("rebased %s..%s onto %s", old, head, r.ref), nil
}

// pushBranch pushes HEAD to refs/heads/<branch> on remote without a force
// and without the pre-push hook. A remote branch HEAD does not contain is
// refused.
func pushBranch(t publishTarget, r publishRequest) (string, error) {
	if err := onBranch(t, r.remote); err != nil {
		return "", err
	}
	head, err := git(t.Worktree, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	ref := "refs/heads/" + r.ref
	remote, err := git(t.Worktree, "ls-remote", r.remote, ref)
	if err != nil {
		return "", err
	}
	if at, _, _ := strings.Cut(remote, "\t"); at == head {
		return "already on " + r.remote + "/" + r.ref, nil
	} else if at != "" {
		if _, err := git(t.Worktree, "merge-base", "--is-ancestor", at, head); err != nil {
			return "", fmt.Errorf("%s/%s at %s is not an ancestor of HEAD %s; not a fast-forward, nothing is forced", r.remote, r.ref, at, head)
		}
	}
	if _, err := git(t.Worktree, "push", "--no-verify", r.remote, "HEAD:"+ref); err != nil {
		return "", err
	}
	return fmt.Sprintf("pushed %s to %s %s", head, r.remote, r.ref), nil
}
