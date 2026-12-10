package harness

import (
	"os"
	"strings"
	"testing"
)

// refusedWith reports whether the Session's latest message Step was refused
// by guard.
func refusedWith(t *testing.T, s *Session, guard string) bool {
	t.Helper()
	checks, err := stepChecks(s.ID, "message")
	if err != nil || len(checks) == 0 {
		return false
	}
	last := checks[len(checks)-1]
	return last.Name == guard && last.Result == "refused"
}

func TestASendWithoutALinkIsRefused(t *testing.T) {
	w := newWorld(t)
	abc, _ := w.peerSession("abc 3")
	w.peerSession("xyz 1")
	_, errs, code := w.ask(abc, "", "send", "xyz", "1", "report", "--body", "hello")
	if code != 1 || !strings.Contains(errs, "no link") || !refusedWith(t, abc, "link") {
		t.Fatalf("send without a link: %d %s", code, errs)
	}
	if n, _ := countWhere("harness_message", "1"); n != 0 {
		t.Fatal("a message was stored")
	}
}

// A report along a link waits in the inbox; the recipient's pane gets one
// line without the body; the recipient reads it when it chooses.
func TestAReportWaitsInTheInbox(t *testing.T) {
	w := newWorld(t)
	abc, a := w.peerSession("abc 3")
	xyz, x := w.peerSession("xyz 1")
	if _, errs, code := harness(t, "link", "grant", a, x, "report"); code != 0 {
		t.Fatal(errs)
	}
	body := "the build is green\nsecret detail line"
	out, errs, code := w.ask(abc, body, "send", "xyz", "1", "report")
	if code != 0 {
		t.Fatalf("send: %s", errs)
	}
	id := strings.Fields(out)[2]
	notices := w.desk.noticesFor(x)
	if len(notices) != 1 || notices[0] != "report "+id+" from abc 3: c3po harness read "+id || strings.Contains(notices[0], "green") {
		t.Fatalf("notices %q", notices)
	}
	checks, _ := stepChecks(abc.ID, "message")
	if len(checks) == 0 || checks[len(checks)-1] != lever(leverVerified) {
		t.Fatalf("the send names no lever: %+v", checks)
	}
	if n, _ := countWhere("harness_receipt", "notified_at IS NOT NULL AND read_at IS NULL"); n != 1 {
		t.Fatal("the receipt was not notified")
	}
	out, _, _ = w.ask(xyz, "", "inbox")
	if !strings.Contains(out, id+"\treport\tfrom abc 3\tunread\tthe build is green") {
		t.Fatalf("inbox %q", out)
	}
	out, _, code = w.ask(xyz, "", "read", id)
	if code != 0 || !strings.HasSuffix(out, body+"\n") {
		t.Fatalf("read %q", out)
	}
	if n := w.desk.noticesFor(x); len(n) != 2 || n[1] != "" {
		t.Fatalf("reading the last unread message did not clear the notice: %q", n)
	}
	if out, _, _ = w.ask(xyz, "", "inbox"); !strings.Contains(out, "\tread\t") {
		t.Fatalf("read did not mark it: %q", out)
	}
	if _, _, code := w.ask(abc, "", "read", id); code == 0 {
		t.Fatal("the sender read the recipient's message")
	}
	if n, _ := countWhere("harness_message", "address_as_typed = 'xyz 1' AND to_peer_id = "+q(x)+" AND length(body_sha256) = 64"); n != 1 {
		t.Fatal("the message record is wrong")
	}
	// A reply answers a message the replying peer received.
	if _, errs, code := harness(t, "link", "grant", x, a, "report"); code != 0 {
		t.Fatal(errs)
	}
	if _, errs, code := w.ask(xyz, "", "send", "abc", "3", "report", "--reply-to", id, "--body", "thanks"); code != 0 {
		t.Fatal(errs)
	}
	if _, _, code := w.ask(abc, "", "send", "xyz", "1", "report", "--reply-to", id, "--body", "x"); code != 1 || !refusedWith(t, abc, "reply_to") {
		t.Fatal("a reply to a message the sender never received")
	}
	// Revoking the link stops sends.
	links, _, _ := harness(t, "link", "list")
	linkID := strings.Fields(links)[0]
	if _, errs, code := harness(t, "link", "revoke", linkID); code != 0 {
		t.Fatal(errs)
	}
	if _, _, code := w.ask(abc, "", "send", "xyz", "1", "report", "--body", "again"); code != 1 || !refusedWith(t, abc, "link") {
		t.Fatal("a revoked link carried a report")
	}
}

func TestSendRefusals(t *testing.T) {
	w := newWorld(t)
	abc, a := w.peerSession("abc 3")
	_, x := w.peerSession("xyz 1")
	shell := openTestPeer(t)
	w.desk.place("xyz 2", shell)
	root := openTestPeer(t, "--root")
	w.desk.place("root 1", root)
	for _, to := range []string{x, shell} {
		harness(t, "link", "grant", a, to, "report")
	}
	if _, errs, code := harness(t, "link", "grant", a, root, "report"); code == 0 {
		t.Fatalf("a link to a root peer: %s", errs)
	}
	for _, c := range []struct {
		args  []string
		stdin string
		guard string
	}{
		{[]string{"xyz", "2", "report", "--body", "hi"}, "", "recipient"},
		{[]string{"root", "1", "report", "--body", "hi"}, "", "recipient"},
		{[]string{"nowhere", "1", "report", "--body", "hi"}, "", "address"},
		{[]string{"xyz", "1", "report"}, "", "body"},
		{[]string{"xyz", "1", "report"}, strings.Repeat("x", maxBody+1), "body"},
	} {
		if _, errs, code := w.ask(abc, c.stdin, "send", c.args...); code != 1 || !refusedWith(t, abc, c.guard) {
			t.Fatalf("%v: %d %s", c.args, code, errs)
		}
	}
	if _, errs, code := w.ask(abc, strings.Repeat("x", maxBody), "send", "xyz", "1", "report"); code != 0 {
		t.Fatalf("a body of exactly %d bytes: %s", maxBody, errs)
	}
	free := w.session()
	if _, _, code := w.ask(free, "", "send", "xyz", "1", "report", "--body", "hi"); code != 1 || !refusedWith(t, free, "sender") {
		t.Fatal("a Session with no peer sent a message")
	}
}

func TestAnAgentCannotGrantALink(t *testing.T) {
	w := newWorld(t)
	_, a := w.peerSession("abc 3")
	_, x := w.peerSession("xyz 1")
	t.Setenv("C3PO_BROKER", "/nowhere")
	if _, _, code := harness(t, "link", "grant", a, x, "task"); code == 0 {
		t.Fatal("a link was granted inside a Session")
	}
	os.Unsetenv("C3PO_BROKER")
	if n, _ := countWhere("harness_link", "1"); n != 0 {
		t.Fatal("a link was recorded")
	}
}

// The client inside the sandbox reads the body from stdin and the broker
// delivers it.
func TestSendFromInsideTheSandbox(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	abc, a := w.peerSession("abc 3")
	_, x := w.peerSession("xyz 1")
	harness(t, "link", "grant", a, x, "report")
	out, code := w.inside(abc, abc.Worktree, "/bin/sh", "-c", "printf 'from the sandbox' | "+w.broker.Self+" harness send xyz 1 report")
	if code != 0 || !strings.Contains(out, "sent report") {
		t.Fatalf("send inside: %d %s", code, out)
	}
	if n, _ := countWhere("harness_message", "body = 'from the sandbox'"); n != 1 {
		t.Fatal("the body did not arrive")
	}
}
