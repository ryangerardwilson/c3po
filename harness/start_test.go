package harness

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// startCall is one StartSession the fake desk was asked for.
type startCall struct {
	dir    string
	env    []string
	argv   []string
	attach bool
}

func (d *fakeDesk) PaneSession(pane string) (Place, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if p, ok := d.places[pane]; ok {
		return p, nil
	}
	return Place{}, fmt.Errorf("no live pane %s", pane)
}

func (d *fakeDesk) Manage(session string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.manageErr != nil {
		return d.manageErr
	}
	d.managed = append(d.managed, session)
	for pane, p := range d.places {
		if p.Session == session {
			p.Kind = "work"
			d.places[pane] = p
		}
	}
	return nil
}

func (d *fakeDesk) StampPane(pane string) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	peer := d.stamps[pane]
	if peer == "" {
		return "", fmt.Errorf("pane %s cannot be stamped", pane)
	}
	if d.panes == nil {
		d.panes = map[string]string{}
	}
	d.panes[pane] = peer
	return peer, nil
}

func (d *fakeDesk) StartSession(dir string, env, argv []string, attach bool) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.starts = append(d.starts, startCall{dir, env, argv, attach})
	return filepath.Base(dir), nil
}

// inPane puts the test process in tmux pane %5 of session, which has the
// managed kind given, so Start asks the fake desk about it. The pane's pid
// is this process, as it would be an ancestor of a real launch.
func (w *world) inPane(session, kind string) {
	w.t.Helper()
	w.t.Setenv("TMUX", filepath.Join(w.run, "tmux.sock")+",1,0")
	w.t.Setenv("TMUX_PANE", "%5")
	w.desk.mu.Lock()
	defer w.desk.mu.Unlock()
	w.desk.places = map[string]Place{"%5": {Session: session, Kind: kind, PID: os.Getpid()}}
}

func (w *world) start(dir string, args ...string) (string, string, int) {
	w.t.Helper()
	var out, errb bytes.Buffer
	l := Launcher{Broker: w.broker, Dir: dir, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errb}
	code := l.Start("claude", args)
	return out.String(), errb.String(), code
}

// A bare name in a work tmux session that is not managed has tesseract
// manage it, binds the pane's peer, and runs the agent confined.
func TestABareNameInAWorkSessionManagesItAndConfines(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	w.inPane("abc", "")
	peer := openTestPeer(t)
	w.desk.panes = map[string]string{"%5": peer}
	out, errs, code := w.start(w.repo, "-c", "echo x > a.txt || echo denied; echo \"$C3PO_ACTOR\"")
	if code != 0 || out != "denied\nagent\n" {
		t.Fatalf("exit %d: %q %s", code, out, errs)
	}
	if !slices.Equal(w.desk.managed, []string{"abc"}) || !strings.Contains(errs, "tmux session abc is now a managed session") {
		t.Fatalf("managed %q: %s", w.desk.managed, errs)
	}
	if n, _ := countWhere("harness_session", "peer_id = "+q(peer)+" AND ended_at IS NOT NULL"); n != 1 {
		t.Fatalf("the Session did not run as peer %s: %s", peer, errs)
	}
	if readFile(t, filepath.Join(w.repo, "a.txt")) != "one\n" {
		t.Fatal("the confined agent wrote the repo")
	}
	out, errs, code = w.start(w.repo, "-c", "echo again")
	if code != 0 || out != "again\n" || len(w.desk.managed) != 1 {
		t.Fatalf("a managed session was managed again: %d %q %q %s", code, out, w.desk.managed, errs)
	}
}

// A tmux session manage session refuses is a refusal that names the
// session; nothing starts and nothing is renamed.
func TestASessionThatCannotBeManagedRefusesTheStart(t *testing.T) {
	w := newWorld(t)
	w.inPane("a b", "")
	w.desk.manageErr = errors.New(`a managed session name holds only letters, digits, '-' and '_': "a b"`)
	out, errs, code := w.start(w.repo, "-c", "echo ran")
	if code != 1 || out != "" || !strings.Contains(errs, "tmux session a b cannot be a managed session") {
		t.Fatalf("exit %d: %q %s", code, out, errs)
	}
	if n, _ := countWhere("harness_session", "1 = 1"); n != 0 {
		t.Fatal("a Session was opened")
	}
}

// rootWorld is a world whose test process sits in pane %5 of the root
// session, a pane with no peer yet that tesseract stamps with a root peer
// placed at root 1.
func rootWorld(t *testing.T) (*world, string) {
	w := newWorld(t)
	w.inPane("root", "root")
	peer := openTestPeer(t, "--root")
	w.desk.stamps = map[string]string{"%5": peer}
	w.desk.place("root 1", peer)
	w.broker.Env = append(w.broker.Env, "WAYLAND_DISPLAY=wayland-1", "C3PO_BROKER=/stale", "C3PO_SESSION=stale")
	return w, peer
}

// A bare name in the root session is not confined: it writes the repo,
// keeps Wayland and the operator's environment, gets no sandbox broker,
// and records a Session on the pane's root peer, stamped now, whose
// broker answers whoami and refuses what the agent does itself.
func TestABareNameInTheRootSessionIsUnconfinedAndRecorded(t *testing.T) {
	w, peer := rootWorld(t)
	self := w.broker.Self
	script := "echo x > a.txt && echo wrote; echo \"wayland=$WAYLAND_DISPLAY broker=$C3PO_BROKER session=$C3PO_SESSION\"; " +
		self + " harness whoami; " + self + " harness lease job x; echo \"lease=$?\""
	out, errs, code := w.start(w.repo, "-c", script, "--allow-kernel-gaps")
	if code != 0 {
		t.Fatalf("exit %d: %q %s", code, out, errs)
	}
	if readFile(t, filepath.Join(w.repo, "a.txt")) != "x\n" || !strings.Contains(out, "wrote\n") {
		t.Fatalf("the root agent could not write the repo: %q %s", out, errs)
	}
	if !strings.Contains(out, "wayland=wayland-1 broker= session=\n") {
		t.Fatalf("the root agent's environment: %q", out)
	}
	var rows []struct {
		ID     string `json:"id"`
		Peer   string `json:"peer_id"`
		Parent string `json:"parent_id"`
		Ended  int64  `json:"ended_at"`
	}
	if err := sqlxQuery("SELECT id, COALESCE(peer_id, '') AS peer_id, COALESCE(parent_id, '') AS parent_id, COALESCE(ended_at, 0) AS ended_at FROM harness_session", &rows); err != nil || len(rows) != 1 {
		t.Fatalf("sessions %v %v", rows, err)
	}
	r := rows[0]
	if r.Peer != peer || r.Parent != "" || r.Ended == 0 {
		t.Fatalf("root session %+v, peer %s", r, peer)
	}
	if !strings.Contains(out, "session "+r.ID+", peer "+peer+" at root 1\n") || !strings.Contains(errs, "(root, unconfined)") {
		t.Fatalf("whoami: %q %s", out, errs)
	}
	if !strings.Contains(out, "lease=2\n") || !strings.Contains(errs, "is the operator's root agent, outside the sandbox") {
		t.Fatalf("the root broker took a lease: %q %s", out, errs)
	}
	if n, _ := countWhere("harness_task", "status = 'ended'"); n != 1 {
		t.Fatal("the root Session's Task did not end")
	}
	if n, _ := countWhere("harness_root_request", "1 = 1"); n != 0 {
		t.Fatal("a root start filed a request")
	}
}

// A bare name started by the root agent in its own pane is root again: a
// child root Session of the one running there, unconfined, acting for the
// same peer.
func TestARootAgentsBareNameIsRootAgain(t *testing.T) {
	w, peer := rootWorld(t)
	gate := filepath.Join(t.TempDir(), "gate")
	done := make(chan int, 1)
	go func() {
		_, _, code := w.start(w.repo, "-c", gated("true", gate))
		done <- code
	}()
	waitFor(t, "the outer root Session", func() bool {
		n, _ := countWhere("harness_session", "peer_id = "+q(peer)+" AND ended_at IS NULL")
		return n == 1
	})
	out, errs, code := w.start(w.repo, "-c", "echo y > b.txt && echo inner")
	writeFile(t, gate, "")
	if outer := <-done; code != 0 || outer != 0 || out != "inner\n" || readFile(t, filepath.Join(w.repo, "b.txt")) != "y\n" {
		t.Fatalf("inner %d %q %s, outer %d", code, out, errs, outer)
	}
	if !strings.Contains(errs, "acting for peer "+peer+" at root 1 (root, unconfined)") {
		t.Fatalf("identity: %s", errs)
	}
	if n, _ := countWhere("harness_session", "parent_id IS NOT NULL AND peer_id IS NULL AND parent_id = (SELECT id FROM harness_session WHERE peer_id = "+q(peer)+")"); n != 1 {
		t.Fatal("the inner root agent is not a child of the outer one")
	}
}

// tmux naming the root session is not enough: the pane's process must be
// an ancestor of this one.
func TestARootPaneThisProcessIsNotInIsRefused(t *testing.T) {
	w, _ := rootWorld(t)
	w.desk.places["%5"] = Place{Session: "root", Kind: "root", PID: 1}
	out, errs, code := w.start(w.repo, "-c", "echo ran")
	if code != 1 || out != "" || !strings.Contains(errs, "does not run in that pane") {
		t.Fatalf("exit %d: %q %s", code, out, errs)
	}
	if !descends(os.Getpid()) || descends(1) {
		t.Fatal("descends")
	}
}

// Outside tmux a bare name runs the agent confined in this process, in a
// Session with no peer. tesseract is asked for no session, so nothing is
// started or managed and no session name is left behind.
func TestABareNameOutsideTmuxRunsInThisProcess(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	out, errs, code := w.start(w.repo, "-c", "echo x > a.txt || echo denied; cat b.txt")
	if code != 0 || out != "denied\nb\n" {
		t.Fatalf("exit %d: %q %s", code, out, errs)
	}
	if strings.Contains(errs, "detached managed session") || !strings.Contains(errs, "no peer: it started outside tmux") {
		t.Fatalf("stderr %s", errs)
	}
	w.noSessionMade()
	if n, _ := countWhere("harness_session", "peer_id IS NULL AND ended_at IS NOT NULL"); n != 1 {
		t.Fatal("the agent did not run in its own peerless Session")
	}
	if readFile(t, filepath.Join(w.repo, "a.txt")) != "one\n" {
		t.Fatal("the confined agent wrote the repo")
	}
}

// A pipe outside tmux, as a service runs codex, gets the agent's stdout in
// this process, and no session is made for it.
func TestAPipeOutsideTmuxRunsInThisProcess(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	w.broker.Config.Agents["codex"] = agentConfig{Binary: "/bin/sh"}
	r, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var errb bytes.Buffer
	l := Launcher{Broker: w.broker, Dir: w.repo, Stdin: strings.NewReader(""), Stdout: pw, Stderr: &errb}
	code := l.Start("codex", []string{"-c", `echo '{"dms":[]}'`})
	pw.Close()
	got, _ := io.ReadAll(r)
	if code != 0 || string(got) != "{\"dms\":[]}\n" {
		t.Fatalf("exit %d: %q %s", code, got, errb.String())
	}
	w.noSessionMade()
}

// noSessionMade fails when the start asked tesseract to make or manage a
// session.
func (w *world) noSessionMade() {
	w.t.Helper()
	w.desk.mu.Lock()
	defer w.desk.mu.Unlock()
	if len(w.desk.starts) != 0 || len(w.desk.managed) != 0 {
		w.t.Fatalf("a session was made: starts %+v, managed %q", w.desk.starts, w.desk.managed)
	}
}

// Inside a confined Session a bare name, with a tmux pane in its
// environment, is a confined child: it cannot write its own worktree.
func TestAChildOfAConfinedSessionStaysConfined(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	w.broker.Config.Spawn = Limits{Depth: 1, FanOut: 2, Budget: 2}
	w.broker.Env = append(w.broker.Env, "TMUX_PANE=%5")
	parent := w.session()
	out, code := w.inside(parent, parent.Worktree, w.broker.Self, "claude", "-c", "echo x > a.txt || echo denied; echo child=$C3PO_SESSION")
	if code != 0 || !strings.Contains(out, "denied\n") {
		t.Fatalf("exit %d: %s", code, out)
	}
	var rows []struct {
		ID string `json:"id"`
	}
	if err := sqlxQuery("SELECT id FROM harness_session WHERE parent_id = "+q(parent.ID), &rows); err != nil || len(rows) != 1 || !strings.Contains(out, "child="+rows[0].ID) {
		t.Fatalf("children %v %v: %s", rows, err, out)
	}
}

// The account is selected before the agent's program is looked up, and
// the program is the real one past Omarchy's dispatcher directory.
func TestTheAccountIsSelectedBeforeTheAgentStarts(t *testing.T) {
	w, _ := rootWorld(t)
	accountHome = func(agent string, _ []string) (string, bool) { return "/accounts/" + agent, true }
	dispatchers := filepath.Join(t.TempDir(), accountDispatchers)
	real := t.TempDir()
	writeFile(t, filepath.Join(dispatchers, "claude"), "#!/bin/sh\necho dispatcher\n")
	writeFile(t, filepath.Join(real, "claude"), "#!/bin/sh\necho \"real $CLAUDE_CONFIG_DIR $OMARCHY_AGENT_CLAUDE_HOME $*\"\n")
	for _, f := range []string{filepath.Join(dispatchers, "claude"), filepath.Join(real, "claude")} {
		if err := os.Chmod(f, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	w.broker.Env = setEnv(w.broker.Env, "PATH", dispatchers+":"+real+":"+os.Getenv("PATH"))
	w.broker.Config.Agents = map[string]agentConfig{"claude": {Binary: "claude", PromptArgs: []string{"--p"}}}
	out, errs, code := w.start(w.repo, "hi")
	if code != 0 || out != "real /accounts/claude /accounts/claude --p hi\n" {
		t.Fatalf("exit %d: %q %s", code, out, errs)
	}
	w.broker.Env = setEnv(w.broker.Env, "CLAUDE_CONFIG_DIR", "/mine")
	if env := withAccount("claude", w.broker.Env); envValue(env, "CLAUDE_CONFIG_DIR") != "/mine" {
		t.Fatal("a set account was replaced")
	}
	accountHome = func(string, []string) (string, bool) { return "", true }
	if env := withAccount("codex", nil); envValue(env, "CODEX_HOME") != "" || !slices.Contains(env, "OMARCHY_AGENT_CODEX_HOME=") {
		t.Fatalf("the primary account: %q", env)
	}
}

// An account home is the agent's own state in the sandbox, with its
// settings files locked as the default state's are.
func TestAnAccountHomeIsTheAgentsState(t *testing.T) {
	p, _ := Config{}.Profile("claude", "/h")
	got := accountProfile(p, []string{"CLAUDE_CONFIG_DIR=/acct/a"})
	if !slices.Contains(got.State, "/acct/a") || !slices.Contains(got.Locked, "/acct/a/settings.json") || !slices.Contains(got.Locked, "/h/.claude/settings.json") {
		t.Fatalf("profile %+v", got)
	}
	if same := accountProfile(p, []string{"CLAUDE_CONFIG_DIR=/h/.claude"}); len(same.State) != len(p.State) {
		t.Fatal("the default home was added twice")
	}
	if none := accountProfile(p, nil); len(none.State) != len(p.State) {
		t.Fatal("no account added a state")
	}
}

// A confined agent writes the files of its selected account home, as it
// writes its default state, and cannot rewrite the settings file there.
func TestAConfinedAgentWritesItsAccountHome(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	acct := filepath.Join(t.TempDir(), "accounts", "claude")
	writeFile(t, filepath.Join(acct, "settings.json"), "{}\n")
	writeFile(t, filepath.Join(acct, "history"), "")
	accountHome = func(string, []string) (string, bool) { return acct, true }
	var out, errb bytes.Buffer
	l := Launcher{Broker: w.broker, Dir: w.repo, Stdout: &out, Stderr: &errb}
	code := l.Launch("claude", []string{"-c", "echo h > \"$CLAUDE_CONFIG_DIR/history\" && echo wrote; echo x > \"$CLAUDE_CONFIG_DIR/settings.json\" || echo locked"})
	if code != 0 || out.String() != "wrote\nlocked\n" || readFile(t, filepath.Join(acct, "history")) != "h\n" {
		t.Fatalf("exit %d: %q %s", code, out.String(), errb.String())
	}
}

// The dispatchers c3po writes select the account and run c3po <agent>
// with the arguments; an agent that is not installed gets none.
func TestDispatchersSelectTheAccountAndRunC3po(t *testing.T) {
	bin := t.TempDir()
	writeFile(t, filepath.Join(bin, "claude"), "#!/bin/sh\n")
	writeFile(t, filepath.Join(bin, "omarchy-agent-account-home"), "#!/bin/sh\necho \"/accounts/$1\"\n")
	writeFile(t, filepath.Join(bin, "c3po"), "#!/bin/sh\necho \"$CLAUDE_CONFIG_DIR|$OMARCHY_AGENT_CLAUDE_HOME|$*\"\n")
	for _, f := range []string{"claude", "omarchy-agent-account-home", "c3po"} {
		if err := os.Chmod(filepath.Join(bin, f), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	dir := filepath.Join(t.TempDir(), accountDispatchers)
	wrote, err := WriteDispatchers(dir, filepath.Join(bin, "c3po"), bin)
	if err != nil || !slices.Equal(wrote, []string{"claude"}) {
		t.Fatalf("wrote %q %v", wrote, err)
	}
	script := filepath.Join(dir, "claude")
	if !isShim(script) || !isDispatcher(script) {
		t.Fatal("the launcher could take the dispatcher for claude")
	}
	if got, err := agentBinary("claude", dir+":"+bin); err != nil || got != filepath.Join(bin, "claude") {
		t.Fatalf("agentBinary %q %v", got, err)
	}
	run := func(env ...string) string {
		cmd := exec.Command(script, "--resume", "a b")
		cmd.Env = append([]string{"PATH=" + bin + ":/usr/bin:/bin"}, env...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return string(out)
	}
	if got := run(); got != "/accounts/claude|/accounts/claude|claude --resume a b\n" {
		t.Fatalf("dispatcher ran %q", got)
	}
	if got := run("CLAUDE_CONFIG_DIR=/mine"); got != "/mine||claude --resume a b\n" {
		t.Fatalf("a set account: %q", got)
	}
}

// The desk's placement questions go to this repository's tesseract, never
// to the OCR program of the same name earlier on PATH, which only sees the
// version probe.
func TestTheDeskNeverCallsTheOCRTesseract(t *testing.T) {
	ocr, app := t.TempDir(), t.TempDir()
	log := filepath.Join(t.TempDir(), "calls")
	writeFile(t, filepath.Join(ocr, "tesseract"), "#!/bin/sh\necho \"ocr $*\" >> "+log+"\necho 'Usage: tesseract imagename' >&2\nexit 1\n")
	writeFile(t, filepath.Join(app, "tesseract"), "#!/bin/sh\necho \"app $*\" >> "+log+"\n"+
		"case \"$1 $2\" in\n"+
		"'version '*) echo 2.0.0 ;;\n"+
		"'resolve session') printf 'abc\\twork\\t42\\n' ;;\n"+
		"'start session') printf 'abc-2\\t%%9\\n' ;;\n"+
		"'stamp pane') echo r1 ;;\n"+
		"esac\n")
	for _, f := range []string{filepath.Join(ocr, "tesseract"), filepath.Join(app, "tesseract")} {
		if err := os.Chmod(f, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	d := tesseractDesk{env: []string{"PATH=" + ocr + ":" + app + ":/usr/bin:/bin"}}
	if p, err := d.PaneSession("%5"); err != nil || p != (Place{Session: "abc", Kind: "work", PID: 42}) {
		t.Fatalf("place %+v %v", p, err)
	}
	if err := d.Manage("abc"); err != nil {
		t.Fatal(err)
	}
	if peer, err := d.StampPane("%5"); err != nil || peer != "r1" {
		t.Fatalf("stamp %q %v", peer, err)
	}
	if name, err := d.StartSession("/r/abc", []string{"A=1"}, []string{"c3po", "claude"}, false); err != nil || name != "abc-2" {
		t.Fatalf("start %q %v", name, err)
	}
	calls := readFile(t, log)
	for _, line := range strings.Split(strings.TrimSpace(calls), "\n") {
		if strings.HasPrefix(line, "ocr ") && line != "ocr version" {
			t.Fatalf("the OCR tesseract was called: %q", calls)
		}
	}
	for _, want := range []string{"app resolve session %5", "app manage session abc", "app stamp pane %5", "app start session /r/abc --env A=1 -- c3po claude"} {
		if !strings.Contains(calls, want+"\n") {
			t.Fatalf("missing %q in %q", want, calls)
		}
	}
}
