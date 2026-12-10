package harness

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ryangerardwilson/c3po/internal/sqlxdb"
)

// askWorld has abc 3 and xyz 1 running Sessions, with report, task, and
// ask links from abc 3 to xyz 1.
func askWorld(t *testing.T) (*world, *Session, string, *Session, string) {
	t.Helper()
	w := newWorld(t)
	abc, a := w.peerSession("abc 3")
	xyz, x := w.peerSession("xyz 1")
	for _, kind := range []string{"report", "task", "ask"} {
		if _, errs, code := harness(t, "link", "grant", a, x, kind); code != 0 {
			t.Fatalf("grant %s: %s", kind, errs)
		}
	}
	return w, abc, a, xyz, x
}

// sendAsk sends xyz 1 an ask from s and returns its id.
func (w *world) sendAsk(s *Session, body string) string {
	w.t.Helper()
	out, errs, code := w.ask(s, body, "send", "xyz", "1", "ask")
	if code != 0 || !strings.HasPrefix(out, "sent ask ") || !strings.Contains(out, "c3po harness reply") {
		w.t.Fatalf("send ask: %d %q %s", code, out, errs)
	}
	return strings.Fields(out)[2]
}

// An ask needs its own link; report and task links do not carry one.
func TestAnAskNeedsAnAskLink(t *testing.T) {
	w := newWorld(t)
	abc, a := w.peerSession("abc 3")
	_, x := w.peerSession("xyz 1")
	harness(t, "link", "grant", a, x, "report")
	harness(t, "link", "grant", a, x, "task")
	_, errs, code := w.ask(abc, "", "send", "xyz", "1", "ask", "--body", "is the build green?")
	if code != 1 || !refusedWith(t, abc, "link") || !strings.Contains(errs, "tesseract grant link abc 3 xyz 1 ask") {
		t.Fatalf("a report or task link carried an ask: %d %s", code, errs)
	}
	if out, errs, code := harness(t, "link", "grant", a, x, "ask"); code != 0 || strings.TrimSpace(out) == "" {
		t.Fatalf("grant ask: %s", errs)
	}
	if out, _, _ := w.ask(abc, "", "links"); out != "xyz 1\treport, task, ask\n" {
		t.Fatalf("links %q", out)
	}
}

// An ask waits in the recipient's inbox, and one line naming it and the
// reply command, never its body, goes into the recipient's conversation.
func TestAnAskReachesTheRecipientsConversation(t *testing.T) {
	w, abc, _, xyz, x := askWorld(t)
	body := "is the build green?\nthe second line stays out of the pane"
	id := w.sendAsk(abc, body)
	n, _ := strconv.Atoi(id)
	got := w.desk.asksFor(x)
	if len(got) != 1 || got[0] != askLine(n, "abc 3") || strings.Contains(got[0], "green") {
		t.Fatalf("the line in the recipient's conversation %q", got)
	}
	if got[0] != "ask "+id+" from abc 3: read it with c3po harness read "+id+" and answer with c3po harness reply "+id {
		t.Fatalf("the ask line %q", got[0])
	}
	if got := w.desk.noticesFor(x); len(got) != 0 {
		t.Fatalf("an ask that reached the conversation also went to the border: %q", got)
	}
	if checks, _ := stepChecks(abc.ID, "message"); len(checks) == 0 || checks[len(checks)-1] != lever(leverVerified) {
		t.Fatalf("the ask names no lever: %+v", checks)
	}
	if n, _ := countWhere("harness_receipt", "message_id = "+id+" AND notified_at IS NOT NULL"); n != 1 {
		t.Fatal("the ask's receipt was not notified")
	}
	if out, _, _ := w.ask(xyz, "", "inbox"); !strings.Contains(out, id+"\task\tfrom abc 3\tunread\tis the build green?") {
		t.Fatalf("inbox %q", out)
	}
	out, _, _ := w.ask(xyz, "", "read", id)
	if !strings.Contains(out, body) || !strings.HasSuffix(out, "answer with c3po harness reply "+id+" --body <answer>\n") {
		t.Fatalf("read %q", out)
	}
}

// Only the asked peer answers, once, and the answer reaches the asker's
// inbox as a report.
func TestTheAskedPeerAnswersOnce(t *testing.T) {
	w, abc, a, xyz, _ := askWorld(t)
	id := w.sendAsk(abc, "is the build green?")
	if _, errs, code := w.ask(abc, "", "reply", id, "--body", "yes"); code != 1 || !refusedWith(t, abc, "reply") ||
		!strings.Contains(errs, "is not an ask to this peer") {
		t.Fatalf("the asker answered its own ask: %d %s", code, errs)
	}
	if _, errs, code := w.ask(xyz, "", "reply", id); code != 1 || !refusedWith(t, xyz, "body") {
		t.Fatalf("an empty answer: %d %s", code, errs)
	}
	out, errs, code := w.ask(xyz, "green since 10:02", "reply", id)
	if code != 0 || !strings.HasPrefix(out, "sent report ") || !strings.HasSuffix(out, " to abc 3 in answer to ask "+id+"\n") {
		t.Fatalf("reply: %d %q %s", code, out, errs)
	}
	rid := strings.Fields(out)[2]
	if got := w.desk.noticesFor(a); len(got) != 1 || got[0] != "report "+rid+" from xyz 1: answer to ask "+id+"; c3po harness read "+rid {
		t.Fatalf("asker notices %q", got)
	}
	if got := w.desk.asksFor(a); len(got) != 0 {
		t.Fatalf("the answer was typed into the asker's conversation: %q", got)
	}
	out, _, _ = w.ask(abc, "", "read", rid)
	for _, want := range []string{"report " + rid + " from xyz 1", "in reply to " + id, "green since 10:02"} {
		if !strings.Contains(out, want) {
			t.Fatalf("the answer %q lacks %q", out, want)
		}
	}
	if _, errs, code := w.ask(xyz, "", "reply", id, "--body", "again"); code != 1 || !strings.Contains(errs, "already answered by report "+rid) {
		t.Fatalf("a second answer: %d %s", code, errs)
	}
	if _, _, code := w.ask(xyz, "", "reply", "x"); code != 2 {
		t.Fatal("reply took a word for an id")
	}
}

// The asker waits for the answer and gets the report in the same turn.
func TestWatchPrintsTheAnswerWhenItArrives(t *testing.T) {
	w, abc, _, xyz, _ := askWorld(t)
	id := w.sendAsk(abc, "what time is it?")
	prevEvery, prevLimit := watchEvery, watchLimit
	watchEvery = 15 * time.Millisecond
	watchLimit = 2 * time.Second
	t.Cleanup(func() {
		watchEvery, watchLimit = prevEvery, prevLimit
	})
	type result struct {
		out, errs string
		code      int
	}
	ch := make(chan result, 1)
	go func() {
		out, errs, code := w.ask(abc, "", "watch", id)
		ch <- result{out, errs, code}
	}()
	time.Sleep(40 * time.Millisecond)
	if _, errs, code := w.ask(xyz, "12:18 IST", "reply", id); code != 0 {
		t.Fatalf("reply: %d %s", code, errs)
	}
	got := <-ch
	if got.code != 0 || !strings.Contains(got.out, "12:18 IST") || !strings.Contains(got.out, "in reply to "+id) {
		t.Fatalf("watch %d %q %s", got.code, got.out, got.errs)
	}
}

// When tesseract cannot reach the conversation the border shows the line
// and the ask waits in the inbox.
func TestAnAskFallsBackToTheBorder(t *testing.T) {
	w, abc, _, _, x := askWorld(t)
	w.desk.mu.Lock()
	w.desk.askErr = errors.New("tesseract 0.4.0 has no ask")
	w.desk.mu.Unlock()
	out, errs, code := w.ask(abc, "", "send", "xyz", "1", "ask", "--body", "and the deploy?")
	if code != 0 || !strings.Contains(errs, "the pane's border shows it instead") {
		t.Fatalf("an ask tesseract could not type: %d %s", code, errs)
	}
	n, _ := strconv.Atoi(strings.Fields(out)[2])
	if got := w.desk.noticesFor(x); len(got) != 1 || got[0] != askLine(n, "abc 3") {
		t.Fatalf("fallback notices %q", got)
	}
}

// An ask to root is refused, and root has no ask link.
func TestAnAskToRootIsRefused(t *testing.T) {
	w := newWorld(t)
	abc, a := w.peerSession("abc 3")
	root := openTestPeer(t, "--root")
	w.desk.place("root 1", root)
	if _, _, code := harness(t, "link", "grant", a, root, "ask"); code == 0 {
		t.Fatal("an ask link to root was granted")
	}
	_, errs, code := w.ask(abc, "", "send", "root", "1", "ask", "--body", "can you fix the harness?")
	if code != 1 || !refusedWith(t, abc, "recipient") ||
		!strings.Contains(errs, "root 1 is a root peer, and no ask goes to root: root takes no question; when the operator wants root to act, they say jfdi") {
		t.Fatalf("an ask to root: %d %s", code, errs)
	}
	if n, _ := countWhere("harness_message", "1"); n != 0 || len(w.desk.asksFor(root)) != 0 {
		t.Fatal("an ask reached root")
	}
}

// A Session whose broker copy lost its peer adopts the stored one, and
// never counts as the other open Session of its own peer.
func TestASessionDoesNotCollideWithItself(t *testing.T) {
	w := newWorld(t)
	abc, a := w.peerSession("abc 3")
	p := openTestPeer(t)
	w.desk.place("xyz 1", p)
	w.desk.mu.Lock()
	w.desk.panes = map[string]string{"%5": p}
	w.desk.mu.Unlock()
	prof, _ := w.broker.Config.Profile("claude", w.home)
	s, err := w.broker.open(openSpec{Profile: prof, Repo: w.repo, Pane: "%5", Peer: p})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.broker.listen(s); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.broker.stop(s) })

	// The launch check still refuses a second Session, and never the asker.
	var errb bytes.Buffer
	var busy busyPeer
	if _, _, err := w.broker.launchPeer("%5", "", &errb); !errors.As(err, &busy) || busy.session != s.ID {
		t.Fatalf("a second launch in %%5: %v", err)
	}
	if got, why, err := w.broker.launchPeer("%5", s.ID, &errb); err != nil || got != p || why != "" {
		t.Fatalf("the asking Session collided with itself: %q %q %v", got, why, err)
	}

	// The broker's copy disagrees with the store; the store wins.
	s.PeerID = ""
	harness(t, "link", "grant", a, p, "report")
	out, errs, code := w.ask(abc, "", "send", "xyz", "1", "report", "--body", "hello")
	if code != 0 {
		t.Fatalf("send: %s", errs)
	}
	id := strings.Fields(out)[2]
	out, errs, code = w.ask(s, "", "inbox")
	if code != 0 || !strings.Contains(out, id+"\treport\tfrom abc 3\tunread\thello") || strings.Contains(errs, "already runs") {
		t.Fatalf("the Session's own inbox: %d %q %s", code, out, errs)
	}
	if s.PeerID != p {
		t.Fatal("the Session did not adopt its stored peer")
	}
	s.PeerID = ""
	if out, errs, code := w.ask(s, "", "read", id); code != 0 || !strings.Contains(out, "hello") {
		t.Fatalf("read: %d %s", code, errs)
	}
	s.PeerID = "someone-else"
	if out, _, _ := w.ask(s, "", "whoami"); out != "session "+s.ID+", peer "+p+" at xyz 1\n" {
		t.Fatalf("whoami %q", out)
	}
	if out, _, code := w.ask(s, "", "inbox"); code != 0 || !strings.Contains(out, id+"\treport") {
		t.Fatalf("an inbox from a stale copy: %q", out)
	}
}

// peerSessionOf is peerSession for another agent.
func (w *world) peerSessionOf(agent, address string) (*Session, string) {
	w.t.Helper()
	peer := openTestPeer(w.t)
	w.desk.place(address, peer)
	p, _ := w.broker.Config.Profile(agent, w.home)
	s, err := w.broker.open(openSpec{Profile: p, Repo: w.repo, Peer: peer})
	if err != nil {
		w.t.Fatal(err)
	}
	if err := w.broker.listen(s); err != nil {
		w.t.Fatal(err)
	}
	w.t.Cleanup(func() { w.broker.stop(s) })
	return s, peer
}

// A Grok task child's worktree is trusted before its runner starts.
func TestAGrokTaskChildStartsTrusted(t *testing.T) {
	w := newWorld(t)
	w.broker.Config.Spawn = Limits{Depth: 2, FanOut: 8, Budget: 16}
	w.broker.Config.Agents["grok"] = agentConfig{Binary: "/bin/sh", TaskArgs: []string{"-c", "true"}}
	abc, a := w.peerSession("abc 3")
	_, x := w.peerSessionOf("grok", "xyz 1")
	harness(t, "link", "grant", a, x, "task")
	trust := filepath.Join(w.home, ".grok", "trusted_folders.toml")
	var trusted string
	old := startAssignment
	startAssignment = func(b *Broker, message int) error {
		var rows []struct {
			Child string `json:"child_session_id"`
		}
		if err := sqlxdb.Query("SELECT child_session_id FROM harness_assignment WHERE message_id = "+itoa(message), &rows); err != nil || len(rows) == 0 {
			t.Errorf("no assignment for %d: %v", message, err)
			return nil
		}
		c, _ := b.fullSession(rows[0].Child)
		body, _ := os.ReadFile(trust)
		if strings.Contains(string(body), "[folders."+tomlBasic(c.Worktree)+"]") {
			trusted = c.Worktree
		}
		return nil
	}
	t.Cleanup(func() { startAssignment = old })
	if _, errs, code := w.ask(abc, "", "send", "xyz", "1", "task", "--body", "go"); code != 0 {
		t.Fatalf("send task: %s", errs)
	}
	if trusted == "" {
		t.Fatal("the child's worktree was not trusted when its runner started")
	}
}

// A runner that cannot start, and a child that does no work, each send the
// sender a report that says the task failed.
func TestAFailedTaskReportsToTheSender(t *testing.T) {
	w := newWorld(t)
	w.broker.Config.Spawn = Limits{Depth: 2, FanOut: 8, Budget: 16}
	w.broker.Config.Agents = map[string]agentConfig{"claude": {Binary: "/bin/sh", TaskArgs: []string{"-c", "exit 3"}}}
	abc, a := w.peerSession("abc 3")
	xyz, x := w.peerSession("xyz 1")
	harness(t, "link", "grant", a, x, "task")
	old := startAssignment
	startAssignment = func(*Broker, int) error { return errors.New("no runner") }
	t.Cleanup(func() { startAssignment = old })
	_, errs, code := w.ask(abc, "", "send", "xyz", "1", "task", "--body", "go")
	if code != 1 || !strings.Contains(errs, "the sender's inbox holds the failure report") {
		t.Fatalf("a runner that did not start: %d %s", code, errs)
	}
	inbox, _, _ := w.ask(abc, "", "inbox")
	if !strings.Contains(inbox, "\treport\tfrom xyz 1\tunread\ttask 1 failed: the broker could not start child") {
		t.Fatalf("sender inbox %q", inbox)
	}
	if n := w.desk.noticesFor(a); len(n) != 1 || !strings.Contains(n[0], "task 1 failed") {
		t.Fatalf("sender notices %q", n)
	}
	if n, _ := countWhere("harness_session", "parent_id = "+q(xyz.ID)+" AND ended_at IS NULL"); n != 0 {
		t.Fatal("the child of a task that never started stayed open")
	}
	if out, _, _ := w.ask(abc, "", "tasks"); !strings.HasPrefix(out, "1\tto xyz 1\tfailed: the broker could not start child") {
		t.Fatalf("tasks %q", out)
	}
}

// A child that exits without the broker doing anything for it and without
// a summary fails, and says so.
func TestAChildThatDidNoWorkFails(t *testing.T) {
	ran := runTasksInline(t)
	w, abc, a, xyz, x := taskWorld(t)
	w.broker.Config.Agents["claude"] = agentConfig{Binary: "/bin/sh", TaskArgs: []string{"-c", "exit 3"}}
	harness(t, "link", "grant", a, x, "task")
	out, errs, code := w.ask(abc, "", "send", "xyz", "1", "task", "--body", "do something")
	if code != 0 {
		t.Fatalf("send: %s", errs)
	}
	id := strings.Fields(out)[2]
	child := strings.Fields(out)[8]
	if code := waitRun(t, ran); code != 3 {
		t.Fatalf("the runner exited %d", code)
	}
	inbox, _, _ := w.ask(abc, "", "inbox")
	rid := strings.Fields(inbox)[0]
	body, _, _ := w.ask(abc, "", "read", rid)
	if !strings.Contains(body, "in reply to "+id) || !strings.Contains(body, "task "+id+" failed: child "+child+" exited 3 without doing work") {
		t.Fatalf("failure report %q", body)
	}
	if n := w.desk.noticesFor(x); len(n) < 2 || n[len(n)-1] != "task "+id+" failed in child "+child+"; nothing to merge" {
		t.Fatalf("recipient notices %q", n)
	}
	if out, _, _ := w.ask(abc, "", "tasks", id); !strings.Contains(out, "state: failed: child "+child+" exited 3") ||
		!strings.Contains(out, "report: c3po harness read "+rid) {
		t.Fatalf("tasks %s: %q", id, out)
	}
	_ = xyz
}

// c3po harness tasks shows the sender where each task it sent is, and
// another peer sees none of them.
func TestTasksShowsWhereATaskIs(t *testing.T) {
	w := newWorld(t)
	w.broker.Config.Spawn = Limits{Depth: 2, FanOut: 8, Budget: 16}
	w.broker.Config.Agents = map[string]agentConfig{"claude": {Binary: "/bin/sh", TaskArgs: []string{"-c", "true"}}}
	abc, a := w.peerSession("abc 3")
	xyz, x := w.peerSession("xyz 1")
	harness(t, "link", "grant", a, x, "task")
	old := startAssignment
	startAssignment = func(*Broker, int) error { return nil }
	t.Cleanup(func() { startAssignment = old })
	out, errs, code := w.ask(abc, "", "send", "xyz", "1", "task", "--body", "go")
	if code != 0 {
		t.Fatalf("send: %s", errs)
	}
	id := strings.Fields(out)[2]
	child := strings.Fields(out)[8]
	if out, _, _ := w.ask(abc, "", "tasks"); out != id+"\tto xyz 1\twaiting for its runner\tchild "+child+"\n" {
		t.Fatalf("tasks before the runner %q", out)
	}
	c, err := w.broker.fullSession(child)
	if err != nil {
		t.Fatal(err)
	}
	if err := claimRun(filepath.Join(filepath.Dir(c.Scratch), "assignment.started")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, w.broker.assignmentLog(atoi(t, id)), "reading the repo\nhalfway there\n")
	out, _, _ = w.ask(abc, "", "tasks", id)
	for _, want := range []string{"task " + id + " to xyz 1, sent ", "child session " + child + " on branch " + c.Branch, "state: running", "output so far:\nreading the repo\nhalfway there"} {
		if !strings.Contains(out, want) {
			t.Fatalf("tasks %s %q lacks %q", id, out, want)
		}
	}
	if out, _, _ := w.ask(xyz, "", "tasks"); out != "" {
		t.Fatalf("the recipient listed the sender's tasks: %q", out)
	}
	if _, errs, code := w.ask(xyz, "", "tasks", id); code != 1 || !strings.Contains(errs, "is not a task this peer sent") {
		t.Fatalf("the recipient read the sender's task: %d %s", code, errs)
	}
	if _, _, code := w.ask(abc, "", "tasks", "1", "2"); code != 2 {
		t.Fatal("tasks took two ids")
	}
}

// The runner is waited for in the background, so it leaves no zombie.
func TestTheRunnerIsReaped(t *testing.T) {
	cmd := exec.Command("/bin/sh", "-c", "exit 0")
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	if err := startReaped(cmd); err != nil {
		t.Fatal(err)
	}
	proc := filepath.Join("/proc", strconv.Itoa(cmd.Process.Pid))
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if _, err := os.Stat(proc); os.IsNotExist(err) {
			return
		}
	}
	stat, _ := os.ReadFile(filepath.Join(proc, "stat"))
	t.Fatalf("the runner was not reaped: %s", stat)
}
