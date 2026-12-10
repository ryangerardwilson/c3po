package harness

import (
	"bytes"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
	"github.com/ryangerardwilson/c3po/internal/sqlxdb"
	"github.com/ryangerardwilson/c3po/internal/version"
)

// fakeDesk stands in for tesseract: panes and addresses map to peer ids,
// and notices are kept in order.
type fakeDesk struct {
	mu        sync.Mutex
	panes     map[string]string
	addresses map[string]string
	notices   []string
	// marks is each peer's pending request mark; rootPeer is the root
	// pane FreeRootPane hands out; started and ended record root runs.
	marks    map[string]string
	rootPeer string
	started  [][]string
	ended    []string
	// asks are the lines typed into a peer's conversation, kept like
	// notices; askErr makes Ask fail.
	asks   []string
	askErr error
	// places is where each pane sits; managed are the sessions Manage
	// made managed, and manageErr makes it fail. stamps is the peer
	// StampPane stamps on a pane; starts are the StartSession calls.
	places    map[string]Place
	managed   []string
	manageErr error
	stamps    map[string]string
	starts    []startCall
}

func (d *fakeDesk) Ask(peer, line string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.askErr != nil {
		return d.askErr
	}
	d.asks = append(d.asks, peer+": "+line)
	return nil
}

func (d *fakeDesk) asksFor(peer string) []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []string
	for _, n := range d.asks {
		if line, ok := strings.CutPrefix(n, peer+": "); ok {
			out = append(out, line)
		}
	}
	return out
}

func (d *fakeDesk) MarkRequest(peer, line string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.marks == nil {
		d.marks = map[string]string{}
	}
	d.marks[peer] = line
	return nil
}

func (d *fakeDesk) FreeRootPane() (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.rootPeer == "" {
		return "", fmt.Errorf("no root session")
	}
	return d.rootPeer, nil
}

func (d *fakeDesk) StartRoot(peer, mode string, argv []string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.started = append(d.started, append([]string{peer, mode}, argv...))
	return nil
}

func (d *fakeDesk) EndRoot(peer string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.ended = append(d.ended, peer)
	return nil
}

func (d *fakeDesk) PaneOwner(pane string) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if p := d.panes[pane]; p != "" {
		return p, nil
	}
	return "", fmt.Errorf("pane %s is not a peer", pane)
}

func (d *fakeDesk) Resolve(session string, position int) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if p := d.addresses[fmt.Sprintf("%s %d", session, position)]; p != "" {
		return p, nil
	}
	return "", fmt.Errorf("no %s %d", session, position)
}

func (d *fakeDesk) Locate(peer string) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for addr, p := range d.addresses {
		if p == peer {
			return addr, nil
		}
	}
	return "", fmt.Errorf("peer %s is not placed", peer)
}

func (d *fakeDesk) Panes(session string) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	n := 0
	for addr := range d.addresses {
		if name, _, _ := strings.Cut(addr, " "); name == session {
			n++
		}
	}
	return n, nil
}

func (d *fakeDesk) Notice(peer, line string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.notices = append(d.notices, peer+": "+line)
	return nil
}

func (d *fakeDesk) noticesFor(peer string) []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []string
	for _, n := range d.notices {
		if line, ok := strings.CutPrefix(n, peer+": "); ok {
			out = append(out, line)
		}
	}
	return out
}

// place puts peer at address on the fake desk.
func (d *fakeDesk) place(address, peer string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.addresses == nil {
		d.addresses = map[string]string{}
	}
	d.addresses[address] = peer
}

// peerSession opens a top-level Session that runs as a new peer placed at
// address, and returns both.
func (w *world) peerSession(address string) (*Session, string) {
	w.t.Helper()
	peer := openTestPeer(w.t)
	w.desk.place(address, peer)
	p, _ := w.broker.Config.Profile("claude", w.home)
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

// ask sends one request to s's broker as its agent would.
func (w *world) ask(s *Session, stdin string, op string, args ...string) (string, string, int) {
	w.t.Helper()
	var out, errb bytes.Buffer
	code := w.broker.handler(s)(brokerwire.Request{Op: op, Args: args, Dir: s.Worktree, Stdin: []byte(stdin)}, &out, &errb)
	return out.String(), errb.String(), code
}

func harness(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	var out, errb bytes.Buffer
	code := Run(args, &out, &errb)
	return out.String(), errb.String(), code
}

// openTestPeer opens a peer through the command and returns its id.
func openTestPeer(t *testing.T, args ...string) string {
	t.Helper()
	out, errs, code := harness(t, append([]string{"peer", "open"}, args...)...)
	if code != 0 {
		t.Fatalf("peer open: %s", errs)
	}
	return strings.TrimSpace(out)
}

func TestPeerOpenCloseAndList(t *testing.T) {
	newWorld(t)
	p := openTestPeer(t)
	r := openTestPeer(t, "--root")
	if len(p) != 16 || p == r {
		t.Fatalf("ids %q %q", p, r)
	}
	if _, _, code := harness(t, "peer", "close", p); code != 0 {
		t.Fatal("close")
	}
	out, _, _ := harness(t, "peer", "list")
	if !strings.Contains(out, p+"\tharnessed\tclosed\t-") || !strings.Contains(out, r+"\troot\topen\t-") {
		t.Fatalf("list:\n%s", out)
	}
}

func TestAnAgentCannotOpenAPeer(t *testing.T) {
	newWorld(t)
	t.Setenv("C3PO_SESSION", "s1")
	if _, errs, code := harness(t, "peer", "open"); code == 0 || !strings.Contains(errs, "only the operator") {
		t.Fatalf("peer open inside a Session: %d %s", code, errs)
	}
	if n, _ := countWhere("harness_peer", "1"); n != 0 {
		t.Fatal("a peer was recorded")
	}
}

// The launcher asks tesseract which peer its pane is and records it; a
// second open Session of the same peer is refused while its broker answers,
// and closed as abandoned when it does not.
func TestLaunchRecordsThePeerOnce(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	p := openTestPeer(t)
	w.desk.panes = map[string]string{"%7": p, "%8": "unknown"}
	t.Setenv("TMUX_PANE", "%7")
	var out, errb bytes.Buffer
	l := Launcher{Broker: w.broker, Dir: w.repo, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errb}
	if code := l.Launch("claude", []string{"-c", "exit 0"}); code != 0 {
		t.Fatalf("launch: %s", errb.String())
	}
	if n, _ := countWhere("harness_session", "peer_id = "+q(p)+" AND parent_id IS NULL"); n != 1 {
		t.Fatalf("the session did not record peer %s: %s", p, errb.String())
	}

	live := w.session()
	if err := sqlxdb.Exec("UPDATE harness_session SET peer_id = " + q(p) + " WHERE id = " + q(live.ID)); err != nil {
		t.Fatal(err)
	}
	errb.Reset()
	if code := l.Launch("claude", []string{"-c", "exit 0"}); code != 1 || !strings.Contains(errb.String(), "already runs session "+live.ID) {
		t.Fatalf("a second open session of a live peer: %d %s", code, errb.String())
	}
	w.broker.stop(live)
	errb.Reset()
	if code := l.Launch("claude", []string{"-c", "exit 0"}); code != 0 || !strings.Contains(errb.String(), "closed as abandoned") {
		t.Fatalf("a dead session did not give way: %d %s", code, errb.String())
	}
	if n, _ := countWhere("harness_task", "status = 'abandoned' AND id = "+q(live.TaskID)); n != 1 {
		t.Fatal("the dead session's task was not abandoned")
	}

	t.Setenv("TMUX_PANE", "%8")
	errb.Reset()
	if code := l.Launch("claude", []string{"-c", "exit 0"}); code != 0 {
		t.Fatalf("an unknown peer stopped the launch: %s", errb.String())
	}
	if n, _ := countWhere("harness_session", "peer_id IS NULL AND parent_id IS NULL"); n != 1 {
		t.Fatal("a launch in an unknown pane recorded a peer")
	}
}

// Each Session records the harness that opened it; one from another
// version is stale until the operator restarts it.
func TestStaleSessionsPredateTheRunningHarness(t *testing.T) {
	w := newWorld(t)
	cur, p := w.peerSession("abc 1")
	old, _ := w.peerSession("abc 2")
	if n, _ := countWhere("harness_session", "id = "+q(cur.ID)+" AND harness_version = "+q(version.String())); n != 1 {
		t.Fatal("the session did not record the running version")
	}
	if err := sqlxdb.Exec("UPDATE harness_session SET harness_version = '1.0.0+abc' WHERE id = " + q(old.ID)); err != nil {
		t.Fatal(err)
	}
	out, _, code := harness(t, "stale")
	if code != 0 || !strings.Contains(out, old.ID) || strings.Contains(out, cur.ID) || !strings.Contains(out, "1.0.0+abc") {
		t.Fatalf("stale %q", out)
	}
	rows, _ := peerStatuses()
	for _, r := range rows {
		if (r.Session == old.ID) != r.Stale {
			t.Fatalf("status %+v", r)
		}
		if r.Peer == p && r.Version != version.String() {
			t.Fatalf("status version %+v", r)
		}
	}
	if out, _, _ := harness(t, "stale", "--json"); !strings.Contains(out, `"harness_version":"1.0.0+abc"`) {
		t.Fatalf("stale --json %q", out)
	}
}
