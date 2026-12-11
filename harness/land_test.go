package harness

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
	"github.com/ryangerardwilson/c3po/internal/sqlxdb"
)

// landWorld is a requester and a writable task it asked for on another
// repo, with t.txt committed on the task's branch. checkout is that repo's
// checkout as the broker resolves it.
type landWorld struct {
	*world
	requester, task *Session
	checkout, tip   string
}

func newLandWorld(t *testing.T) landWorld {
	t.Helper()
	return newLandWorldFrom(t, nil)
}

// newLandWorldFrom is newLandWorld with the task cut from the base prepare
// returns after it ran in the task's repo.
func newLandWorldFrom(t *testing.T, prepare func(repo string) string) landWorld {
	t.Helper()
	w := newWorld(t)
	requester := w.session()
	other, _ := w.taskRepo()
	base := ""
	if prepare != nil {
		base = prepare(other)
	}
	p, _ := w.broker.Config.Profile("claude", w.home)
	task, why, err := w.broker.openTask(requester, p, other, taskRequest{agent: "claude", base: base})
	if why != "" || err != nil {
		t.Fatalf("task %s %v", why, err)
	}
	writeFile(t, filepath.Join(task.Worktree, "t.txt"), "t\n")
	var out, errb bytes.Buffer
	if code := w.broker.commit(requester, brokerwire.Request{Op: "commit", Args: []string{"--session", task.ID, "-m", "ship"}}, &out, &errb); code != 0 {
		t.Fatalf("commit %d: %s %s", code, out.String(), errb.String())
	}
	tip, _ := git(other, "rev-parse", task.Branch)
	return landWorld{world: w, requester: requester, task: task, checkout: resolvedRoot(other), tip: tip}
}

func (l landWorld) land(caller *Session, args ...string) (string, string, int) {
	var out, errb bytes.Buffer
	code := l.broker.land(caller, brokerwire.Request{Op: "land", Args: args}, &out, &errb)
	return out.String(), errb.String(), code
}

func (l landWorld) head() string {
	head, _ := git(l.checkout, "rev-parse", "HEAD")
	return head
}

// A requester lands its committed task: the clean [[task]] checkout moves
// to the task's branch, the branch stays, and the land is a Step on both
// Sessions with a reversible lever.
func TestALandFastForwardsACleanCheckout(t *testing.T) {
	l := newLandWorld(t)
	out, errb, code := l.land(l.requester, "--session", l.task.ID)
	if code != 0 || !strings.Contains(out, "landed "+l.checkout+" at "+l.tip) {
		t.Fatalf("land %d: %s %s", code, out, errb)
	}
	if l.head() != l.tip || readFile(t, filepath.Join(l.checkout, "t.txt")) != "t\n" {
		t.Fatal("the checkout did not move to the task's branch")
	}
	if ref, _ := git(l.checkout, "symbolic-ref", "HEAD"); ref != "refs/heads/main" {
		t.Fatalf("HEAD is %s", ref)
	}
	if branch, err := git(l.checkout, "rev-parse", "--verify", l.task.Branch); err != nil || branch != l.tip {
		t.Fatalf("the task branch did not stay: %s %v", branch, err)
	}
	if stepCount(t, l.task, "land", "executed") != 1 || stepCount(t, l.requester, "land", "executed") != 1 {
		t.Fatal("the land is not a Step on both Sessions")
	}
	if checks, err := stepChecks(l.task.ID, "land"); err != nil || len(checks) != 2 || checks[1] != lever(leverReversible) {
		t.Fatalf("checks: %+v %v", checks, err)
	}
	out, errb, code = l.land(l.requester, "--session", l.task.ID)
	if code != 0 || !strings.Contains(out, "already at "+l.tip) {
		t.Fatalf("second land %d: %s %s", code, out, errb)
	}
}

// A checkout with the operator's uncommitted work, a change to a tracked
// file or an untracked file, is refused by name and left as it was.
func TestALandOfADirtyCheckoutIsRefused(t *testing.T) {
	l := newLandWorld(t)
	before := l.head()
	for _, dirty := range []string{"f.txt", "untracked.txt"} {
		path := filepath.Join(l.checkout, dirty)
		writeFile(t, path, "operator\n")
		out, errb, code := l.land(l.requester, "--session", l.task.ID)
		if code != 1 || !strings.Contains(errb, l.checkout+" has uncommitted changes: the operator has uncommitted work there") {
			t.Fatalf("land over %s %d: %s %s", dirty, code, out, errb)
		}
		if l.head() != before || readFile(t, path) != "operator\n" {
			t.Fatalf("the refused land changed the checkout over %s", dirty)
		}
		if _, err := git(l.checkout, "checkout", "-q", "--", "f.txt"); err != nil {
			t.Fatal(err)
		}
	}
	if status, _ := git(l.checkout, "status", "--porcelain"); status != "?? untracked.txt" {
		t.Fatalf("status %q", status)
	}
	assertRefused(t, l.task, "land", "land")
	assertRefused(t, l.requester, "land", "land")
}

// A checkout whose branch moved past the task's base is not a
// fast-forward: it is refused and neither side moves.
func TestALandThatIsNotAFastForwardIsRefused(t *testing.T) {
	l := newLandWorld(t)
	writeFile(t, filepath.Join(l.checkout, "f.txt"), "f3\n")
	if _, err := git(l.checkout, "-c", "commit.gpgsign=false", "commit", "-q", "-am", "three"); err != nil {
		t.Fatal(err)
	}
	before := l.head()
	out, errb, code := l.land(l.requester, "--session", l.task.ID)
	if code != 1 || !strings.Contains(errb, "not a fast-forward") {
		t.Fatalf("land %d: %s %s", code, out, errb)
	}
	if l.head() != before {
		t.Fatal("the checkout moved")
	}
	if tip, _ := git(l.checkout, "rev-parse", l.task.Branch); tip != l.tip {
		t.Fatal("the task branch moved")
	}
}

// Only the requester lands a task. A stranger, the task itself, a detached
// checkout, a checkout that is the task's own worktree, and a request
// without --session are refused, and the checkout stays.
func TestALandIsRefusedOutsideItsShape(t *testing.T) {
	l := newLandWorld(t)
	before := l.head()
	stranger := l.session()
	for _, c := range []struct {
		caller *Session
		args   []string
		code   int
		why    string
	}{
		{stranger, []string{"--session", l.task.ID}, 1, "nor a task it requested"},
		{l.task, []string{"--session", l.task.ID}, 1, "did not request session " + l.task.ID},
		{l.requester, nil, 2, landUsage},
		{l.requester, []string{l.task.ID}, 2, landUsage},
		{l.requester, []string{"--session", l.task.ID, l.checkout}, 2, landUsage},
	} {
		out, errb, code := l.land(c.caller, c.args...)
		if code != c.code || !strings.Contains(errb, c.why) {
			t.Fatalf("land %v by %s %d: %s %s", c.args, c.caller.ID, code, out, errb)
		}
	}

	if _, err := git(l.checkout, "checkout", "-q", "--detach"); err != nil {
		t.Fatal(err)
	}
	if out, errb, code := l.land(l.requester, "--session", l.task.ID); code != 1 || !strings.Contains(errb, "is detached") {
		t.Fatalf("detached land %d: %s %s", code, out, errb)
	}
	if _, err := git(l.checkout, "checkout", "-q", "main"); err != nil {
		t.Fatal(err)
	}

	wt := resolvedRoot(l.task.Worktree)
	l.broker.Config.Tasks = append(l.broker.Config.Tasks, taskConfig{Repo: wt, Agents: []string{"claude"}})
	if err := sqlxdb.Exec("UPDATE harness_session SET repo = " + q(wt) + " WHERE id = " + q(l.task.ID)); err != nil {
		t.Fatal(err)
	}
	if out, errb, code := l.land(l.requester, "--session", l.task.ID); code != 1 || !strings.Contains(errb, "is the task's own worktree") {
		t.Fatalf("worktree land %d: %s %s", code, out, errb)
	}
	if l.head() != before {
		t.Fatal("a refused land moved the checkout")
	}
}

// The sandbox does not gain the checkout's .git: a fast-forward run
// directly in the requester's Session still fails, and the land through
// the broker is the way.
func TestADirectFastForwardInTheSandboxStillFails(t *testing.T) {
	needLandlock(t)
	l := newLandWorld(t)
	before := l.head()
	if out, code := l.inside(l.requester, l.requester.Worktree, "git", "-C", l.checkout, "merge", "--ff-only", l.task.Branch); code == 0 || !strings.Contains(out, "Permission denied") {
		t.Fatalf("a fast-forward inside the sandbox %d: %s", code, out)
	}
	if l.head() != before {
		t.Fatal("the sandbox moved the checkout")
	}
	if out, code := l.inside(l.requester, l.requester.Worktree, l.broker.Self, "harness", "land", "--session", l.task.ID); code != 0 || !strings.Contains(out, "landed "+l.checkout) {
		t.Fatalf("land through the broker %d: %s", code, out)
	}
	if l.head() != l.tip {
		t.Fatal("the land did not move the checkout")
	}
}

// After a land, c3po harness merge still merges a child into its parent's
// worktree and leaves the task's checkout where the land put it.
func TestAChildMergeStillTargetsTheParentWorktree(t *testing.T) {
	needLandlock(t)
	l := newLandWorld(t)
	l.broker.Config.Spawn = Limits{Depth: 1, FanOut: 2, Budget: 2}
	if _, errb, code := l.land(l.requester, "--session", l.task.ID); code != 0 {
		t.Fatalf("land %d: %s", code, errb)
	}
	parent := l.requester
	one := fileHash(filepath.Join(parent.Worktree, "a.txt"))
	var out, errb bytes.Buffer
	patch := l.broker.Self + " ast patch a.txt --expect-hash " + one + " --old one --new ONE"
	if code := l.broker.spawn(parent, spawnReq("claude", "--", "-c", patch), &out, &errb); code != 0 || strings.Contains(errb.String(), "failed") {
		t.Fatalf("child %d: %s %s", code, out.String(), errb.String())
	}
	child := lastChild(t, parent, nil)
	if got, code := l.inside(parent, parent.Worktree, l.broker.Self, "harness", "merge", child); code != 0 {
		t.Fatalf("merge %d: %s", code, got)
	}
	if readFile(t, filepath.Join(parent.Worktree, "a.txt")) != "ONE\n" {
		t.Fatal("the child was not merged into the parent's worktree")
	}
	if l.head() != l.tip {
		t.Fatal("the merge moved the task's checkout")
	}
	if status, _ := git(l.checkout, "status", "--porcelain"); status != "" {
		t.Fatalf("the merge changed the task's checkout: %s", status)
	}
}
