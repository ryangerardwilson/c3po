package harness

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

// fDiff changes f.txt and adds new.txt in a task's repo.
const fDiff = `diff --git a/f.txt b/f.txt
--- a/f.txt
+++ b/f.txt
@@ -1 +1 @@
-f2
+F
diff --git a/new.txt b/new.txt
new file mode 100644
--- /dev/null
+++ b/new.txt
@@ -0,0 +1 @@
+new
`

// applyWorld is a requester and a writable task it asked for on another
// repo whose agent is gone: the task Session ended with its worktree clean
// and its Lease released, and fDiff left in its scratch.
type applyWorld struct {
	*world
	requester, task *Session
	repo, diff      string
	head            string
}

func newApplyWorld(t *testing.T) applyWorld {
	t.Helper()
	w := newWorld(t)
	requester := w.session()
	other, _ := w.taskRepo()
	task := w.openTask(requester, other, false)
	if err := endSession(task); err != nil {
		t.Fatal(err)
	}
	diff := filepath.Join(task.Scratch, "apply.diff")
	writeFile(t, diff, fDiff)
	head, _ := git(task.Worktree, "rev-parse", "HEAD")
	return applyWorld{world: w, requester: requester, task: task, repo: other, diff: diff, head: head}
}

func (w *world) openTask(requester *Session, repo string, readOnly bool) *Session {
	w.t.Helper()
	p, _ := w.broker.Config.Profile("claude", w.home)
	task, why, err := w.broker.openTask(requester, p, resolvedRoot(repo), taskRequest{agent: "claude", readOnly: readOnly})
	if why != "" || err != nil {
		w.t.Fatalf("task %s %v", why, err)
	}
	return task
}

func (a applyWorld) apply(caller *Session, args ...string) (string, string, int) {
	var out, errb bytes.Buffer
	req := brokerwire.Request{Op: taskApplyOp, Args: args, Dir: caller.Worktree}
	code := a.broker.handler(caller)(req, &out, &errb)
	return out.String(), errb.String(), code
}

// untouched fails unless the task's worktree is as it was cut: clean, at
// its first commit.
func (a applyWorld) untouched(t *testing.T) {
	t.Helper()
	if status, _ := git(a.task.Worktree, "status", "--porcelain"); status != "" {
		t.Fatalf("the task's worktree changed: %s", status)
	}
	if head, _ := git(a.task.Worktree, "rev-parse", "HEAD"); head != a.head {
		t.Fatalf("the task's HEAD moved to %s", head)
	}
}

func (a applyWorld) writer() string {
	holder, err := leaseHolder("job", writerLease(resolvedRoot(a.repo)))
	if err != nil {
		a.t.Fatal(err)
	}
	return holder
}

// The requester applies the diff its task left: the task's worktree gets
// the change and nothing else moves. The requester's worktree, the task's
// branch, and the repo's checkout stay; nothing is committed; the writer
// Lease is free again; and the apply is an edit Step on both Sessions with
// a reversible lever.
func TestARequesterAppliesATasksDiff(t *testing.T) {
	a := newApplyWorld(t)
	out, errb, code := a.apply(a.requester, "--session", a.task.ID, a.diff)
	if code != 0 || !strings.Contains(out, "applied "+a.diff+" in "+a.task.Worktree) || !strings.Contains(out, "nothing was committed") {
		t.Fatalf("apply %d: %s %s", code, out, errb)
	}
	if readFile(t, filepath.Join(a.task.Worktree, "f.txt")) != "F\n" || readFile(t, filepath.Join(a.task.Worktree, "new.txt")) != "new\n" {
		t.Fatal("the diff did not land in the task's worktree")
	}
	if status, _ := git(a.task.Worktree, "status", "--porcelain"); status != "M f.txt\n?? new.txt" {
		t.Fatalf("task status %q", status)
	}
	if head, _ := git(a.task.Worktree, "rev-parse", "HEAD"); head != a.head {
		t.Fatal("the apply committed")
	}
	if tip, _ := git(a.repo, "rev-parse", a.task.Branch); tip != a.head {
		t.Fatal("the task's branch moved")
	}
	for _, dir := range []string{a.requester.Worktree, a.repo} {
		if status, _ := git(dir, "status", "--porcelain"); status != "" {
			t.Fatalf("%s changed: %s", dir, status)
		}
	}
	if holder := a.writer(); holder != "" {
		t.Fatalf("session %s still holds the writer Lease", holder)
	}
	assertAppliedSteps(t, a)
}

func assertAppliedSteps(t *testing.T, a applyWorld) {
	t.Helper()
	for _, s := range []*Session{a.task, a.requester} {
		if stepCount(t, s, "edit", "executed") != 1 {
			t.Fatalf("the apply is not a Step on %s", s.ID)
		}
		checks, err := stepChecks(s.ID, "edit")
		if err != nil || len(checks) != 4 || checks[0].Name != "worktree" || checks[2].Name != "writer" || checks[3] != lever(leverReversible) {
			t.Fatalf("checks on %s: %+v %v", s.ID, checks, err)
		}
	}
	if bypass, err := reconcile(a.task); err != nil || len(bypass) != 0 {
		t.Fatalf("the applied files are a bypass of the task: %v %v", bypass, err)
	}
}

// Only the requester applies a task's diff. A stranger, the task itself,
// and a request of the wrong shape are refused, and nothing changes.
func TestAnApplyIsRefusedOutsideItsShape(t *testing.T) {
	a := newApplyWorld(t)
	stranger := a.session()
	for _, c := range []struct {
		caller *Session
		args   []string
		code   int
		why    string
	}{
		{stranger, []string{"--session", a.task.ID, a.diff}, 1, "nor a task it requested"},
		{a.task, []string{"--session", a.task.ID, a.diff}, 1, "did not request session " + a.task.ID},
		{a.requester, []string{"--session", a.task.ID}, 2, taskApplyUsage},
		{a.requester, []string{a.task.ID, a.diff}, 2, taskApplyUsage},
		{a.requester, []string{"--session", a.task.ID, a.diff, "--dry-run"}, 2, taskApplyUsage},
	} {
		out, errb, code := a.apply(c.caller, c.args...)
		if code != c.code || !strings.Contains(errb, c.why) || !strings.Contains(errb, "c3po: apply refused") {
			t.Fatalf("apply %v by %s %d: %s %s", c.args, c.caller.ID, code, out, errb)
		}
	}
	a.untouched(t)
	assertRefused(t, stranger, "edit", "apply")
	assertRefused(t, a.task, "edit", "apply")
}

// A diff the broker applies is a regular file in the task's scratch or the
// requester's scratch: a path in neither, a symlink, and a directory are
// refused, and nothing changes.
func TestADiffOutsideTheTaskScratchIsRefused(t *testing.T) {
	a := newApplyWorld(t)
	own := filepath.Join(a.requester.Scratch, "apply.diff")
	writeFile(t, own, fDiff)
	outside := filepath.Join(t.TempDir(), "apply.diff")
	writeFile(t, outside, fDiff)
	link := filepath.Join(a.task.Scratch, "link.diff")
	if err := os.Symlink(own, link); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(a.task.Scratch, "dir.diff")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, diff := range []string{outside, link, dir, "apply.diff"} {
		out, errb, code := a.apply(a.requester, "--session", a.task.ID, diff)
		if code != 1 || !strings.Contains(errb, "scratch") {
			t.Fatalf("apply of %s %d: %s %s", diff, code, out, errb)
		}
		a.untouched(t)
		assertRefused(t, a.requester, "edit", "scratch")
	}
	if a.writer() != "" {
		t.Fatal("a refused apply left the writer Lease held")
	}
}

// The requester can repair a finished task from a diff in its own scratch,
// which it can write when the task's scratch is gone or unwritable.
func TestARequesterAppliesADiffFromItsOwnScratch(t *testing.T) {
	a := newApplyWorld(t)
	own := filepath.Join(a.requester.Scratch, "apply.diff")
	writeFile(t, own, fDiff)
	out, errb, code := a.apply(a.requester, "--session", a.task.ID, own)
	if code != 0 || !strings.Contains(out, "applied "+own+" in "+a.task.Worktree) {
		t.Fatalf("apply %d: %s %s", code, out, errb)
	}
	if readFile(t, filepath.Join(a.task.Worktree, "f.txt")) != "F\n" {
		t.Fatal("the requester's diff did not land in the task's worktree")
	}
}

// A diff that names a path outside the task's worktree, or its .git, is
// refused whole: neither the outside file nor the worktree changes, and
// the writer Lease taken for the apply is released.
func TestADiffNamingAPathOutsideTheWorktreeIsRefused(t *testing.T) {
	a := newApplyWorld(t)
	outside := filepath.Join(filepath.Dir(a.task.Worktree), "outside.txt")
	writeFile(t, outside, "o\n")
	pointer := readFile(t, filepath.Join(a.task.Worktree, ".git"))
	for _, c := range []struct{ name, guard string }{{"../outside.txt", "worktree"}, {".git", "git_pointer"}} {
		diff := filepath.Join(a.task.Scratch, "escape.diff")
		writeFile(t, diff, fDiff+"diff --git a/"+c.name+" b/"+c.name+"\n--- a/"+c.name+"\n+++ b/"+c.name+"\n@@ -1 +1 @@\n-"+
			headLine(t, filepath.Join(a.task.Worktree, c.name))+"\n+x\n")
		out, errb, code := a.apply(a.requester, "--session", a.task.ID, diff)
		if code == 0 {
			t.Fatalf("apply naming %s: %s %s", c.name, out, errb)
		}
		assertRefused(t, a.task, "edit", c.guard)
		assertRefused(t, a.requester, "edit", c.guard)
		a.untouched(t)
	}
	if readFile(t, outside) != "o\n" || readFile(t, filepath.Join(a.task.Worktree, ".git")) != pointer {
		t.Fatal("a refused apply wrote outside the worktree")
	}
	if a.writer() != "" {
		t.Fatal("a refused apply left the writer Lease held")
	}
}

// headLine is the first line of the file at path.
func headLine(t *testing.T, path string) string {
	t.Helper()
	line, _, _ := strings.Cut(readFile(t, path), "\n")
	return line
}

// The task still holds the writer Lease, but its broker is gone. The apply
// releases that lease, writes the worktree, and leaves the lease free.
func TestADeadTaskBrokerReleasesTheWriterLease(t *testing.T) {
	w := newWorld(t)
	requester := w.session()
	other, _ := w.taskRepo()
	task := w.openTask(requester, other, false)
	diff := filepath.Join(task.Scratch, "apply.diff")
	writeFile(t, diff, fDiff)
	head, _ := git(task.Worktree, "rev-parse", "HEAD")
	a := applyWorld{world: w, requester: requester, task: task, repo: other, diff: diff, head: head}
	if holder := a.writer(); holder != task.ID {
		t.Fatalf("the task does not hold the lease: %q", holder)
	}
	out, errb, code := a.apply(requester, "--session", task.ID, diff)
	if code != 0 || !strings.Contains(errb, "its broker is gone") {
		t.Fatalf("apply %d: %s %s", code, out, errb)
	}
	if readFile(t, filepath.Join(task.Worktree, "new.txt")) != "new\n" {
		t.Fatal("the diff did not land")
	}
	if holder := a.writer(); holder != "" {
		t.Fatalf("session %s still holds the writer Lease", holder)
	}
}

// While a Session holds the repo's writer Lease, the apply is refused by
// that Session's name, nothing changes, and the Lease stays with it.
func TestAHeldWriterLeaseRefusesTheApply(t *testing.T) {
	a := newApplyWorld(t)
	second := a.openTask(a.requester, a.repo, false)
	out, errb, code := a.apply(a.requester, "--session", a.task.ID, a.diff)
	if code != 1 || !strings.Contains(errb, "session "+second.ID+" holds job "+writerLease(resolvedRoot(a.repo))) {
		t.Fatalf("apply %d: %s %s", code, out, errb)
	}
	a.untouched(t)
	assertRefused(t, a.requester, "edit", "writer")
	if holder := a.writer(); holder != second.ID {
		t.Fatalf("the writer Lease is held by %q", holder)
	}
}

// A read-only task never held the writer Lease; its diff is refused.
func TestAReadOnlyTaskRefusesTheApply(t *testing.T) {
	a := newApplyWorld(t)
	ro := a.openTask(a.requester, a.repo, true)
	diff := filepath.Join(ro.Scratch, "apply.diff")
	writeFile(t, diff, fDiff)
	out, errb, code := a.apply(a.requester, "--session", ro.ID, diff)
	if code != 1 || !strings.Contains(errb, "read-only task") {
		t.Fatalf("apply %d: %s %s", code, out, errb)
	}
	if readFile(t, filepath.Join(ro.Worktree, "f.txt")) != "f2\n" {
		t.Fatal("the read-only task's worktree changed")
	}
	assertRefused(t, ro, "edit", "apply")
}

// A refused write into the worktree of a task this Session requested names
// c3po harness apply for it; a write into another repo still names a task.
func TestARefusedWriteIntoARequestedTaskNamesTheApply(t *testing.T) {
	a := newApplyWorld(t)
	stranger := newRepo(t, map[string]string{"s.txt": "s\n"})
	for _, c := range []struct{ file, want string }{
		{filepath.Join(a.task.Worktree, "f.txt"), "run `c3po harness apply --session " + a.task.ID + " <diff>`"},
		{filepath.Join(stranger, "s.txt"), "run `c3po harness task --repo "},
	} {
		req := brokerwire.Request{Op: "patch", Dir: a.requester.Worktree,
			Args: []string{"patch", c.file, "--expect-hash", fileHash(c.file), "--old", "s", "--new", "S"}}
		var out, errb bytes.Buffer
		if code := a.broker.handler(a.requester)(req, &out, &errb); code != 1 || !strings.Contains(errb.String(), c.want) {
			t.Fatalf("patch of %s %d: %s %s", c.file, code, out.String(), errb.String())
		}
	}
	a.untouched(t)
}

// Inside the requester's sandbox the worktree of its task stays read-only,
// and c3po harness apply through the broker is the way.
func TestTheSandboxStillCannotWriteTheTaskWorktree(t *testing.T) {
	needLandlock(t)
	a := newApplyWorld(t)
	f := filepath.Join(a.task.Worktree, "f.txt")
	if out, code := a.inside(a.requester, a.requester.Worktree, "/bin/sh", "-c", "echo x > "+f); code == 0 {
		t.Fatalf("the sandbox wrote the task's worktree: %s", out)
	}
	a.untouched(t)
	if out, code := a.inside(a.requester, a.requester.Worktree, a.broker.Self, "harness", "apply", "--session", a.task.ID, a.diff); code != 0 || !strings.Contains(out, "applied") {
		t.Fatalf("apply through the broker %d: %s", code, out)
	}
	if readFile(t, f) != "F\n" {
		t.Fatal("the apply did not land")
	}
	if n, _ := countWhere("harness_lease", "session_id = "+q(a.requester.ID)+" AND released_at IS NULL"); n != 0 {
		t.Fatal("the requester kept the writer Lease")
	}
}
