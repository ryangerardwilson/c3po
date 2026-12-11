package harness

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryangerardwilson/c3po/internal/sqlxdb"
)

// gitIn runs git in dir and fails the test when it fails.
func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := git(dir, append([]string{"-c", "commit.gpgsign=false"}, args...)...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// divergeFromFeat makes branch feat at main's head and leaves the checkout
// on branch other, one commit past it, so the checkout cannot fast-forward
// to a task cut from feat, which it returns.
func divergeFromFeat(t *testing.T) func(string) string {
	return func(repo string) string {
		gitIn(t, repo, "branch", "feat")
		gitIn(t, repo, "checkout", "-q", "-b", "other")
		writeFile(t, filepath.Join(repo, "f.txt"), "other\n")
		gitIn(t, repo, "commit", "-q", "-am", "other")
		return "feat"
	}
}

func (l landWorld) ref(name string) string {
	at, _ := git(l.checkout, "rev-parse", "--verify", "--quiet", name)
	return at
}

func (l landWorld) branch() string {
	ref, _ := git(l.checkout, "symbolic-ref", "-q", "HEAD")
	return ref
}

// A checkout on another branch cannot fast-forward to a task cut from
// feat: land moves feat to the task's head with update-ref, the checkout
// stays on its branch at its commit, and with no upstream nothing is
// pushed. The Task records the branch, and the land is a Step on both
// Sessions.
func TestALandMovesTheBaseBranchWhenTheCheckoutCannot(t *testing.T) {
	l := newLandWorldFrom(t, divergeFromFeat(t))
	before := l.head()
	var rows []struct {
		Base string `json:"base_branch"`
	}
	if err := sqlxdb.Query("SELECT t.base_branch FROM harness_task t JOIN harness_session s ON s.task_id = t.id WHERE s.id = "+q(l.task.ID), &rows); err != nil || len(rows) != 1 || rows[0].Base != "feat" {
		t.Fatalf("task base branch %+v %v", rows, err)
	}
	out, errb, code := l.land(l.requester, "--session", l.task.ID)
	if code != 0 || !strings.Contains(out, "landed branch feat, which the task was cut from, in "+l.checkout+" at "+l.tip) ||
		!strings.Contains(out, "not a fast-forward") || !strings.Contains(out, "it has no upstream, so nothing was pushed") {
		t.Fatalf("land %d: %s %s", code, out, errb)
	}
	if l.ref("feat") != l.tip || l.head() != before || l.branch() != "refs/heads/other" {
		t.Fatalf("feat %s head %s on %s", l.ref("feat"), l.head(), l.branch())
	}
	if readFile(t, filepath.Join(l.checkout, "f.txt")) != "other\n" {
		t.Fatal("the checkout's files changed")
	}
	if checks, err := stepChecks(l.task.ID, "land"); err != nil || len(checks) != 2 || checks[0].Name != "base" || checks[1] != lever(leverReversible) {
		t.Fatalf("checks: %+v %v", checks, err)
	}
	if stepCount(t, l.requester, "land", "executed") != 1 {
		t.Fatal("the land is not a Step on the requester")
	}
	out, errb, code = l.land(l.requester, "--session", l.task.ID)
	if code != 0 || !strings.Contains(out, "branch feat in "+l.checkout+" is already at "+l.tip) {
		t.Fatalf("second land %d: %s %s", code, out, errb)
	}
}

// A checkout that can fast-forward still moves, as before, even when the
// task was cut from a branch: that branch stays.
func TestALandStillMovesACheckoutThatCanFastForward(t *testing.T) {
	l := newLandWorldFrom(t, func(repo string) string { gitIn(t, repo, "branch", "feat"); return "feat" })
	feat := l.ref("feat")
	out, errb, code := l.land(l.requester, "--session", l.task.ID)
	if code != 0 || !strings.Contains(out, "landed "+l.checkout+" at "+l.tip) {
		t.Fatalf("land %d: %s %s", code, out, errb)
	}
	if l.head() != l.tip || l.branch() != "refs/heads/main" || l.ref("feat") != feat {
		t.Fatalf("head %s on %s, feat %s", l.head(), l.branch(), l.ref("feat"))
	}
}

// A dirty checkout that cannot fast-forward keeps its branch, commit, and
// the operator's work, and the base branch still moves.
func TestALandOverADirtyCheckoutMovesOnlyTheBase(t *testing.T) {
	l := newLandWorldFrom(t, divergeFromFeat(t))
	before := l.head()
	writeFile(t, filepath.Join(l.checkout, "f.txt"), "operator\n")
	writeFile(t, filepath.Join(l.checkout, "untracked.txt"), "operator\n")
	out, errb, code := l.land(l.requester, "--session", l.task.ID)
	if code != 0 || !strings.Contains(out, "has uncommitted changes") || !strings.Contains(out, "landed branch feat") {
		t.Fatalf("land %d: %s %s", code, out, errb)
	}
	if l.ref("feat") != l.tip || l.head() != before || l.branch() != "refs/heads/other" {
		t.Fatalf("feat %s head %s on %s", l.ref("feat"), l.head(), l.branch())
	}
	if status, _ := git(l.checkout, "status", "--porcelain"); status != "M f.txt\n?? untracked.txt" {
		t.Fatalf("status %q", status)
	}
}

// A base branch that moved past the task's base is not a fast-forward: the
// land is refused, and neither it, the checkout, nor the task branch moves.
func TestALandOfANonAncestorBaseIsRefused(t *testing.T) {
	l := newLandWorldFrom(t, divergeFromFeat(t))
	gitIn(t, l.checkout, "checkout", "-q", "feat")
	writeFile(t, filepath.Join(l.checkout, "f.txt"), "feat\n")
	gitIn(t, l.checkout, "commit", "-q", "-am", "feat")
	gitIn(t, l.checkout, "checkout", "-q", "other")
	feat, before := l.ref("feat"), l.head()
	out, errb, code := l.land(l.requester, "--session", l.task.ID)
	if code != 1 || !strings.Contains(errb, "branch feat at "+feat+", which the task was cut from, is not an ancestor") {
		t.Fatalf("land %d: %s %s", code, out, errb)
	}
	if l.ref("feat") != feat || l.head() != before || l.branch() != "refs/heads/other" || l.ref(l.task.Branch) != l.tip {
		t.Fatal("a refused land moved a ref")
	}
	assertRefused(t, l.requester, "land", "land")
}

// A base branch that is checked out, in the checkout itself or in another
// worktree still on disk, is refused; one whose worktree is gone moves.
func TestALandDoesNotMoveACheckedOutBase(t *testing.T) {
	l := newLandWorldFrom(t, func(string) string { return "main" })
	writeFile(t, filepath.Join(l.checkout, "f.txt"), "main\n")
	gitIn(t, l.checkout, "commit", "-q", "-am", "main")
	if out, errb, code := l.land(l.requester, "--session", l.task.ID); code != 1 || !strings.Contains(errb, "branch main, which the task was cut from, is checked out at "+l.checkout) {
		t.Fatalf("land of the checkout's branch %d: %s %s", code, out, errb)
	}

	m := newLandWorldFrom(t, divergeFromFeat(t))
	feat := m.ref("feat")
	wt := filepath.Join(t.TempDir(), "feat")
	gitIn(t, m.checkout, "worktree", "add", "-q", wt, "feat")
	if out, errb, code := m.land(m.requester, "--session", m.task.ID); code != 1 || !strings.Contains(errb, "is checked out at ") {
		t.Fatalf("land of a checked-out branch %d: %s %s", code, out, errb)
	}
	if m.ref("feat") != feat {
		t.Fatal("a checked-out base moved")
	}
	if err := os.RemoveAll(wt); err != nil {
		t.Fatal(err)
	}
	if out, errb, code := m.land(m.requester, "--session", m.task.ID); code != 0 || m.ref("feat") != m.tip {
		t.Fatalf("land past a pruned worktree %d: %s %s", code, out, errb)
	}
}

// A task cut from a commit, not a branch, records none, and a checkout
// that cannot fast-forward to it is refused as before.
func TestALandOfATaskCutFromACommitMovesNoBranch(t *testing.T) {
	for name, base := range map[string]func(string) string{
		"commit":     func(repo string) string { divergeFromFeat(t)(repo); return gitIn(t, repo, "rev-parse", "feat") },
		"expression": func(repo string) string { divergeFromFeat(t)(repo); return "feat~0" },
	} {
		t.Run(name, func(t *testing.T) {
			w := newLandWorldFrom(t, base)
			feat, before := w.ref("feat"), w.head()
			out, errb, code := w.land(w.requester, "--session", w.task.ID)
			if code != 1 || !strings.Contains(errb, "the task was not cut from a branch with --base") {
				t.Fatalf("land %d: %s %s", code, out, errb)
			}
			if w.ref("feat") != feat || w.head() != before {
				t.Fatal("a refused land moved a ref")
			}
		})
	}
}

// A base branch with an upstream is pushed when the remote's head is an
// ancestor of the new tip. When it is not, the local branch still moves,
// the remote is left alone, and the land says so.
func TestALandPushesTheBaseOnlyAsAFastForward(t *testing.T) {
	for _, diverged := range []bool{false, true} {
		var bare string
		l := newLandWorldFrom(t, func(repo string) string {
			divergeFromFeat(t)(repo)
			bare = filepath.Join(t.TempDir(), "remote.git")
			gitIn(t, repo, "init", "-q", "--bare", bare)
			gitIn(t, repo, "remote", "add", "origin", bare)
			gitIn(t, repo, "push", "-q", "origin", "feat")
			gitIn(t, repo, "branch", "-q", "--set-upstream-to=origin/feat", "feat")
			if diverged {
				gitIn(t, repo, "push", "-q", "origin", "other:feat")
			}
			return "feat"
		})
		remote := gitIn(t, bare, "rev-parse", "feat")
		out, errb, code := l.land(l.requester, "--session", l.task.ID)
		if code != 0 || l.ref("feat") != l.tip {
			t.Fatalf("land diverged=%v %d: %s %s", diverged, code, out, errb)
		}
		got := gitIn(t, bare, "rev-parse", "feat")
		if diverged {
			if got != remote || !strings.Contains(out, "its upstream origin/feat at "+remote+" is not an ancestor of "+l.tip+"; not a fast-forward, the remote was left alone") {
				t.Fatalf("a diverged upstream: remote %s, %s", got, out)
			}
			continue
		}
		if got != l.tip || !strings.Contains(out, "pushed "+l.tip+" to origin/feat as a fast-forward") {
			t.Fatalf("the upstream: remote %s, %s", got, out)
		}
	}
}

// The sandbox does not gain the checkout's .git: moving the base branch
// directly in the requester's Session fails, and the land through the
// broker moves it.
func TestADirectBaseUpdateInTheSandboxStillFails(t *testing.T) {
	needLandlock(t)
	l := newLandWorldFrom(t, divergeFromFeat(t))
	feat := l.ref("feat")
	if out, code := l.inside(l.requester, l.requester.Worktree, "git", "-C", l.checkout, "update-ref", "refs/heads/feat", l.tip); code == 0 || !strings.Contains(out, "Permission denied") {
		t.Fatalf("an update-ref inside the sandbox %d: %s", code, out)
	}
	if l.ref("feat") != feat {
		t.Fatal("the sandbox moved feat")
	}
	if out, code := l.inside(l.requester, l.requester.Worktree, l.broker.Self, "harness", "land", "--session", l.task.ID); code != 0 || !strings.Contains(out, "landed branch feat") {
		t.Fatalf("land through the broker %d: %s", code, out)
	}
	if l.ref("feat") != l.tip {
		t.Fatal("the land did not move feat")
	}
}
