package harness

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

func spawnReq(args ...string) brokerwire.Request {
	return brokerwire.Request{Op: "spawn", Args: args}
}

// Task 5.1: inside a Session, the bare agent name asks the broker for a
// child. The child has the parent as parent_id and the parent's Task, its
// directories sit inside the parent's scratch, and the spawn is a Step.
func TestTheShimInsideASessionAsksForAChild(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	w.broker.Config.Spawn = Limits{Depth: 1, FanOut: 2, Budget: 2}
	w.broker.Config.Checks = []string{"test -f a.txt"}
	parent := w.session()
	out, code := w.inside(parent, parent.Worktree, w.broker.Self, "claude", "-c", "echo child=$C3PO_SESSION")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	var rows []struct {
		ID      string `json:"id"`
		Task    string `json:"task_id"`
		Scratch string `json:"scratch_dir"`
	}
	if err := sqlxQuery("SELECT id, task_id, scratch_dir FROM harness_session WHERE parent_id = "+q(parent.ID), &rows); err != nil || len(rows) != 1 {
		t.Fatalf("children %v %v", rows, err)
	}
	child := rows[0]
	if child.Task != parent.TaskID || !within(parent.Scratch, child.Scratch) {
		t.Fatalf("child %+v of %+v", child, parent)
	}
	if !strings.Contains(out, "child="+child.ID) || !strings.Contains(out, "check test -f a.txt: passed") {
		t.Fatalf("the parent did not get the child's output and checks: %s", out)
	}
	if n, err := countWhere("harness_step", "session_id = "+q(parent.ID)+" AND action = 'spawn' AND outcome = 'executed' AND detail = "+q(child.ID)); err != nil || n != 1 {
		t.Fatalf("spawn steps %d %v", n, err)
	}
}

// With no limits set, a spawn is refused and says so: the numbers are open.
func TestSpawnWithoutLimitsIsRefused(t *testing.T) {
	w := newWorld(t)
	parent := w.session()
	var out, errb bytes.Buffer
	if code := w.broker.spawn(parent, spawnReq("claude", "--", "-c", "true"), &out, &errb); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(errb.String(), "spawn limits are not set") {
		t.Fatalf("message %s", errb.String())
	}
	assertRefused(t, parent, "spawn", "spawn_limit")
}

// Past the fan-out or depth limit a spawn is refused as a refused Step.
// Fan-out counts the children still open, so once the first child ends
// another is allowed.
func TestSpawnPastTheLimitIsRefused(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	w.broker.Config.Spawn = Limits{Depth: 1, FanOut: 1, Budget: 5}
	parent := w.session()
	gate := filepath.Join(t.TempDir(), "gate")
	done := make(chan int, 1)
	var firstOut, firstErr bytes.Buffer
	go func() {
		done <- w.broker.spawn(parent, spawnReq("claude", "--", "-c", gated("true", gate)), &firstOut, &firstErr)
	}()
	waitFor(t, "the first child", func() bool {
		n, _ := countWhere("harness_session", "parent_id = "+q(parent.ID)+" AND ended_at IS NULL")
		return n == 1
	})
	var out, errb bytes.Buffer
	if code := w.broker.spawn(parent, spawnReq("claude", "--", "-c", "true"), &out, &errb); code != 1 || !strings.Contains(errb.String(), "fan-out") {
		t.Fatalf("second child %d %s", code, errb.String())
	}
	assertRefused(t, parent, "spawn", "spawn_limit")
	writeFile(t, gate, "")
	if code := <-done; code != 0 {
		t.Fatalf("first child %d %s", code, firstErr.String())
	}
	errb.Reset()
	if code := w.broker.spawn(parent, spawnReq("claude", "--", "-c", "true"), &out, &errb); code != 0 {
		t.Fatalf("a child after the first ended %d %s", code, errb.String())
	}
	deep := *parent
	deep.Depth = 1
	errb.Reset()
	if code := w.broker.spawn(&deep, spawnReq("claude", "--", "-c", "true"), &out, &errb); code != 1 || !strings.Contains(errb.String(), "depth") {
		t.Fatalf("deep child %d %s", code, errb.String())
	}
}

// A child the parent would grant a path or lease outside its own is
// refused: /etc, another repo, a lease the parent does not hold, or another
// agent's state. The child's own agent state is not a grant and is not asked
// about.
func TestAWiderChildIsRefused(t *testing.T) {
	w := newWorld(t)
	w.broker.Config.Spawn = Limits{Depth: 2, FanOut: 5, Budget: 5}
	other := newRepo(t, map[string]string{"f.txt": "f\n"})
	for _, agent := range []string{"claude", "grok"} {
		parent := w.sessionOf(agent)
		for _, req := range []brokerwire.Request{
			spawnReq("claude", "--writable", "/etc", "--", "-c", "true"),
			spawnReq("claude", "--writable", other, "--", "-c", "true"),
			spawnReq("grok", "--writable", other, "--", "-c", "true"),
			spawnReq("claude", "--lease", "database:notheld", "--", "-c", "true"),
			spawnReq("claude", "--writable", filepath.Join(w.home, ".grok"), "--", "-c", "true"),
		} {
			var out, errb bytes.Buffer
			if code := w.broker.spawn(parent, req, &out, &errb); code != 1 || !strings.Contains(errb.String(), "spawn refused") {
				t.Fatalf("%s %v: %d %s", agent, req.Args, code, errb.String())
			}
			assertRefused(t, parent, "spawn", "spawn_scope")
		}
		if n, _ := countWhere("harness_session", "parent_id = "+q(parent.ID)); n != 0 {
			t.Fatalf("%d %s children were created", n, agent)
		}
	}
}

// A Grok Session starts Claude. The child writes ~/.claude and can neither
// read nor write ~/.grok, and the Grok parent still cannot read ~/.claude.
func TestAGrokSessionSpawnsClaude(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	w.broker.Config.Spawn = Limits{Depth: 1, FanOut: 2, Budget: 2}
	writeFile(t, filepath.Join(w.home, ".grok", "auth.json"), "{}\n")
	grok := w.sessionOf("grok")
	mine, theirs := filepath.Join(w.home, ".claude", "history.jsonl"), filepath.Join(w.home, ".grok")
	script := "echo child >> " + mine + " && ! cat " + filepath.Join(theirs, "auth.json") + " && ! touch " + filepath.Join(theirs, "child.txt")
	var out, errb bytes.Buffer
	if code := w.broker.spawn(grok, spawnReq("claude", "--", "-c", script), &out, &errb); code != 0 {
		t.Fatalf("grok spawning claude %d: %s %s", code, out.String(), errb.String())
	}
	if readFile(t, mine) != "child\n" {
		t.Fatal("the claude child did not write ~/.claude")
	}
	if _, err := os.Stat(filepath.Join(theirs, "child.txt")); err == nil {
		t.Fatal("the claude child wrote ~/.grok")
	}
	if out, code := w.inside(grok, grok.Worktree, "cat", mine); code == 0 {
		t.Fatalf("the grok parent read ~/.claude: %s", out)
	}
	if n, err := countWhere("harness_step", "session_id = "+q(grok.ID)+" AND action = 'spawn' AND outcome = 'executed'"); err != nil || n != 1 {
		t.Fatalf("spawn steps %d %v", n, err)
	}
}

// A Claude Session starts Grok on the same terms: the child writes ~/.grok
// and cannot read ~/.claude.
func TestAClaudeSessionSpawnsGrok(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	w.broker.Config.Spawn = Limits{Depth: 1, FanOut: 2, Budget: 2}
	w.broker.Config.Agents["grok"] = agentConfig{Binary: "/bin/sh"}
	claude := w.session()
	mine := filepath.Join(w.home, ".grok", "sessions", "child.jsonl")
	writeFile(t, mine, "")
	script := "echo child >> " + mine + " && ! cat " + filepath.Join(w.home, ".claude", "settings.json") + " && ! touch " + filepath.Join(w.home, ".claude", "child.txt")
	var out, errb bytes.Buffer
	if code := w.broker.spawn(claude, spawnReq("grok", "--", "-c", script), &out, &errb); code != 0 {
		t.Fatalf("claude spawning grok %d: %s %s", code, out.String(), errb.String())
	}
	if readFile(t, mine) != "child\n" {
		t.Fatal("the grok child did not write ~/.grok")
	}
	if _, err := os.Stat(filepath.Join(w.home, ".claude", "child.txt")); err == nil {
		t.Fatal("the grok child wrote ~/.claude")
	}
}

func assertRefused(t *testing.T, s *Session, action, guard string) {
	t.Helper()
	var rows []struct {
		Step  int    `json:"step_id"`
		Name  string `json:"name"`
		Count int    `json:"n"`
	}
	err := sqlxQuery("SELECT c.step_id, c.name, (SELECT COUNT(*) FROM harness_check WHERE step_id = c.step_id) AS n FROM harness_check c "+
		"JOIN harness_step s ON s.id = c.step_id WHERE s.session_id = "+q(s.ID)+" AND s.action = "+q(action)+" AND s.outcome = 'refused' AND c.result = 'refused'", &rows)
	if err != nil || len(rows) == 0 || rows[len(rows)-1].Name != guard || rows[len(rows)-1].Count != 1 {
		t.Fatalf("refused %s steps %+v %v", action, rows, err)
	}
}

// Task 5.3: two children whose branches each pass alone are merged into
// the parent's worktree. The merge is a Step, its checks run on the merged
// result, and a merge whose result fails is reversed. The merge that passed
// is verified; the one reversed is reversible.
func TestAMergeIsVerifiedOnTheMergedResult(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	w.broker.Config.Spawn = Limits{Depth: 1, FanOut: 2, Budget: 2}
	w.broker.Config.Checks = []string{"! { grep -q ONE a.txt && grep -q B b.txt; }"}
	parent := w.session()
	one := fileHash(filepath.Join(parent.Worktree, "a.txt"))
	b := fileHash(filepath.Join(parent.Worktree, "b.txt"))
	children := []string{}
	for _, patch := range []string{
		w.broker.Self + " ast patch a.txt --expect-hash " + one + " --old one --new ONE",
		w.broker.Self + " ast patch b.txt --expect-hash " + b + " --old b --new B",
	} {
		var out, errb bytes.Buffer
		if code := w.broker.spawn(parent, spawnReq("claude", "--", "-c", patch), &out, &errb); code != 0 || strings.Contains(errb.String(), "failed") {
			t.Fatalf("child %d: %s %s", code, out.String(), errb.String())
		}
		children = append(children, lastChild(t, parent, children))
	}
	out, code := w.inside(parent, parent.Worktree, w.broker.Self, "harness", "merge", children[0])
	if code != 0 || !strings.Contains(out, "passed") || readFile(t, filepath.Join(parent.Worktree, "a.txt")) != "ONE\n" {
		t.Fatalf("first merge %d: %s", code, out)
	}
	out, code = w.inside(parent, parent.Worktree, w.broker.Self, "harness", "merge", children[1])
	if code != 1 || !strings.Contains(out, "failed") {
		t.Fatalf("second merge %d: %s", code, out)
	}
	if readFile(t, filepath.Join(parent.Worktree, "b.txt")) != "b\n" || readFile(t, filepath.Join(parent.Worktree, "a.txt")) != "ONE\n" {
		t.Fatal("the failed merge was not reversed")
	}
	checks, _ := stepChecks(parent.ID, "merge")
	reversed, verified, reversible := false, 0, 0
	for _, c := range checks {
		reversed = reversed || (c.Result == "failed" && c.Reversal != "")
		switch c {
		case lever(leverVerified):
			verified++
		case lever(leverReversible):
			reversible++
		}
	}
	if !reversed || verified != 1 || reversible != 1 || checks[len(checks)-1] != lever(leverReversible) {
		t.Fatalf("reversed %v, verified %d, reversible %d: %+v", reversed, verified, reversible, checks)
	}
	closed, err := w.broker.close(parent)
	if err != nil || len(closed.Bypass) != 0 {
		t.Fatalf("parent close %+v %v", closed, err)
	}
}

// lastChild is the parent's child that is not in seen.
func lastChild(t *testing.T, parent *Session, seen []string) string {
	t.Helper()
	var rows []struct {
		ID string `json:"id"`
	}
	if err := sqlxQuery("SELECT id FROM harness_session WHERE parent_id = "+q(parent.ID), &rows); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if !strings.Contains(strings.Join(seen, " "), r.ID) {
			return r.ID
		}
	}
	t.Fatal("no new child")
	return ""
}
