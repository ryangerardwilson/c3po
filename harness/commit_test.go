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

// Outside a Session --session is required.
func TestCommitOutsideASessionNeedsASession(t *testing.T) {
	t.Setenv("C3PO_BROKER", "")
	var out, errb bytes.Buffer
	if code := Run([]string{"commit", "-m", "ship"}, &out, &errb); code != 2 || !strings.Contains(errb.String(), "--session <id> is required") {
		t.Fatalf("exit %d: %s %s", code, out.String(), errb.String())
	}
}

// A requester commits an ended writable task it asked for with --session.
// The commit lands on the task's branch and is a Step on the task Session
// and on the requester. An ended task someone else requested is refused
// and keeps its change.
func TestACommitOfAnEndedTaskTheCallerRequested(t *testing.T) {
	w := newWorld(t)
	requester, stranger := w.session(), w.session()
	other, _ := w.taskRepo()
	otherHead, _ := git(other, "rev-parse", "HEAD")
	p, _ := w.broker.Config.Profile("claude", w.home)
	task, why, err := w.broker.openTask(requester, p, other, taskRequest{agent: "claude"})
	if why != "" || err != nil {
		t.Fatalf("task %s %v", why, err)
	}
	writeFile(t, filepath.Join(task.Worktree, "t.txt"), "t\n")
	if err := endSession(task); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	code := w.broker.commit(requester, brokerwire.Request{Op: "commit", Args: []string{"--session", task.ID, "-m", "ship"}}, &out, &errb)
	if code != 0 || !strings.Contains(out.String(), "on branch "+task.Branch) {
		t.Fatalf("commit %d: %s %s", code, out.String(), errb.String())
	}
	if subject, err := git(other, "log", "-1", "--format=%s", task.Branch); err != nil || subject != "ship" {
		t.Fatalf("subject %q %v", subject, err)
	}
	if head, _ := git(other, "rev-parse", "HEAD"); head != otherHead {
		t.Fatal("the other repo's branch moved")
	}
	if status, _ := git(requester.Worktree, "status", "--porcelain"); status != "" {
		t.Fatalf("the requester's worktree changed: %s", status)
	}
	if stepCount(t, task, "commit", "executed") != 1 || stepCount(t, requester, "commit", "executed") != 1 {
		t.Fatal("the commit is not a Step on both Sessions")
	}
	if checks, err := stepChecks(task.ID, "commit"); err != nil || len(checks) != 2 || checks[1] != lever(leverReversible) {
		t.Fatalf("checks: %+v %v", checks, err)
	}

	theirs, _ := w.taskRepo()
	foreign, why, err := w.broker.openTask(stranger, p, theirs, taskRequest{agent: "claude"})
	if why != "" || err != nil {
		t.Fatalf("task %s %v", why, err)
	}
	writeFile(t, filepath.Join(foreign.Worktree, "s.txt"), "s\n")
	if err := endSession(foreign); err != nil {
		t.Fatal(err)
	}
	before, _ := git(foreign.Worktree, "rev-parse", "HEAD")
	out.Reset()
	errb.Reset()
	code = w.broker.commit(requester, brokerwire.Request{Op: "commit", Args: []string{"--session", foreign.ID}}, &out, &errb)
	if code != 1 || !strings.Contains(errb.String(), "nor a task it requested") {
		t.Fatalf("commit of another's task %d: %s %s", code, out.String(), errb.String())
	}
	if after, _ := git(foreign.Worktree, "rev-parse", "HEAD"); after != before {
		t.Fatal("a refused commit made a commit")
	}
	if status, _ := git(foreign.Worktree, "status", "--porcelain"); status == "" {
		t.Fatal("a refused commit staged or dropped the change")
	}
	assertRefused(t, requester, "commit", "commit")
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

// The broker checks the version before it stages. A repo with no version
// file commits as before. A repo with internal/version/version.go refuses a
// commit that changes files and leaves the constant where HEAD has it, and
// commits once the bump is part of the same commit.
func TestACommitNeedsTheVersionToMove(t *testing.T) {
	w := newWorld(t)
	s := w.session()
	writeFile(t, filepath.Join(s.Worktree, "a.txt"), "ONE\n")
	if code, out := brokerCommit(t, s); code != 0 {
		t.Fatalf("no version file %d: %s", code, out)
	}

	w = newWorld(t)
	writeFile(t, filepath.Join(w.repo, "internal", "version", "version.go"), "package version\n\nvar Version = \"0.1.0\"\n")
	for _, args := range [][]string{{"add", "-A"}, {"-c", "commit.gpgsign=false", "commit", "-q", "-m", "version"}} {
		if _, err := git(w.repo, args...); err != nil {
			t.Fatal(err)
		}
	}
	s = w.session()
	before, _ := git(s.Worktree, "rev-parse", "HEAD")
	writeFile(t, filepath.Join(s.Worktree, "a.txt"), "ONE\n")
	if code, out := brokerCommit(t, s); code != 1 || !strings.Contains(out, "c3po version bump") {
		t.Fatalf("no bump %d: %s", code, out)
	}
	if after, _ := git(s.Worktree, "rev-parse", "HEAD"); after != before {
		t.Fatal("a refused commit made a commit")
	}
	if staged, _ := git(s.Worktree, "diff", "--cached", "--name-only"); staged != "" {
		t.Fatalf("a refused commit staged %s", staged)
	}
	assertRefused(t, s, "commit", "version")
	writeFile(t, filepath.Join(s.Worktree, "internal", "version", "version.go"), "package version\n\nvar Version = \"0.1.1\"\n")
	if code, out := brokerCommit(t, s); code != 0 {
		t.Fatalf("bumped %d: %s", code, out)
	}
}

func brokerCommit(t *testing.T, s *Session) (int, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code, err := brokerwire.Call(s.Socket, brokerwire.Request{Op: "commit", Args: []string{"-m", "ship"}, Dir: s.Worktree}, &out, &errb)
	if err != nil {
		t.Fatal(err)
	}
	return code, out.String() + errb.String()
}
