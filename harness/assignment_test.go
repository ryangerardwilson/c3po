package harness

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// runTasksInline makes the broker run each task's child in this process
// and hands back its exit status, instead of starting a detached c3po.
func runTasksInline(t *testing.T) chan int {
	t.Helper()
	ran := make(chan int, 4)
	old := startAssignment
	startAssignment = func(b *Broker, message int) error {
		go func() { ran <- b.runAssignment(message, io.Discard) }()
		return nil
	}
	t.Cleanup(func() { startAssignment = old })
	return ran
}

func waitRun(t *testing.T, ran chan int) int {
	t.Helper()
	select {
	case code := <-ran:
		return code
	case <-time.After(60 * time.Second):
		t.Fatal("the task child did not finish")
	}
	return -1
}

// taskWorld has abc 3 and xyz 1 running Sessions whose claude is /bin/sh;
// as a task child it writes the prompt to done.txt through the broker.
func taskWorld(t *testing.T) (*world, *Session, string, *Session, string) {
	t.Helper()
	needLandlock(t)
	w := newWorld(t)
	w.broker.Config.Spawn = Limits{Depth: 2, FanOut: 8, Budget: 16}
	w.broker.Config.Agents = map[string]agentConfig{"claude": {Binary: "/bin/sh", TaskArgs: []string{"-c",
		`printf '%s\n' "$1" > "$TMPDIR/body" && ` + w.broker.Self + ` ast create done.txt --expect-absent --from-file "$TMPDIR/body" >/dev/null && echo "wrote done.txt for the task"`,
		"sh", "{prompt}"}}}
	abc, a := w.peerSession("abc 3")
	xyz, x := w.peerSession("xyz 1")
	return w, abc, a, xyz, x
}

func TestATaskRunsInAChildAndReplies(t *testing.T) {
	ran := runTasksInline(t)
	w, abc, a, xyz, x := taskWorld(t)
	harness(t, "link", "grant", a, x, "report")
	if _, _, code := w.ask(abc, "", "send", "xyz", "1", "task", "--body", "write it"); code != 1 || !refusedWith(t, abc, "link") {
		t.Fatal("a report link carried a task")
	}
	harness(t, "link", "grant", a, x, "task")
	out, errs, code := w.ask(abc, "", "send", "xyz", "1", "task", "--body", "please write the done file")
	if code != 0 {
		t.Fatalf("send task: %s", errs)
	}
	id := strings.Fields(out)[2]
	child := strings.Fields(out)[8]
	statusOf := func(peer string) PeerStatus {
		rows, err := peerStatuses()
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			if r.Peer == peer {
				return r
			}
		}
		t.Fatalf("no status for %s", peer)
		return PeerStatus{}
	}
	if st := statusOf(x); st.Unread != 1 || st.Assignments != 1 || st.Session != xyz.ID || st.Agent != "claude" {
		t.Fatalf("status while the task runs: %+v", st)
	}
	if code := waitRun(t, ran); code != 0 {
		t.Fatalf("the child exited %d", code)
	}
	if st := statusOf(x); st.Unread != 1 || st.Assignments != 0 {
		t.Fatalf("status after the task: %+v", st)
	}
	w.ask(xyz, "", "read", id)
	if st := statusOf(x); st.Unread != 0 {
		t.Fatalf("status after the read: %+v", st)
	}
	if out, _, code := harness(t, "peer", "status", "--json"); code != 0 || !strings.Contains(out, `"peer":"`+x+`"`) {
		t.Fatalf("peer status --json %q", out)
	}
	// The recipient's conversation is untouched: its pane got lines only.
	notices := w.desk.noticesFor(x)
	if len(notices) != 3 || notices[2] != "" || !strings.HasPrefix(notices[0], "task "+id+" from abc 3: child "+child) ||
		notices[1] != "task "+id+" finished in child "+child+"; c3po harness merge "+child+" to take the work" {
		t.Fatalf("recipient notices %q", notices)
	}
	c, err := w.broker.fullSession(child)
	if err != nil || c.ParentID != xyz.ID || c.Pane != "" || c.PeerID != "" || !c.ended {
		t.Fatalf("child %+v %v", c, err)
	}
	if n, _ := countWhere("harness_assignment", "message_id = "+id+" AND child_session_id = "+q(child)); n != 1 {
		t.Fatal("no assignment")
	}
	if checks, _ := stepChecks(xyz.ID, "spawn"); len(checks) == 0 || checks[len(checks)-1] != lever(leverReversible) {
		t.Fatalf("the assignment is not a spawn Step on the recipient: %+v", checks)
	}
	// The sender gets a reply report with the summary.
	if n := w.desk.noticesFor(a); len(n) != 1 || !strings.Contains(n[0], "task "+id+" finished") {
		t.Fatalf("sender notices %q", n)
	}
	inbox, _, _ := w.ask(abc, "", "inbox")
	rid := strings.Fields(inbox)[0]
	body, _, _ := w.ask(abc, "", "read", rid)
	if !strings.Contains(body, "in reply to "+id) || !strings.Contains(body, "exit 0") || !strings.Contains(body, "wrote done.txt for the task") {
		t.Fatalf("reply %q", body)
	}
	// The work stays on the child's branch until the recipient merges it.
	if _, err := os.Stat(filepath.Join(xyz.Worktree, "done.txt")); err == nil {
		t.Fatal("the work reached the recipient before a merge")
	}
	if out, errs, code := w.ask(xyz, "", "merge", child); code != 0 {
		t.Fatalf("merge: %s %s", out, errs)
	}
	if got := readFile(t, filepath.Join(xyz.Worktree, "done.txt")); !strings.Contains(got, "please write the done file") {
		t.Fatalf("done.txt %q", got)
	}
	// The child sends reports but no task, and the run happens once.
	harness(t, "link", "grant", x, a, "task")
	harness(t, "link", "grant", x, a, "report")
	if _, _, code := w.ask(c, "", "send", "abc", "3", "task", "--body", "more"); code != 1 || !refusedWith(t, c, "task_child") {
		t.Fatal("a task child sent a task")
	}
	harness(t, "link", "grant", x, a, "ask")
	if _, _, code := w.ask(c, "", "send", "abc", "3", "ask", "--body", "why?"); code != 1 || !refusedWith(t, c, "task_child") {
		t.Fatal("a task child sent an ask")
	}
	if _, errs, code := w.ask(c, "", "send", "abc", "3", "report", "--body", "note"); code != 0 {
		t.Fatalf("a task child could not report: %s", errs)
	}
	if code := w.broker.runAssignment(atoi(t, id), io.Discard); code == 0 {
		t.Fatal("an assignment ran twice")
	}
}

// A task counts against the recipient's fan-out.
func TestATaskCountsAgainstTheRecipient(t *testing.T) {
	runTasksInline(t)
	w, abc, a, xyz, x := taskWorld(t)
	w.broker.Config.Spawn.FanOut = 1
	harness(t, "link", "grant", a, x, "task")
	p, _ := w.broker.Config.Profile("claude", w.home)
	if _, err := w.broker.open(openSpec{Profile: p, Parent: xyz}); err != nil {
		t.Fatal(err)
	}
	if _, errs, code := w.ask(abc, "", "send", "xyz", "1", "task", "--body", "x"); code != 1 || !refusedWith(t, abc, "spawn_limit") {
		t.Fatalf("over the recipient's fan-out: %s", errs)
	}
	if n, _ := countWhere("harness_message", "1"); n != 0 {
		t.Fatal("a refused task was stored")
	}
}

func atoi(t *testing.T, s string) int {
	t.Helper()
	n := 0
	for _, r := range s {
		n = n*10 + int(r-'0')
	}
	return n
}
