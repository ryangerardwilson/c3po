package harness

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// forkPeer opens a peer and an open, listening Session of agent for it at
// the address "abc <position>".
func forkPeer(t *testing.T, w *world, agent string, position int) *Session {
	t.Helper()
	peer, err := openPeer("harnessed")
	if err != nil {
		t.Fatal(err)
	}
	p, _ := w.broker.Config.Profile(agent, w.home)
	s, err := w.broker.open(openSpec{Profile: p, Repo: w.repo, Peer: peer})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.broker.listen(s); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.broker.stop(s) })
	w.desk.addresses = map[string]string{"abc " + itoa(position): peer}
	return s
}

// A missing or extra word, a position that is not a positive number, and
// root are refused before anything is asked.
func TestForkAddress(t *testing.T) {
	for _, args := range [][]string{{"abc"}, {"abc", "1", "2"}, {"abc", "x"}, {"abc", "0"}, {"root", "1"}} {
		if _, _, why := forkAddress(args); why == "" {
			t.Fatalf("%v was allowed", args)
		}
	}
	if name, position, why := forkAddress([]string{"genie", "1"}); name != "genie" || position != 1 || why != "" {
		t.Fatalf("genie 1: %s %d %s", name, position, why)
	}
}

// Inside a Session c3po fork prints one line and starts nothing.
func TestForkRefusesInsideASession(t *testing.T) {
	t.Setenv("C3PO_SESSION", "s1")
	var out, errb bytes.Buffer
	if code := Fork([]string{"abc", "1"}, &out, &errb); code != 1 || strings.Count(errb.String(), "\n") != 1 || !strings.Contains(errb.String(), "shell pane") {
		t.Fatalf("%d %q", code, errb.String())
	}
}

// An address tesseract cannot resolve, and a peer with no open Session,
// have no agent to fork.
func TestForkRefusesAnAddressWithNoAgent(t *testing.T) {
	w := newWorld(t)
	if _, err := w.broker.forkSource("abc", 1); err == nil {
		t.Fatal("an unresolved address was forked")
	}
	peer, err := openPeer("harnessed")
	if err != nil {
		t.Fatal(err)
	}
	w.desk.addresses = map[string]string{"abc 1": peer}
	if _, err := w.broker.forkSource("abc", 1); err == nil || !strings.Contains(err.Error(), "has no open agent session") {
		t.Fatalf("a peer with no Session: %v", err)
	}
	t.Setenv("TMUX", "")
	var errb bytes.Buffer
	l := Launcher{Broker: w.broker, Stderr: &errb, Stdout: &errb}
	if code := l.Fork([]string{"abc", "1"}); code != 1 || !strings.Contains(errb.String(), "not a tmux pane") {
		t.Fatalf("outside tmux: %d %s", code, errb.String())
	}
}

// A Grok fork resumes the source conversation with --fork-session, and
// the launch it makes opens a new worktree instead of adopting the
// source's, which is in use and would refuse a plain resume.
func TestAGrokForkDoesNotTakeTheSourceWorktree(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	bin := filepath.Join(t.TempDir(), "grok")
	writeFile(t, bin, "#!/bin/sh\necho \"forked $* in $(pwd -P)\"\n")
	if err := os.Chmod(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	w.broker.Config.Agents["grok"] = agentConfig{Binary: bin, PromptArgs: []string{"--rules", "{prompt}"}}
	src := forkPeer(t, w, "grok", 1)
	summary := `{"info":{"id":"g-1","cwd":"` + src.Worktree + `"},"generated_title":"t","updated_at":"2026-12-16T00:00:00Z"}`
	writeFile(t, filepath.Join(w.home, ".grok", "sessions", "ws", "g-1", "summary.json"), summary)
	start, err := w.broker.forkSource("abc", 1)
	if err != nil {
		t.Fatal(err)
	}
	if start.agent != "grok" || !slices.Equal(start.args, []string{"--resume", "g-1", "--fork-session"}) || start.repo != w.repo {
		t.Fatalf("start %+v", start)
	}
	if _, _, err := grokResumeWorktree(w.home, w.broker.Root, w.repo, []string{"--resume", "g-1"}); err == nil || !strings.Contains(err.Error(), "still in use") {
		t.Fatalf("a plain resume of the source: %v", err)
	}
	var out, errb bytes.Buffer
	l := Launcher{Broker: w.broker, Dir: start.repo, Stdout: &out, Stderr: &errb}
	if code := l.Launch(start.agent, start.args); code != 0 {
		t.Fatalf("launch %d: %s %s", code, out.String(), errb.String())
	}
	var rows []struct {
		Worktree string `json:"worktree"`
	}
	if err := sqlxQuery("SELECT worktree FROM harness_session WHERE id <> "+q(src.ID), &rows); err != nil || len(rows) != 1 || rows[0].Worktree == src.Worktree {
		t.Fatalf("fork sessions %+v %v", rows, err)
	}
	wt, _ := filepath.EvalSymlinks(rows[0].Worktree)
	if !strings.Contains(out.String(), "--resume g-1 --fork-session in "+wt) {
		t.Fatalf("grok ran %q", out.String())
	}
}

// A Claude fork names the newest transcript of the source worktree and
// copies it into the fork's project directory; a Codex fork names the
// newest rollout whose cwd is in the source worktree.
func TestClaudeAndCodexForkArguments(t *testing.T) {
	w := newWorld(t)
	src := forkPeer(t, w, "claude", 1)
	project := claudeProject(filepath.Join(w.home, ".claude"), src.Worktree)
	writeFile(t, filepath.Join(project, "c-1.jsonl"), "{\"a\":1}\n")
	start, err := w.broker.forkSource("abc", 1)
	if err != nil {
		t.Fatal(err)
	}
	if start.agent != "claude" || !slices.Equal(start.args, []string{"--resume", "c-1", "--fork-session"}) {
		t.Fatalf("claude start %+v", start)
	}
	dir := filepath.Join(t.TempDir(), "new.worktree")
	if err := start.prepare(dir); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(claudeProject(filepath.Join(w.home, ".claude"), dir), "c-1.jsonl")); got != "{\"a\":1}\n" {
		t.Fatalf("copied %q", got)
	}
	if !strings.HasSuffix(claudeProject("/c", "/home/u/.local/x_y"), "/projects/-home-u--local-x-y") {
		t.Fatal(claudeProject("/c", "/home/u/.local/x_y"))
	}
	codex := filepath.Join(w.home, ".codex", "sessions", "2026", "12", "16")
	writeFile(t, filepath.Join(codex, "rollout-a.jsonl"), `{"type":"session_meta","payload":{"id":"x-1","cwd":"/elsewhere"}}`+"\n")
	writeFile(t, filepath.Join(codex, "rollout-b.jsonl"), `{"type":"session_meta","payload":{"id":"x-2","cwd":"`+filepath.Join(src.Worktree, "sub")+`"}}`+"\n")
	start, err = w.broker.forkOf("codex", w.repo, src.Worktree)
	if err != nil || !slices.Equal(start.args, []string{"fork", "x-2"}) {
		t.Fatalf("codex start %+v %v", start, err)
	}
	if _, err := w.broker.forkOf("codex", w.repo, filepath.Join(t.TempDir(), "none")); err == nil {
		t.Fatal("a worktree with no conversation was forked")
	}
}
