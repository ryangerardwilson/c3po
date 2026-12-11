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
// s requested. The broker runs git there from outside the sandbox, which
// still cannot write that checkout's .git. It refuses, writing nothing,
// when s did not request the task, when the checkout is the task's own
// worktree, is detached, has uncommitted or untracked files, or cannot
// fast-forward to the branch. It does not rebase, force, or push, and the
// branch stays. The land is a Step on the task and on s, whose lever is
// reversible: nothing checked the content, and the checkout's reflog holds
// the commit it left.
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
	from, to, why := fastForward(checkout, t)
	if why != "" {
		steps.refuse(stderr, checkout, "land", why)
		return 1
	}
	steps.executedWith(stderr, checkout+" "+from+".."+to,
		[]Check{{Name: "checkout", Result: "allowed", Detail: checkout}, lever(leverReversible)})
	if from == to {
		fmt.Fprintf(stdout, "%s is already at %s, the head of branch %s\n", checkout, to, t.Branch)
		return 0
	}
	fmt.Fprintf(stdout, "landed %s at %s from branch %s; the branch stays, and nothing was pushed\n", checkout, to, t.Branch)
	return 0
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

// fastForward runs git merge --ff-only in checkout to the head of t's
// branch, with hooks off, and returns the commits it moved from and to. It
// checks first and writes nothing when the checkout is t's worktree, is
// detached, is dirty, untracked files included, or is not an ancestor of
// the branch.
func fastForward(checkout string, t publishTarget) (string, string, string) {
	if wt, err := filepath.EvalSymlinks(t.Worktree); err == nil && filepath.Clean(wt) == checkout {
		return "", "", fmt.Sprintf("%s is the task's own worktree; land moves the repo's checkout, not the worktree", checkout)
	}
	ref, err := git(checkout, "symbolic-ref", "-q", "HEAD")
	if err != nil || ref == "" {
		return "", "", fmt.Sprintf("HEAD of %s is detached; land moves only a checked-out branch", checkout)
	}
	status, err := git(checkout, "status", "--porcelain", "--untracked-files=normal")
	if err != nil {
		return "", "", err.Error()
	}
	if status != "" {
		return "", "", fmt.Sprintf("%s has uncommitted changes: the operator has uncommitted work there; it is left as it is, and nothing was merged", checkout)
	}
	from, err := git(checkout, "rev-parse", "HEAD")
	if err != nil {
		return "", "", err.Error()
	}
	to, err := git(checkout, "rev-parse", "--verify", "--quiet", "refs/heads/"+t.Branch+"^{commit}")
	if err != nil || to == "" {
		return "", "", fmt.Sprintf("branch %s is not in %s", t.Branch, checkout)
	}
	if _, err := git(checkout, "merge-base", "--is-ancestor", from, to); err != nil {
		return "", "", fmt.Sprintf("%s at %s on %s is not an ancestor of branch %s at %s; not a fast-forward, nothing is rebased or forced",
			checkout, from, strings.TrimPrefix(ref, "refs/heads/"), t.Branch, to)
	}
	if from == to {
		return from, to, ""
	}
	if _, err := git(checkout, identity(checkout, "merge", "--ff-only", "--quiet", to)...); err != nil {
		return "", "", err.Error()
	}
	return from, to, ""
}
