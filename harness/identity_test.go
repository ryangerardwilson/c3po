package harness

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
)

// whoami prints the Session, its peer, and the peer's live address.
func TestWhoamiNamesTheSessionAndItsPeer(t *testing.T) {
	w := newWorld(t)
	s, p := w.peerSession("r2d2 1")
	out, errs, code := w.ask(s, "", "whoami")
	if want := "session " + s.ID + ", peer " + p + " at r2d2 1\n"; code != 0 || out != want {
		t.Fatalf("whoami = %q %d %s, want %q", out, code, errs, want)
	}
	if _, _, code := w.ask(s, "", "whoami", "extra"); code != 2 {
		t.Fatal("whoami took an argument")
	}
}

// A Session that started in a pane no managed session held has no peer and
// says why; once the operator manages that session, the next send binds it
// to the pane's peer without a restart.
func TestAPeerlessSessionBindsWhenItSends(t *testing.T) {
	w := newWorld(t)
	_, x := w.peerSession("xyz 1")
	p, _ := w.broker.Config.Profile("claude", w.home)
	s, err := w.broker.open(openSpec{Profile: p, Repo: w.repo, Pane: "%9"})
	if err != nil {
		t.Fatal(err)
	}
	out, _, _ := w.ask(s, "", "whoami")
	if !strings.HasPrefix(out, "session "+s.ID+", no peer: pane %9 is not in a managed session; the operator runs tesseract manage session") {
		t.Fatalf("whoami of a peerless Session: %q", out)
	}
	_, errs, code := w.ask(s, "", "send", "xyz", "1", "report", "--body", "hi")
	if code != 1 || !strings.Contains(errs, "has no peer") || !strings.Contains(errs, "tesseract manage session") || !refusedWith(t, s, "sender") {
		t.Fatalf("a peerless send: %d %s", code, errs)
	}
	if _, errs, code := w.ask(s, "", "inbox"); code != 1 || !strings.Contains(errs, "tesseract manage session") {
		t.Fatalf("a peerless inbox: %d %s", code, errs)
	}

	r := openTestPeer(t)
	w.desk.mu.Lock()
	w.desk.panes = map[string]string{"%9": r}
	w.desk.mu.Unlock()
	w.desk.place("r2d2 1", r)
	if _, errs, code := harness(t, "link", "grant", r, x, "report"); code != 0 {
		t.Fatal(errs)
	}
	out, errs, code = w.ask(s, "", "send", "xyz", "1", "report", "--body", "hi")
	if code != 0 || !strings.Contains(out, "sent report") {
		t.Fatalf("send after manage: %d %s", code, errs)
	}
	if n, _ := countWhere("harness_session", "id = "+q(s.ID)+" AND peer_id = "+q(r)); n != 1 || s.PeerID != r {
		t.Fatal("the Session did not record its peer")
	}
	if out, _, _ := w.ask(s, "", "whoami"); out != "session "+s.ID+", peer "+r+" at r2d2 1\n" {
		t.Fatalf("whoami after binding: %q", out)
	}
	if _, errs, code := w.ask(s, "", "inbox"); code != 0 {
		t.Fatalf("inbox after binding: %s", errs)
	}
}

// A refusal names what is missing and who fixes it, and is still a refused
// message Step.
func TestASendRefusalNamesWhoFixesIt(t *testing.T) {
	w := newWorld(t)
	abc, a := w.peerSession("abc 3")
	_, x := w.peerSession("xyz 1")
	shell := openTestPeer(t)
	w.desk.place("sh 1", shell)
	root := openTestPeer(t, "--root")
	w.desk.place("root 1", root)
	if _, errs, code := harness(t, "link", "grant", a, shell, "report"); code != 0 {
		t.Fatal(errs)
	}
	cases := []struct {
		args  []string
		guard string
		want  string
	}{
		{[]string{"r2d2", "1", "report"}, "address", "session r2d2 is not managed; the operator runs tesseract manage session r2d2"},
		{[]string{"xyz", "5", "report"}, "address", "session xyz has 1 panes, so there is no xyz 5; the agent sends to an address c3po harness links lists"},
		{[]string{"xyz", "1", "report"}, "link", "no link lets abc 3 send xyz 1 a report; the operator runs tesseract grant link abc 3 xyz 1 report"},
		{[]string{"sh", "1", "report"}, "recipient", "sh 1 runs no harness Session, so a message to it is refused, not queued; the operator starts c3po claude, codex, or grok there"},
		{[]string{"root", "1", "report"}, "recipient", "root 1 is a root peer, and no message goes to root; when the operator wants root to act, they say jfdi"},
	}
	for _, c := range cases {
		_, errs, code := w.ask(abc, "", "send", append(c.args, "--body", "hi")...)
		if code != 1 || !strings.Contains(errs, "c3po: send refused: "+c.want) || !refusedWith(t, abc, c.guard) {
			t.Fatalf("send %v: %d %q, want %q refused by %s", c.args, code, errs, c.want, c.guard)
		}
	}
	if _, errs, _ := w.ask(abc, "", "send", "xyz", "1", "report"); !strings.Contains(errs, "the body is empty; the agent sends one") {
		t.Fatalf("an empty body: %s", errs)
	}
	if n, _ := countWhere("harness_message", "1"); n != 0 || x == "" {
		t.Fatal("a refused send stored a message")
	}
}

// links lists only the addresses a send from here would get through, and
// no id.
func TestLinksListsWhatASendWouldUse(t *testing.T) {
	w := newWorld(t)
	abc, a := w.peerSession("abc 3")
	_, x := w.peerSession("xyz 1")
	_, r := w.peerSession("r2d2 10")
	_, r2 := w.peerSession("r2d2 2")
	shell := openTestPeer(t)
	w.desk.place("sh 1", shell)
	for _, g := range [][]string{{a, x, "report"}, {a, r, "task"}, {a, r, "report"}, {a, r2, "report"}, {a, shell, "report"}, {x, a, "task"}} {
		if _, errs, code := harness(t, append([]string{"link", "grant"}, g...)...); code != 0 {
			t.Fatal(errs)
		}
	}
	out, errs, code := w.ask(abc, "", "links")
	if want := "r2d2 2\treport\nr2d2 10\treport, task\nxyz 1\treport\n"; code != 0 || out != want {
		t.Fatalf("links = %q %d %s, want %q", out, code, errs, want)
	}
	for _, id := range []string{a, x, r, shell} {
		if strings.Contains(out, id) {
			t.Fatalf("links shows peer id %s: %q", id, out)
		}
	}
	p, _ := w.broker.Config.Profile("claude", w.home)
	none, err := w.broker.open(openSpec{Profile: p, Repo: w.repo})
	if err != nil {
		t.Fatal(err)
	}
	if out, errs, code := w.ask(none, "", "links"); code != 1 || out != "" || !strings.Contains(errs, "has no peer, so it holds no link") {
		t.Fatalf("links of a peerless Session: %d %q %s", code, out, errs)
	}
}

// The launcher prints the identity line whoami prints and gives the agent
// the harness prompt ahead of its own arguments.
func TestTheLauncherPrintsWhoAndGivesThePrompt(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	peer := openTestPeer(t)
	w.desk.panes = map[string]string{"%7": peer}
	w.desk.place("r2d2 1", peer)
	t.Setenv("TMUX_PANE", "%7")
	script := filepath.Join(t.TempDir(), "claude")
	writeFile(t, script, "#!/bin/sh\nprintf '[%s]\\n' \"$@\"\n")
	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}
	w.broker.Config.Agents["claude"] = agentConfig{Binary: script}
	var out, errb bytes.Buffer
	l := Launcher{Broker: w.broker, Dir: w.repo, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errb}
	if code := l.Launch("claude", []string{"--model", "x"}); code != 0 {
		t.Fatalf("launch: %s", errb.String())
	}
	if !strings.Contains(errb.String(), ", peer "+peer+" at r2d2 1\n") || !strings.HasPrefix(errb.String(), "session ") {
		t.Fatalf("the launcher did not print the identity line: %s", errb.String())
	}
	if want := "[--append-system-prompt]\n[" + agentPrompt + "]\n[--model]\n[x]\n[--permission-mode]\n[default]\n"; out.String() != want {
		t.Fatalf("agent argv %q, want %q", out.String(), want)
	}
	for _, fact := range []string{"reaches only your own subagents", "c3po harness send <session> <position> report|task|ask",
		"A task is not answered by the pane it names", "An ask is how you get that pane's own answer", "c3po harness watch <id>", "c3po harness reply <id>",
		"c3po harness tasks", "an ask to root is refused", "Root cannot be messaged", "c3po harness watch jfdi", "only when the operator says jfdi", "c3po harness intervene",
		"c3po harness land --session <id>", "do not try to lock",
		"land moves the branch the task was cut from, and leaves the checkout on its own branch",
		"c3po harness install [--session <id>]"} {
		if !strings.Contains(agentPrompt, fact) {
			t.Fatalf("the prompt lacks %q", fact)
		}
	}

	errb.Reset()
	out.Reset()
	t.Setenv("TMUX_PANE", "")
	if code := l.Launch("claude", nil); code != 0 || !strings.Contains(errb.String(), ", no peer: it started outside tmux") {
		t.Fatalf("a launch outside tmux: %d %s", code, errb.String())
	}
}

// Each agent takes the prompt its own way; another binary takes it only
// through prompt_args.
func TestPromptArgsPerAgent(t *testing.T) {
	var cfg Config
	for name, flag := range map[string]string{"claude": "--append-system-prompt", "codex": "-c", "grok": "--rules"} {
		p, _ := cfg.Profile(name, "/home/x")
		if len(p.PromptArgs) == 0 || p.PromptArgs[0] != flag {
			t.Fatalf("%s prompt args %v", name, p.PromptArgs)
		}
	}
	p, _ := cfg.Profile("codex", "/home/x")
	key, value, _ := strings.Cut(withPrompt(p.PromptArgs, agentPrompt)[1], "=")
	var v map[string]string
	if _, err := toml.Decode(key+" = "+value, &v); err != nil || v["developer_instructions"] != agentPrompt {
		t.Fatalf("codex developer_instructions does not parse back: %v", err)
	}
	cfg.Agents = map[string]agentConfig{"claude": {Binary: "/bin/sh"}, "grok": {Binary: "/bin/sh", PromptArgs: []string{"--x", "{prompt}"}}}
	if p, _ := cfg.Profile("claude", "/home/x"); p.PromptArgs != nil {
		t.Fatalf("another binary got the claude flags: %v", p.PromptArgs)
	}
	if p, _ := cfg.Profile("grok", "/home/x"); strings.Join(p.PromptArgs, " ") != "--x {prompt}" {
		t.Fatalf("prompt_args not used: %v", p.PromptArgs)
	}
}

// A root agent the operator starts is told what root is, that other root
// peers may exist, and that send does not reach it.
func TestARootAgentIsToldWhatRootIs(t *testing.T) {
	for _, run := range []RootRun{{}, {Request: 3, Mode: "jfdi", Kind: "jfdi", Want: "fix it"}} {
		got := rootPrompt(run, "abc 3")
		for _, fact := range []string{"Root is the operator's own agent", "Other root peers may be running", "Nothing reaches you with c3po harness send"} {
			if !strings.Contains(got, fact) {
				t.Fatalf("root prompt %q lacks %q", got, fact)
			}
		}
	}
}
