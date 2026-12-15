package harness

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

func taskReq(args ...string) brokerwire.Request {
	return brokerwire.Request{Op: "task", Args: args}
}

// taskRepo is another repo with two commits, listed under [[task]] for
// claude. It returns the repo and its first commit.
func (w *world) taskRepo() (string, string) {
	w.t.Helper()
	repo := newRepo(w.t, map[string]string{"f.txt": "f\n", "sub/x.txt": "x\n"})
	first, err := git(repo, "rev-parse", "HEAD")
	if err != nil {
		w.t.Fatal(err)
	}
	writeFile(w.t, filepath.Join(repo, "f.txt"), "f2\n")
	if _, err := git(repo, "-c", "commit.gpgsign=false", "commit", "-q", "-am", "two"); err != nil {
		w.t.Fatal(err)
	}
	w.broker.Config.Tasks = append(w.broker.Config.Tasks, taskConfig{Repo: repo, Agents: []string{"claude"}})
	return repo, first
}

type taskRow struct {
	ID          string `json:"id"`
	Task        string `json:"task_id"`
	Parent      string `json:"parent_id"`
	Repo        string `json:"repo"`
	Worktree    string `json:"worktree"`
	Branch      string `json:"branch"`
	Base        string `json:"base"`
	RequestedBy string `json:"requested_by"`
	Ended       int64  `json:"ended_at"`
}

// taskSessions are the Sessions requester asked for with c3po harness task.
func taskSessions(t *testing.T, requester *Session) []taskRow {
	t.Helper()
	var rows []taskRow
	err := sqlxQuery("SELECT s.id, s.task_id, COALESCE(s.parent_id, '') AS parent_id, s.repo, s.worktree, s.branch, s.base, "+
		"t.requested_by, COALESCE(s.ended_at, 0) AS ended_at FROM harness_session s JOIN harness_task t ON t.id = s.task_id "+
		"WHERE t.requested_by = "+q(requester.ID)+" ORDER BY s.started_at, s.id", &rows)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// waitFor polls cond for up to ten seconds.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

// gated is an agent script that runs script, then waits until gate exists.
func gated(script, gate string) string {
	return script + "; while [ ! -e " + gate + " ]; do sleep 0.05; done"
}

// With no limits set, a task is refused like a spawn.
func TestATaskWithoutLimitsIsRefused(t *testing.T) {
	w := newWorld(t)
	requester := w.session()
	other, _ := w.taskRepo()
	var out, errb bytes.Buffer
	if code := w.broker.task(requester, taskReq("--repo", other, "claude", "--", "-c", "true"), &out, &errb); code != 1 {
		t.Fatalf("exit %d %s", code, errb.String())
	}
	if !strings.Contains(errb.String(), "spawn limits are not set") {
		t.Fatalf("message %s", errb.String())
	}
	assertRefused(t, requester, "spawn", "spawn_limit")
	if rows := taskSessions(t, requester); len(rows) != 0 {
		t.Fatalf("task sessions %+v", rows)
	}
}

// A task counts toward budget alongside spawns, and toward fan-out, only
// while it is open, and a task Session at the depth limit cannot ask for
// another. Once every child and task has ended, a budget of 1 still lets
// a task and a spawn through.
func TestATaskPastTheLimitIsRefused(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	w.broker.Config.Spawn = Limits{Depth: 1, FanOut: 2, Budget: 5}
	requester := w.session()
	other, _ := w.taskRepo()
	var out, errb bytes.Buffer
	if code := w.broker.spawn(requester, spawnReq("claude", "--", "-c", "true"), &out, &errb); code != 0 {
		t.Fatalf("child %d %s", code, errb.String())
	}
	nested := w.broker.Self + " harness task --repo " + other + " --read-only claude -- -c true; echo nested=$?"
	errb.Reset()
	if code := w.broker.task(requester, taskReq("--repo", other, "--read-only", "claude", "--", "-c", nested), &out, &errb); code != 0 {
		t.Fatalf("task %d %s %s", code, out.String(), errb.String())
	}
	if !strings.Contains(out.String(), "nested=1") || !strings.Contains(errb.String(), "depth 2, past the limit 1") {
		t.Fatalf("a task at the depth limit asked for another: %s %s", out.String(), errb.String())
	}
	assertRefused(t, &Session{ID: taskSessions(t, requester)[0].ID}, "spawn", "spawn_limit")
	errb.Reset()
	if code := w.broker.task(requester, taskReq("--repo", other, "--read-only", "claude", "--", "-c", "true"), &out, &errb); code != 0 {
		t.Fatalf("a third task after two ended %d %s", code, errb.String())
	}
	w.broker.Config.Spawn = Limits{Depth: 1, FanOut: 5, Budget: 1}
	errb.Reset()
	if code := w.broker.task(requester, taskReq("--repo", other, "--read-only", "claude", "--", "-c", "true"), &out, &errb); code != 0 {
		t.Fatalf("ended tasks took budget %d %s", code, errb.String())
	}
	errb.Reset()
	if code := w.broker.spawn(requester, spawnReq("claude", "--", "-c", "true"), &out, &errb); code != 0 {
		t.Fatalf("ended children took budget %d %s", code, errb.String())
	}
	if rows := taskSessions(t, requester); len(rows) != 3 {
		t.Fatalf("task sessions %+v", rows)
	}
}

// A repo missing from [[task]] is refused with task_scope, and no
// Session or worktree is made.
func TestATaskOnAnUnlistedRepoIsRefused(t *testing.T) {
	w := newWorld(t)
	w.broker.Config.Spawn = Limits{Depth: 2, FanOut: 8, Budget: 16}
	requester := w.session()
	other := newRepo(t, map[string]string{"f.txt": "f\n"})
	unlisted := newRepo(t, map[string]string{"g.txt": "g\n"})
	w.broker.Config.Tasks = []taskConfig{{Repo: other, Agents: []string{"codex"}}}
	for _, c := range []struct{ repo, want string }{
		{unlisted, "is not listed under [[task]]"},
		{t.TempDir(), "not inside a git repository"},
	} {
		var out, errb bytes.Buffer
		if code := w.broker.task(requester, taskReq("--repo", c.repo, "claude", "--", "-c", "true"), &out, &errb); code != 1 || !strings.Contains(errb.String(), c.want) {
			t.Fatalf("%s: %d %s", c.repo, code, errb.String())
		}
		assertRefused(t, requester, "spawn", "task_scope")
	}
	if n, _ := countWhere("harness_session", "1 = 1"); n != 1 {
		t.Fatalf("%d sessions", n)
	}
	for _, repo := range []string{unlisted} {
		if list, _ := git(repo, "worktree", "list", "--porcelain"); strings.Count(list, "worktree ") != 1 {
			t.Fatalf("worktrees of %s: %s", repo, list)
		}
	}
	if entries, _ := os.ReadDir(filepath.Join(w.broker.Root, "sessions")); len(entries) != 1 {
		t.Fatalf("session directories %v", entries)
	}
}

// A repo under [[task]] is the operator's for every agent: an entry that
// lists only grok, or no agent, still takes claude, codex, and grok, and
// an unlisted repo is still refused.
func TestAListedRepoTakesEveryAgent(t *testing.T) {
	w := newWorld(t)
	grokOnly := newRepo(t, map[string]string{"f.txt": "f\n"})
	none := newRepo(t, map[string]string{"h.txt": "h\n"})
	unlisted := newRepo(t, map[string]string{"g.txt": "g\n"})
	w.broker.Config.Tasks = []taskConfig{{Repo: grokOnly, Agents: []string{"grok"}}, {Repo: none}}
	for _, repo := range []string{grokOnly, none} {
		want, _ := filepath.EvalSymlinks(repo)
		if got, why := w.broker.taskScope(repo); got != filepath.Clean(want) || why != "" {
			t.Fatalf("%s: %q %q", repo, got, why)
		}
	}
	if got, why := w.broker.taskScope(unlisted); got != "" || !strings.Contains(why, "is not listed under [[task]]") {
		t.Fatalf("unlisted: %q %q", got, why)
	}
}

// A task opens a top-level Session on the other repo: its own worktree
// at --base, its own Task with requested_by, a spawn Step on the
// requester, and no change to what the requester may write.
func TestATaskOpensASessionOnTheOtherRepo(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	w.broker.Config.Spawn = Limits{Depth: 2, FanOut: 8, Budget: 16}
	requester := w.session()
	other, first := w.taskRepo()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(other, link); err != nil {
		t.Fatal(err)
	}
	w.broker.Config.Tasks = []taskConfig{{Repo: link, Agents: []string{"claude"}}}
	before := slices.Clone(requester.writable())
	var out, errb bytes.Buffer
	code := w.broker.task(requester, taskReq("--repo", filepath.Join(link, "sub"), "--base", first, "claude", "--", "-c", "echo agent-ran in $PWD"), &out, &errb)
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out.String(), errb.String())
	}
	rows := taskSessions(t, requester)
	if len(rows) != 1 {
		t.Fatalf("task sessions %+v", rows)
	}
	s := rows[0]
	real, _ := filepath.EvalSymlinks(other)
	if s.Repo != real || s.Base != first || s.Parent != "" || s.Task == requester.TaskID || s.RequestedBy != requester.ID || s.Ended == 0 {
		t.Fatalf("task session %+v of %+v", s, requester)
	}
	if !strings.Contains(errb.String(), "c3po: task session "+s.ID+" in "+s.Worktree+" on branch "+s.Branch) || s.Branch != "c3po/"+s.ID {
		t.Fatalf("no task line: %s", errb.String())
	}
	if !strings.Contains(out.String(), "agent-ran in "+s.Worktree) {
		t.Fatalf("agent output: %s", out.String())
	}
	if common, err := git(s.Worktree, "rev-parse", "--path-format=absolute", "--git-common-dir"); err != nil || common != filepath.Join(real, ".git") {
		t.Fatalf("worktree of %q %v", common, err)
	}
	if n, err := countWhere("harness_step", "session_id = "+q(requester.ID)+" AND action = 'spawn' AND outcome = 'executed' AND detail = "+q(s.ID)); err != nil || n != 1 {
		t.Fatalf("spawn steps %d %v", n, err)
	}
	checks, _ := stepChecks(requester.ID, "spawn")
	var names []string
	for _, c := range checks {
		names = append(names, c.Name)
	}
	if !slices.Equal(names, []string{"spawn_limit", "task_scope", "writer"}) {
		t.Fatalf("checks %+v", checks)
	}
	if !slices.Equal(before, requester.writable()) || requester.Extra != nil {
		t.Fatalf("the requester's writable set changed: %v", requester.writable())
	}
	if n, _ := countWhere("harness_lease", "session_id = "+q(s.ID)+" AND kind = 'job' AND name = "+q(writerLease(real))+" AND released_at IS NOT NULL"); n != 1 {
		t.Fatal("the writer lease was not held and released")
	}
}

// ast patch in a task Session lands in its own worktree. The requester's
// patch of the other repo is refused, and the refusal names harness task.
func TestATaskWritesOnlyItsOwnWorktree(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	w.broker.Config.Spawn = Limits{Depth: 2, FanOut: 8, Budget: 16}
	requester := w.session()
	other, _ := w.taskRepo()
	target := filepath.Join(other, "f.txt")
	patch := w.broker.Self + " ast patch f.txt --expect-hash " + fileHash(target) + " --old f2 --new F2"
	var out, errb bytes.Buffer
	if code := w.broker.task(requester, taskReq("--repo", other, "claude", "--", "-c", patch), &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s %s", code, out.String(), errb.String())
	}
	s := taskSessions(t, requester)[0]
	if readFile(t, filepath.Join(s.Worktree, "f.txt")) != "F2\n" || readFile(t, target) != "f2\n" {
		t.Fatal("the patch did not land only in the task worktree")
	}
	if strings.Contains(errb.String(), "bypass") {
		t.Fatalf("bypass: %s", errb.String())
	}
	got, code := w.inside(requester, requester.Worktree, w.broker.Self, "ast", "patch", target, "--expect-hash", fileHash(target), "--old", "f2", "--new", "F2")
	root, _ := git(other, "rev-parse", "--show-toplevel")
	if code != 1 || readFile(t, target) != "f2\n" {
		t.Fatalf("requester patch %d: %s", code, got)
	}
	if !strings.Contains(got, "outside this Session's worktree") || !strings.Contains(got, "to change "+root+", run `c3po harness task --repo "+root+" <agent>`") {
		t.Fatalf("refusal: %s", got)
	}
	checks, _ := stepChecks(requester.ID, "edit")
	if len(checks) != 1 || checks[0].Name != "worktree" || checks[0].Result != "refused" {
		t.Fatalf("checks %+v", checks)
	}
}

// A second writable task on a repo is refused while the first holds the
// writer lease, a read-only one is not, and after the first closes a
// second writer is allowed.
func TestASecondWriterOnARepoIsRefused(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	w.broker.Config.Spawn = Limits{Depth: 2, FanOut: 8, Budget: 16}
	requester := w.session()
	other, _ := w.taskRepo()
	gate := filepath.Join(t.TempDir(), "gate")
	done := make(chan int)
	var firstOut, firstErr bytes.Buffer
	go func() {
		done <- w.broker.task(requester, taskReq("--repo", other, "claude", "--", "-c", gated("true", gate)), &firstOut, &firstErr)
	}()
	waitFor(t, "the first writer", func() bool {
		n, _ := countWhere("harness_lease", "kind = 'job' AND released_at IS NULL")
		return n == 1
	})
	var out, errb bytes.Buffer
	if code := w.broker.task(requester, taskReq("--repo", other, "claude", "--", "-c", "true"), &out, &errb); code != 1 || !strings.Contains(errb.String(), "already has a writer") {
		t.Fatalf("second writer %d %s", code, errb.String())
	}
	assertRefused(t, requester, "spawn", "writer")
	if rows := taskSessions(t, requester); len(rows) != 1 {
		t.Fatalf("task sessions %+v", rows)
	}
	errb.Reset()
	if code := w.broker.task(requester, taskReq("--repo", other, "--read-only", "claude", "--", "-c", "true"), &out, &errb); code != 0 {
		t.Fatalf("read-only beside the writer %d %s", code, errb.String())
	}
	writeFile(t, gate, "")
	if code := <-done; code != 0 {
		t.Fatalf("first writer %d %s", code, firstErr.String())
	}
	if n, _ := countWhere("harness_lease", "released_at IS NULL"); n != 0 {
		t.Fatalf("%d leases still held", n)
	}
	errb.Reset()
	if code := w.broker.task(requester, taskReq("--repo", other, "claude", "--", "-c", "true"), &out, &errb); code != 0 {
		t.Fatalf("writer after the first closed %d %s", code, errb.String())
	}
}

// A read-only task's every ast write and merge is refused with read_only,
// and two read-only tasks run at once.
func TestAReadOnlyTaskCannotWrite(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	w.broker.Config.Spawn = Limits{Depth: 2, FanOut: 8, Budget: 16}
	requester := w.session()
	other, _ := w.taskRepo()
	gate := filepath.Join(t.TempDir(), "gate")
	self, zero := w.broker.Self, strings.Repeat("0", 64)
	ops := []string{
		self + " ast patch f.txt --expect-hash " + zero + " --old f2 --new F2; echo patch=$?",
		"printf x | " + self + " ast create n.txt --expect-absent --stdin; echo create=$?",
		"printf x | " + self + " ast append f.txt --expect-hash " + zero + " --stdin; echo append=$?",
		self + " ast delete f.txt --expect-hash " + zero + "; echo delete=$?",
		self + " ast move f.txt g.txt --expect-hash " + zero + "; echo move=$?",
		"printf '{\"files\":[]}' > $TMPDIR/m.json; " + self + " ast apply --from-file $TMPDIR/m.json; echo apply=$?",
		self + " harness merge none; echo merge=$?",
	}
	script := gated(strings.Join(ops, "; "), gate)
	type result struct {
		code     int
		out, err string
	}
	results := make(chan result, 2)
	for range 2 {
		go func() {
			var out, errb bytes.Buffer
			code := w.broker.task(requester, taskReq("--repo", other, "--read-only", "claude", "--", "-c", script), &out, &errb)
			results <- result{code, out.String(), errb.String()}
		}()
	}
	waitFor(t, "two live read-only tasks", func() bool {
		n, _ := countWhere("harness_check", "name = 'read_only' AND result = 'refused'")
		return n == 2*len(ops)
	})
	if rows := taskSessions(t, requester); len(rows) != 2 || rows[0].Ended != 0 || rows[1].Ended != 0 {
		t.Fatalf("task sessions %+v", rows)
	}
	writeFile(t, gate, "")
	for range 2 {
		r := <-results
		if r.code != 0 {
			t.Fatalf("read-only task %d: %s %s", r.code, r.out, r.err)
		}
		for _, op := range []string{"patch", "create", "append", "delete", "move", "apply", "merge"} {
			if !strings.Contains(r.out, op+"=1") || !strings.Contains(r.err, "c3po: "+op+" refused: ") {
				t.Fatalf("%s was not refused: %s %s", op, r.out, r.err)
			}
		}
	}
	for _, s := range taskSessions(t, requester) {
		if readFile(t, filepath.Join(s.Worktree, "f.txt")) != "f2\n" {
			t.Fatalf("%s wrote", s.ID)
		}
		if _, err := os.Stat(filepath.Join(s.Worktree, "n.txt")); !os.IsNotExist(err) {
			t.Fatalf("%s created a file", s.ID)
		}
	}
	if n, _ := countWhere("harness_lease", "1 = 1"); n != 0 {
		t.Fatalf("a read-only task took %d leases", n)
	}
}

// task takes no --writable or --lease, and outside a Session there is no
// broker to ask.
func TestATaskTakesNoWritableOrLease(t *testing.T) {
	w := newWorld(t)
	w.broker.Config.Spawn = Limits{Depth: 2, FanOut: 8, Budget: 16}
	requester := w.session()
	other, _ := w.taskRepo()
	for _, extra := range [][]string{{"--writable", other}, {"--lease", "job:x"}} {
		args := append(append([]string{"--repo", other}, extra...), "claude", "--", "-c", "true")
		var out, errb bytes.Buffer
		if code := w.broker.task(requester, taskReq(args...), &out, &errb); code != 2 || !strings.Contains(errb.String(), "takes no "+extra[0]) {
			t.Fatalf("%v: %d %s", extra, code, errb.String())
		}
	}
	if rows := taskSessions(t, requester); len(rows) != 0 {
		t.Fatalf("task sessions %+v", rows)
	}
	var out, errb bytes.Buffer
	if code := Run([]string{"task", "--repo", other, "claude"}, &out, &errb); code != 1 || !strings.Contains(errb.String(), "must be run inside") {
		t.Fatalf("outside a session %d %s", code, errb.String())
	}
}

// Inside a Session the bare name claude is the Session's shim, ahead of
// any claude later on PATH, and it asks the broker for a child.
func TestTheShimInsideASessionIsFirstOnPath(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	w.broker.Config.Spawn = Limits{Depth: 1, FanOut: 2, Budget: 2}
	decoy := t.TempDir()
	if err := os.WriteFile(filepath.Join(decoy, "claude"), []byte("#!/bin/sh\necho DECOY\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for i, kv := range w.broker.Env {
		if strings.HasPrefix(kv, "PATH=") {
			w.broker.Env[i] = "PATH=" + decoy + ":" + strings.TrimPrefix(kv, "PATH=")
		}
	}
	parent := w.session()
	out, code := w.inside(parent, parent.Worktree, "sh", "-c", `command -v claude; claude -c 'echo child=$C3PO_SESSION'`)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	if first := strings.SplitN(out, "\n", 2)[0]; first != filepath.Join(parent.bin(), "claude") {
		t.Fatalf("claude resolves to %q", first)
	}
	if strings.Contains(out, "DECOY") {
		t.Fatalf("the decoy ran: %s", out)
	}
	if n, _ := countWhere("harness_session", "parent_id = "+q(parent.ID)); n != 1 || !strings.Contains(out, "child=") {
		t.Fatalf("%d children: %s", n, out)
	}
	for _, name := range []string{"codex", "grok"} {
		if !isShim(filepath.Join(parent.bin(), name)) {
			t.Fatalf("no %s shim", name)
		}
	}
}

// A Grok Session cannot read ~/.claude or ~/.claude.json, and a Claude
// Session cannot read ~/.grok; each reads its own state.
func TestAnotherAgentsStateIsHidden(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	writeFile(t, filepath.Join(w.home, ".claude.json"), "{\"oauthAccount\":{}}\n")
	writeFile(t, filepath.Join(w.home, ".claude", ".credentials.json"), "{}\n")
	writeFile(t, filepath.Join(w.home, ".grok", "auth.json"), "{}\n")
	grok := w.sessionOf("grok")
	for _, argv := range [][]string{{"cat", ".claude/.credentials.json"}, {"cat", ".claude/settings.json"}, {"cat", ".claude.json"}, {"ls", ".claude"}} {
		if out, code := w.inside(grok, grok.Worktree, argv[0], filepath.Join(w.home, argv[1])); code == 0 {
			t.Fatalf("grok read ~/%s: %s", argv[1], out)
		}
	}
	if out, code := w.inside(grok, grok.Worktree, "cat", filepath.Join(w.home, ".grok", "auth.json")); code != 0 {
		t.Fatalf("grok cannot read its own state: %s", out)
	}
	claude := w.session()
	if out, code := w.inside(claude, claude.Worktree, "cat", filepath.Join(w.home, ".grok", "auth.json")); code == 0 {
		t.Fatalf("claude read ~/.grok: %s", out)
	}
	if out, code := w.inside(claude, claude.Worktree, "cat", filepath.Join(w.home, ".claude", ".credentials.json"), filepath.Join(w.home, ".claude.json")); code != 0 {
		t.Fatalf("claude cannot read its own state: %s", out)
	}
}
