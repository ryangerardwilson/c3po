package harness

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

const landUsage = "usage: c3po harness land --session <id>"

// parseLand reads c3po harness land --session <id>. It takes no path, repo,
// or branch: the checkout is the one listed under [[task]] for the task's
// repo, and the branch is the task's.
func parseLand(args []string) (string, error) {
	if len(args) != 2 || args[0] != "--session" || args[1] == "" || args[1][0] == '-' {
		return "", fmt.Errorf("%s", landUsage)
	}
	return args[1], nil
}

// land is c3po harness land from inside s: it fast-forwards the task
// repo's checkout, the path listed under [[task]], to the branch of a task
// s requested. When the checkout cannot fast-forward and the task was cut
// from a branch with --base, it fast-forwards that branch instead, and the
// checkout's HEAD stays where it is. The broker runs git there from
// outside the sandbox, which still cannot write that checkout's .git. It
// refuses, writing nothing, when s did not request the task, when the
// checkout is the task's own worktree, or when neither the checkout nor
// the base branch can fast-forward. It does not rebase or force, and the
// task branch stays. The land is a Step on the task and on s, whose lever
// is reversible: nothing checked the content, and the reflog holds the
// commit it left.
func (b *Broker) land(s *Session, req brokerwire.Request, stdout, stderr io.Writer) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	id, err := parseLand(req.Args)
	steps := publishSteps{op: "land", caller: s, target: sessionExists(id)}
	if err != nil {
		steps.refuse(stderr, strings.Join(req.Args, " "), "usage", err.Error())
		return 2
	}
	t, why := publishTargetFor(s, id)
	if why == "" && t.RequestedBy != s.ID {
		why = fmt.Sprintf("session %s did not request session %s with c3po harness task; only a task's requester lands it", s.ID, id)
	}
	checkout := ""
	if why == "" {
		checkout, why = b.taskCheckout(t)
	}
	if why != "" {
		steps.refuse(stderr, id, "land", why)
		return 1
	}
	l, why := landTask(checkout, t)
	if why != "" {
		steps.refuse(stderr, checkout, "land", why)
		return 1
	}
	if l.base == "" {
		steps.executedWith(stderr, checkout+" "+l.from+".."+l.to,
			[]Check{{Name: "checkout", Result: "allowed", Detail: checkout}, lever(leverReversible)})
		if l.from == l.to {
			fmt.Fprintf(stdout, "%s is already at %s, the head of branch %s\n", checkout, l.to, t.Branch)
			return 0
		}
		fmt.Fprintf(stdout, "landed %s at %s from branch %s; the branch stays, and nothing was pushed\n", checkout, l.to, t.Branch)
		return 0
	}
	steps.executedWith(stderr, checkout+" "+l.base+" "+l.from+".."+l.to,
		[]Check{{Name: "base", Result: "allowed", Detail: checkout + " " + l.base}, lever(leverReversible)})
	if l.from == l.to {
		fmt.Fprintf(stdout, "branch %s in %s is already at %s, the head of branch %s; %s\n", l.base, checkout, l.to, t.Branch, l.pushed)
		return 0
	}
	fmt.Fprintf(stdout, "landed branch %s, which the task was cut from, in %s at %s from branch %s; the checkout's HEAD did not move: %s; %s\n",
		l.base, checkout, l.to, t.Branch, l.why, l.pushed)
	return 0
}

// landing is what a land moved from and to. base is the branch the task
// was cut from when the land moved it instead of the checkout, or "", why
// is why the checkout did not move, and pushed is what became of the base
// branch's upstream.
type landing struct {
	from, to, base, why, pushed string
}

// landTask fast-forwards checkout to the head of t's branch when it can,
// and otherwise the branch t was cut from. It writes nothing when neither
// can fast-forward.
func landTask(checkout string, t publishTarget) (landing, string) {
	if wt, err := filepath.EvalSymlinks(t.Worktree); err == nil && filepath.Clean(wt) == checkout {
		return landing{}, fmt.Sprintf("%s is the task's own worktree; land moves the repo's checkout, not the worktree", checkout)
	}
	to, err := git(checkout, "rev-parse", "--verify", "--quiet", "refs/heads/"+t.Branch+"^{commit}")
	if err != nil || to == "" {
		return landing{}, fmt.Sprintf("branch %s is not in %s", t.Branch, checkout)
	}
	from, why := checkoutFastForward(checkout, t.Branch, to)
	if why == "" {
		return landing{from: from, to: to}, ""
	}
	if t.BaseBranch == "" {
		return landing{}, why + "; the task was not cut from a branch with --base, so no branch moves instead"
	}
	l, bwhy := baseFastForward(checkout, t.BaseBranch, t.Branch, to)
	if bwhy != "" {
		return landing{}, why + "; " + bwhy
	}
	l.why = why
	return l, ""
}

// checkoutFastForward runs git merge --ff-only in checkout to to, the head
// of branch, with hooks off, and returns the commit it moved from. It
// checks first and writes nothing when the checkout is detached, is dirty,
// untracked files included, or is not an ancestor of to.
func checkoutFastForward(checkout, branch, to string) (string, string) {
	ref, err := git(checkout, "symbolic-ref", "-q", "HEAD")
	if err != nil || ref == "" {
		return "", fmt.Sprintf("HEAD of %s is detached; land moves only a checked-out branch", checkout)
	}
	status, err := git(checkout, "status", "--porcelain", "--untracked-files=normal")
	if err != nil {
		return "", err.Error()
	}
	if status != "" {
		return "", fmt.Sprintf("%s has uncommitted changes: the operator has uncommitted work there; it is left as it is, and nothing was merged", checkout)
	}
	from, err := git(checkout, "rev-parse", "HEAD")
	if err != nil {
		return "", err.Error()
	}
	if _, err := git(checkout, "merge-base", "--is-ancestor", from, to); err != nil {
		return "", fmt.Sprintf("%s at %s on %s is not an ancestor of branch %s at %s; not a fast-forward, nothing is rebased or forced",
			checkout, from, strings.TrimPrefix(ref, "refs/heads/"), branch, to)
	}
	if from == to {
		return from, ""
	}
	if _, err := git(checkout, identity(checkout, "merge", "--ff-only", "--quiet", to)...); err != nil {
		return "", err.Error()
	}
	return from, ""
}

// baseFastForward moves base, the branch a task was cut from, to to, the
// head of the task's branch, with git update-ref and hooks off, and
// fast-forward pushes it to its upstream. It refuses, writing nothing,
// when base is missing, is checked out in a worktree that is still there,
// or is not an ancestor of to.
func baseFastForward(checkout, base, branch, to string) (landing, string) {
	ref := "refs/heads/" + base
	from, err := git(checkout, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	if err != nil || from == "" {
		return landing{}, fmt.Sprintf("branch %s, which the task was cut from, is not in %s", base, checkout)
	}
	if at := checkedOutAt(checkout, ref); at != "" {
		return landing{}, fmt.Sprintf("branch %s, which the task was cut from, is checked out at %s; land does not move a checked-out branch under its files", base, at)
	}
	if _, err := git(checkout, "merge-base", "--is-ancestor", from, to); err != nil {
		return landing{}, fmt.Sprintf("branch %s at %s, which the task was cut from, is not an ancestor of branch %s at %s; not a fast-forward, nothing is rebased or forced",
			base, from, branch, to)
	}
	if from != to {
		if _, err := git(checkout, identity(checkout, "update-ref", "-m", "c3po harness land: fast-forward to "+branch, ref, to, from)...); err != nil {
			return landing{}, err.Error()
		}
	}
	return landing{from: from, to: to, base: base, pushed: pushBase(checkout, base, to)}, ""
}

// checkedOutAt is the worktree of checkout's repo that has ref checked out
// and is still on disk, or "". A prunable worktree, whose directory is
// gone, has no files a moved ref could leave behind.
func checkedOutAt(checkout, ref string) string {
	out, err := git(checkout, "worktree", "list", "--porcelain")
	if err != nil {
		return checkout
	}
	for _, block := range strings.Split(out, "\n\n") {
		var path, branch string
		prunable := false
		for _, line := range strings.Split(block, "\n") {
			switch k, v, _ := strings.Cut(line, " "); k {
			case "worktree":
				path = v
			case "branch":
				branch = v
			case "prunable":
				prunable = true
			}
		}
		if branch == ref && !prunable {
			return path
		}
	}
	return ""
}

// pushBase fast-forward pushes base, now at to, to its upstream, and says
// what it did. It leaves the remote alone, and says so, when base has no
// upstream on a remote, the remote cannot be read, the upstream is not on
// the remote, or the remote's head is not an ancestor of to.
func pushBase(checkout, base, to string) string {
	remote, _ := git(checkout, "config", "--get", "branch."+base+".remote")
	merge, _ := git(checkout, "config", "--get", "branch."+base+".merge")
	if remote == "" || remote == "." || !strings.HasPrefix(merge, "refs/heads/") {
		return "it has no upstream, so nothing was pushed"
	}
	upstream := remote + "/" + strings.TrimPrefix(merge, "refs/heads/")
	out, err := git(checkout, "ls-remote", remote, merge)
	if err != nil {
		return fmt.Sprintf("the remote was left alone: %s", err)
	}
	at := ""
	for _, line := range strings.Split(out, "\n") {
		if hash, name, _ := strings.Cut(line, "\t"); name == merge {
			at = hash
		}
	}
	switch {
	case at == "":
		return fmt.Sprintf("its upstream %s is not on the remote; the remote was left alone, and nothing was pushed", upstream)
	case at == to:
		return fmt.Sprintf("its upstream %s is already at %s", upstream, to)
	}
	if _, err := git(checkout, "merge-base", "--is-ancestor", at, to); err != nil {
		return fmt.Sprintf("its upstream %s at %s is not an ancestor of %s; not a fast-forward, the remote was left alone, and nothing was pushed", upstream, at, to)
	}
	if _, err := git(checkout, identity(checkout, "push", "--no-verify", "--quiet", remote, to+":"+merge)...); err != nil {
		return fmt.Sprintf("the push to %s failed and the remote was left alone: %s", upstream, err)
	}
	return fmt.Sprintf("pushed %s to %s as a fast-forward", to, upstream)
}

// taskCheckout is the checkout listed under [[task]] for t's repo, with
// symlinks resolved, or why there is none.
func (b *Broker) taskCheckout(t publishTarget) (string, string) {
	s, err := loadSession(t.ID)
	if err != nil {
		return "", err.Error()
	}
	for _, task := range b.Config.Tasks {
		if root := resolvedRoot(expand(task.Repo, b.Host.Home)); root != "" && root == filepath.Clean(s.Repo) {
			return root, ""
		}
	}
	return "", fmt.Sprintf("%s is not listed under [[task]] in %s", s.Repo, ConfigPath(b.Host.Home))
}
