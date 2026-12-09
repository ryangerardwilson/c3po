package harness

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

// Inside a Session, c3po harness commit -m ship commits the worktree on the
// Session's branch through the broker, which a git commit in the sandbox
// cannot. The repo's own branch does not move.
func TestACommitLandsOnTheSessionsBranch(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	s := w.session()
	main, _ := git(w.repo, "rev-parse", "HEAD")
	file := filepath.Join(s.Worktree, "a.txt")
	if out, code := w.inside(s, s.Worktree, w.broker.Self, "ast", "patch", "a.txt", "--expect-hash", fileHash(file), "--old", "one", "--new", "ONE"); code != 0 {
		t.Fatalf("patch %d: %s", code, out)
	}
	if out, code := w.inside(s, s.Worktree, "git", "-c", "commit.gpgsign=false", "commit", "-qam", "inside"); code == 0 {
		t.Fatalf("git commit inside the sandbox succeeded: %s", out)
	}
	out, code := w.inside(s, s.Worktree, w.broker.Self, "harness", "commit", "-m", "ship")
	if code != 0 || !strings.Contains(out, "on branch "+s.Branch) {
		t.Fatalf("commit %d: %s", code, out)
	}
	if subject, err := git(w.repo, "log", "-1", "--format=%s", s.Branch); err != nil || subject != "ship" {
		t.Fatalf("subject %q %v", subject, err)
	}
	if status, err := git(s.Worktree, "status", "--porcelain"); err != nil || status != "" {
		t.Fatalf("status %q %v", status, err)
	}
	if head, _ := git(w.repo, "rev-parse", "HEAD"); head != main {
		t.Fatal("the repo's own branch moved")
	}
	if n, err := countWhere("harness_step", "session_id = "+q(s.ID)+" AND action = 'commit' AND outcome = 'executed'"); err != nil || n != 1 {
		t.Fatalf("commit steps %d %v", n, err)
	}
	if checks, err := stepChecks(s.ID, "commit"); err != nil || len(checks) != 2 || checks[1] != lever(leverReversible) {
		t.Fatalf("checks: %+v %v", checks, err)
	}
	closed, err := w.broker.close(s)
	if err != nil || len(closed.Bypass) != 0 {
		t.Fatalf("close %+v %v", closed, err)
	}
}

// A clean worktree is nothing to commit and exits 0; a path, repo, or
// branch is a usage error.
func TestACleanCommitCreatesNoCommit(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	s := w.session()
	before, _ := git(s.Worktree, "rev-parse", "HEAD")
	out, code := w.inside(s, s.Worktree, w.broker.Self, "harness", "commit")
	if code != 0 || !strings.Contains(out, "nothing to commit") {
		t.Fatalf("commit %d: %s", code, out)
	}
	if after, _ := git(s.Worktree, "rev-parse", "HEAD"); after != before {
		t.Fatal("a clean commit made a commit")
	}
	if checks, err := stepChecks(s.ID, "commit"); err != nil || len(checks) != 2 || checks[1] != lever(leverReversible) {
		t.Fatalf("nothing to commit checks: %+v %v", checks, err)
	}
	for _, args := range [][]string{{"a.txt"}, {"-m"}, {"-m", "x", "main"}, {"--repo", w.repo}} {
		if out, code := w.inside(s, s.Worktree, append([]string{w.broker.Self, "harness", "commit"}, args...)...); code != 2 {
			t.Fatalf("commit %v %d: %s", args, code, out)
		}
	}
	assertRefused(t, s, "commit", "usage")
}

// Outside a Session there is no broker to commit.
func TestCommitOutsideASessionFails(t *testing.T) {
	t.Setenv("C3PO_BROKER", "")
	var out, errb bytes.Buffer
	if code := Run([]string{"commit", "-m", "ship"}, &out, &errb); code == 0 || !strings.Contains(errb.String(), "not inside a harness Session") {
		t.Fatalf("exit %d: %s %s", code, out.String(), errb.String())
	}
}

// A task Session commits its own branch in the other repo. The other
// repo's branch and the requester's repo do not change, and the requester
// still cannot merge the task Session.
func TestATaskSessionCommitsItsOwnBranch(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	w.broker.Config.Spawn = Limits{Depth: 2, FanOut: 8, Budget: 16}
	requester := w.session()
	other, _ := w.taskRepo()
	otherHead, _ := git(other, "rev-parse", "HEAD")
	repoHead, _ := git(w.repo, "rev-parse", "HEAD")
	target := filepath.Join(other, "f.txt")
	script := w.broker.Self + " ast patch f.txt --expect-hash " + fileHash(target) + " --old f2 --new F2 && " +
		w.broker.Self + " harness commit -m ship"
	var out, errb bytes.Buffer
	if code := w.broker.task(requester, taskReq("--repo", other, "claude", "--", "-c", script), &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s %s", code, out.String(), errb.String())
	}
	s := taskSessions(t, requester)[0]
	if subject, err := git(other, "log", "-1", "--format=%s", s.Branch); err != nil || subject != "ship" {
		t.Fatalf("subject %q %v", subject, err)
	}
	if head, _ := git(other, "rev-parse", "HEAD"); head != otherHead || readFile(t, target) != "f2\n" {
		t.Fatal("the other repo's branch changed")
	}
	if head, _ := git(w.repo, "rev-parse", "HEAD"); head != repoHead {
		t.Fatal("the requester's repo changed")
	}
	if status, _ := git(requester.Worktree, "status", "--porcelain"); status != "" {
		t.Fatalf("the requester's worktree changed: %s", status)
	}
	got, code := w.inside(requester, requester.Worktree, w.broker.Self, "harness", "merge", s.ID)
	if code != 1 || !strings.Contains(got, "is not a child of session "+requester.ID) {
		t.Fatalf("merge of the task session %d: %s", code, got)
	}
	assertRefused(t, requester, "merge", "merge")
}

// A pre-commit hook that fails does not stop c3po harness commit: the
// broker commits with hooks off. Nothing checked the commit's content and
// it sits on the Session's branch, so the Step's lever is reversible.
func TestACommitRunsNoHooks(t *testing.T) {
	w := newWorld(t)
	s := w.session()
	hook := filepath.Join(w.repo, ".git", "hooks", "pre-commit")
	writeFile(t, hook, "#!/bin/sh\nexit 1\n")
	if err := os.Chmod(hook, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(s.Worktree, "a.txt"), "ONE\n")
	var out, errb bytes.Buffer
	code, err := brokerwire.Call(s.Socket, brokerwire.Request{Op: "commit", Args: []string{"-m", "ship"}, Dir: s.Worktree}, &out, &errb)
	if err != nil || code != 0 {
		t.Fatalf("commit %d %v: %s %s", code, err, out.String(), errb.String())
	}
	if subject, err := git(w.repo, "log", "-1", "--format=%s", s.Branch); err != nil || subject != "ship" {
		t.Fatalf("subject %q %v", subject, err)
	}
	checks, err := stepChecks(s.ID, "commit")
	if err != nil || len(checks) != 2 || checks[1] != lever(leverReversible) {
		t.Fatalf("checks: %+v %v", checks, err)
	}
}
