package harness

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
	"github.com/ryangerardwilson/c3po/internal/sqlxdb"
)

// bareRemote clones repo bare and adds it to repo as the remote origin, so
// every worktree of repo sees it. It returns the bare repo.
func bareRemote(t *testing.T, repo string) string {
	t.Helper()
	bare := filepath.Join(t.TempDir(), "origin.git")
	if _, err := git(repo, "clone", "-q", "--bare", repo, bare); err != nil {
		t.Fatal(err)
	}
	if _, err := git(repo, "remote", "add", "origin", bare); err != nil {
		t.Fatal(err)
	}
	return bare
}

// commitIn writes name in dir and commits it there, outside any sandbox.
func commitIn(t *testing.T, dir, name, body string) string {
	t.Helper()
	writeFile(t, filepath.Join(dir, name), body)
	if _, err := git(dir, "add", "-A"); err != nil {
		t.Fatal(err)
	}
	if _, err := git(dir, "-c", "commit.gpgsign=false", "commit", "-q", "-m", name); err != nil {
		t.Fatal(err)
	}
	head, _ := git(dir, "rev-parse", "HEAD")
	return head
}

func (w *world) publish(s *Session, op string, args ...string) (string, string, int) {
	w.t.Helper()
	var out, errb bytes.Buffer
	code := w.broker.publish(s, brokerwire.Request{Op: op, Args: args}, &out, &errb)
	return out.String(), errb.String(), code
}

func stepCount(t *testing.T, s *Session, action, outcome string) int {
	t.Helper()
	n, err := countWhere("harness_step", "session_id = "+q(s.ID)+" AND action = "+q(action)+" AND outcome = "+q(outcome))
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// A Session pushes its own branch as a fast-forward, and a second push of
// the same HEAD is already there.
func TestAPushFastForwards(t *testing.T) {
	w := newWorld(t)
	bare := bareRemote(t, w.repo)
	s := w.session()
	head := commitIn(t, s.Worktree, "c.txt", "c\n")
	out, errs, code := w.publish(s, "push", "origin", "feature")
	if code != 0 || strings.TrimSpace(out) != "pushed "+head+" to origin feature" {
		t.Fatalf("push %d: %s %s", code, out, errs)
	}
	if got, _ := git(bare, "rev-parse", "refs/heads/feature"); got != head {
		t.Fatalf("remote feature %s, want %s", got, head)
	}
	head = commitIn(t, s.Worktree, "d.txt", "d\n")
	if out, errs, code := w.publish(s, "push", "origin", "feature"); code != 0 || !strings.Contains(out, "pushed "+head) {
		t.Fatalf("fast-forward %d: %s %s", code, out, errs)
	}
	if out, errs, code := w.publish(s, "push", "origin", "feature"); code != 0 || strings.TrimSpace(out) != "already on origin/feature" {
		t.Fatalf("again %d: %s %s", code, out, errs)
	}
	if n := stepCount(t, s, "push", "executed"); n != 3 {
		t.Fatalf("push steps %d", n)
	}
}

// From inside the sandbox, c3po harness push reaches the broker, which
// pushes with git outside it.
func TestAPushFromInsideASession(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	bare := bareRemote(t, w.repo)
	s := w.session()
	head := commitIn(t, s.Worktree, "c.txt", "c\n")
	if out, code := w.inside(s, s.Worktree, w.broker.Self, "harness", "push", "origin", "feature"); code != 0 || !strings.Contains(out, "pushed "+head) {
		t.Fatalf("push %d: %s", code, out)
	}
	if got, _ := git(bare, "rev-parse", "refs/heads/feature"); got != head {
		t.Fatalf("remote feature %s", got)
	}
}

// A remote branch HEAD does not contain is refused and nothing is forced.
func TestANonFastForwardPushIsRefused(t *testing.T) {
	w := newWorld(t)
	bare := bareRemote(t, w.repo)
	s := w.session()
	moved := commitIn(t, w.repo, "m.txt", "m\n")
	if _, err := git(w.repo, "push", "-q", "origin", "main"); err != nil {
		t.Fatal(err)
	}
	commitIn(t, s.Worktree, "c.txt", "c\n")
	if out, errs, code := w.publish(s, "push", "origin", "main"); code != 1 || !strings.Contains(errs, "not a fast-forward") {
		t.Fatalf("push %d: %s %s", code, out, errs)
	}
	if got, _ := git(bare, "rev-parse", "refs/heads/main"); got != moved {
		t.Fatal("the remote main moved")
	}
	assertRefused(t, s, "push", "git")
}

// A remote that is not git remote of the worktree, a URL, and a name that
// is not one plain token are usage errors, and nothing is pushed.
func TestAPushToAnUnknownRemoteIsRefused(t *testing.T) {
	w := newWorld(t)
	bare := bareRemote(t, w.repo)
	s := w.session()
	commitIn(t, s.Worktree, "c.txt", "c\n")
	for _, args := range [][]string{{"nope", "main"}, {bare, "main"}, {"https://example.invalid/r.git", "main"},
		{"origin", "+main"}, {"origin", "a:b"}, {"origin", "a..b"}, {"origin", "-f"}, {"origin", "a*"}, {"origin", "a b"},
		{"origin"}, {"origin", "main", "extra"}, {"--force", "origin", "main"}, {"origin", ""}} {
		if out, errs, code := w.publish(s, "push", args...); code != 2 {
			t.Fatalf("push %q %d: %s %s", args, code, out, errs)
		}
	}
	assertRefused(t, s, "push", "usage")
	if refs, _ := git(bare, "for-each-ref", "--format=%(refname)"); refs != "refs/heads/main" {
		t.Fatalf("remote refs %s", refs)
	}
}

// A Session rebases its branch onto a local branch with hooks off; a
// second rebase has nothing to replay.
func TestARebaseOntoALocalBranch(t *testing.T) {
	w := newWorld(t)
	s := w.session()
	if _, err := git(w.repo, "branch", "up"); err != nil {
		t.Fatal(err)
	}
	if _, err := git(w.repo, "checkout", "-q", "up"); err != nil {
		t.Fatal(err)
	}
	up := commitIn(t, w.repo, "u.txt", "u\n")
	writeFile(t, filepath.Join(w.repo, ".git", "hooks", "pre-rebase"), "#!/bin/sh\nexit 1\n")
	if err := os.Chmod(filepath.Join(w.repo, ".git", "hooks", "pre-rebase"), 0o755); err != nil {
		t.Fatal(err)
	}
	old := commitIn(t, s.Worktree, "c.txt", "c\n")
	out, errs, code := w.publish(s, "rebase", "up")
	head, _ := git(s.Worktree, "rev-parse", "HEAD")
	if code != 0 || strings.TrimSpace(out) != "rebased "+old+".."+head+" onto up" {
		t.Fatalf("rebase %d: %s %s", code, out, errs)
	}
	if _, err := git(s.Worktree, "merge-base", "--is-ancestor", up, "HEAD"); err != nil {
		t.Fatal("HEAD is not on up")
	}
	if out, errs, code := w.publish(s, "rebase", "up"); code != 0 || strings.TrimSpace(out) != "already on up" {
		t.Fatalf("again %d: %s %s", code, out, errs)
	}
	if out, errs, code := w.publish(s, "rebase", "nothere"); code != 2 {
		t.Fatalf("unknown upstream %d: %s %s", code, out, errs)
	}
	if n := stepCount(t, s, "rebase", "executed"); n != 2 {
		t.Fatalf("rebase steps %d", n)
	}
}

// A rebase already in progress is refused and left as it is.
func TestARebaseInProgressIsRefused(t *testing.T) {
	w := newWorld(t)
	s := w.session()
	if _, err := git(w.repo, "branch", "up"); err != nil {
		t.Fatal(err)
	}
	commitIn(t, s.Worktree, "c.txt", "c\n")
	dir, err := git(s.Worktree, "rev-parse", "--path-format=absolute", "--git-path", "rebase-merge")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "head-name"), "refs/heads/"+s.Branch+"\n")
	if out, errs, code := w.publish(s, "rebase", "up"); code != 1 || !strings.Contains(errs, "already in progress") {
		t.Fatalf("rebase %d: %s %s", code, out, errs)
	}
	if _, err := os.Stat(filepath.Join(dir, "head-name")); err != nil {
		t.Fatal("the rebase in progress was aborted")
	}
	assertRefused(t, s, "rebase", "git")
}

// A fetch updates only refs/remotes/<remote>/<branch>.
func TestAFetchUpdatesOneRemoteBranch(t *testing.T) {
	w := newWorld(t)
	bare := bareRemote(t, w.repo)
	s := w.session()
	for _, b := range []string{"one", "two"} {
		if _, err := git(bare, "branch", b, "main"); err != nil {
			t.Fatal(err)
		}
	}
	out, errs, code := w.publish(s, "fetch", "origin", "one")
	if code != 0 || strings.TrimSpace(out) != "fetched origin/one" {
		t.Fatalf("fetch %d: %s %s", code, out, errs)
	}
	refs, _ := git(w.repo, "for-each-ref", "--format=%(refname)", "refs/remotes", "refs/tags")
	if refs != "refs/remotes/origin/one" {
		t.Fatalf("refs after fetch: %q", refs)
	}
	if head, _ := git(s.Worktree, "symbolic-ref", "HEAD"); head != "refs/heads/"+s.Branch {
		t.Fatalf("HEAD %s", head)
	}
}

// A requester pushes an ended writable task it asked for with --session.
// The push is a Step on the task Session and on the requester.
func TestAPushOfAnEndedTaskTheCallerRequested(t *testing.T) {
	w := newWorld(t)
	requester := w.session()
	other, _ := w.taskRepo()
	bare := bareRemote(t, other)
	p, _ := w.broker.Config.Profile("claude", w.home)
	task, why, err := w.broker.openTask(requester, p, other, taskRequest{agent: "claude"})
	if why != "" || err != nil {
		t.Fatalf("task %s %v", why, err)
	}
	head := commitIn(t, task.Worktree, "t.txt", "t\n")
	if err := endSession(task); err != nil {
		t.Fatal(err)
	}
	out, errs, code := w.publish(requester, "push", "--session", task.ID, "origin", "task")
	if code != 0 || !strings.Contains(out, "pushed "+head) {
		t.Fatalf("push %d: %s %s", code, out, errs)
	}
	if got, _ := git(bare, "rev-parse", "refs/heads/task"); got != head {
		t.Fatalf("remote task %s", got)
	}
	if stepCount(t, task, "push", "executed") != 1 || stepCount(t, requester, "push", "executed") != 1 {
		t.Fatal("the push is not a Step on both Sessions")
	}
	if n, _ := countWhere("harness_step", "session_id = "+q(requester.ID)+" AND action = 'push' AND detail LIKE "+q("%"+task.ID+"%")); n != 1 {
		t.Fatal("the requester's Step does not name the task Session")
	}
}

// --session of a Session that is neither the caller nor a task it asked
// for is refused, and so is a read-only task and a read-only caller.
func TestAPushOfAnotherSessionIsRefused(t *testing.T) {
	w := newWorld(t)
	bareRemote(t, w.repo)
	caller, stranger := w.session(), w.session()
	commitIn(t, stranger.Worktree, "s.txt", "s\n")
	if out, errs, code := w.publish(caller, "push", "--session", stranger.ID, "origin", "x"); code != 1 || !strings.Contains(errs, "nor a task it requested") {
		t.Fatalf("push %d: %s %s", code, out, errs)
	}
	assertRefused(t, caller, "push", "publish")
	if out, errs, code := w.publish(caller, "fetch", "--session", "nosuch", "origin", "main"); code != 1 {
		t.Fatalf("unknown session %d: %s %s", code, out, errs)
	}
	other, _ := w.taskRepo()
	bareRemote(t, other)
	p, _ := w.broker.Config.Profile("claude", w.home)
	ro, why, err := w.broker.openTask(caller, p, other, taskRequest{agent: "claude", readOnly: true})
	if why != "" || err != nil {
		t.Fatalf("task %s %v", why, err)
	}
	if out, errs, code := w.publish(caller, "push", "--session", ro.ID, "origin", "x"); code != 1 || !strings.Contains(errs, "read-only task") {
		t.Fatalf("read-only task %d: %s %s", code, out, errs)
	}
	if out, errs, code := w.publish(ro, "push", "origin", "x"); code != 1 || !strings.Contains(errs, "is read-only") {
		t.Fatalf("read-only caller %d: %s %s", code, out, errs)
	}
	assertRefused(t, ro, "push", "publish")
}

// Outside a Session --session is required; with it, c3po runs the push
// itself.
func TestPublishOutsideASession(t *testing.T) {
	w := newWorld(t)
	bare := bareRemote(t, w.repo)
	s := w.session()
	head := commitIn(t, s.Worktree, "c.txt", "c\n")
	var out, errb bytes.Buffer
	if code := Run([]string{"push", "origin", "feature"}, &out, &errb); code != 2 || !strings.Contains(errb.String(), "--session <id> is required") {
		t.Fatalf("exit %d: %s %s", code, out.String(), errb.String())
	}
	out.Reset()
	errb.Reset()
	if code := Run([]string{"push", "--session", s.ID, "origin", "feature"}, &out, &errb); code != 0 || !strings.Contains(out.String(), "pushed "+head) {
		t.Fatalf("exit %d: %s %s", code, out.String(), errb.String())
	}
	if got, _ := git(bare, "rev-parse", "refs/heads/feature"); got != head {
		t.Fatalf("remote feature %s", got)
	}
}

// git ignores a GIT_DIR, GIT_WORK_TREE, or GIT_INDEX_FILE left in the
// environment, as a hook leaves them.
func TestGitIgnoresARetargetingEnvironment(t *testing.T) {
	repo := newRepo(t, map[string]string{"a.txt": "a\n"})
	elsewhere := newRepo(t, map[string]string{"b.txt": "b\n"})
	t.Setenv("GIT_DIR", filepath.Join(elsewhere, ".git"))
	t.Setenv("GIT_WORK_TREE", elsewhere)
	t.Setenv("GIT_INDEX_FILE", filepath.Join(elsewhere, ".git", "index"))
	if files, err := git(repo, "ls-files"); err != nil || files != "a.txt" {
		t.Fatalf("ls-files %q %v", files, err)
	}
}

// Fan-out and the budget count only children and tasks that have not
// ended: an ended task takes neither, and a second live task takes both.
func TestFanOutIgnoresAnEndedTask(t *testing.T) {
	w := newWorld(t)
	w.broker.Config.Spawn = Limits{Depth: 2, FanOut: 1, Budget: 3}
	s := w.session()
	if err := insertTask("ended", w.repo, s.ID, ""); err != nil {
		t.Fatal(err)
	}
	if err := sqlxdb.Exec("UPDATE harness_task SET ended_at = 1, status = 'ended' WHERE id = 'ended'"); err != nil {
		t.Fatal(err)
	}
	if why := w.broker.overLimit(s); why != "" {
		t.Fatalf("an ended task took fan-out: %s", why)
	}
	if err := insertTask("live", w.repo, s.ID, ""); err != nil {
		t.Fatal(err)
	}
	if why := w.broker.overLimit(s); !strings.Contains(why, "fan-out") {
		t.Fatalf("a live task took no fan-out: %q", why)
	}
	w.broker.Config.Spawn = Limits{Depth: 2, FanOut: 5, Budget: 2}
	if why := w.broker.overLimit(s); why != "" {
		t.Fatalf("the ended task took budget: %s", why)
	}
	if err := insertTask("live2", w.repo, s.ID, ""); err != nil {
		t.Fatal(err)
	}
	if why := w.broker.overLimit(s); !strings.Contains(why, "budget") {
		t.Fatalf("a second live task took no budget: %q", why)
	}
}
