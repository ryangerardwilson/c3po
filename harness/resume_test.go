package harness

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGrokResumeFlag(t *testing.T) {
	flag, ok, err := grokResumeFlag(nil)
	if err != nil || ok || flag.Rank != 0 {
		t.Fatalf("plain launch %+v %v %v", flag, ok, err)
	}
	flag, ok, err = grokResumeFlag([]string{"--resume"})
	if err != nil || !ok || flag.Rank != 1 {
		t.Fatalf("bare resume %+v %v %v", flag, ok, err)
	}
	flag, ok, err = grokResumeFlag([]string{"-c"})
	if err != nil || !ok || flag.Rank != 1 {
		t.Fatalf("continue %+v %v %v", flag, ok, err)
	}
	flag, ok, err = grokResumeFlag([]string{"--resume=-2"})
	if err != nil || !ok || flag.Rank != 2 {
		t.Fatalf("rank %+v %v %v", flag, ok, err)
	}
	flag, ok, err = grokResumeFlag([]string{"-r", "abc"})
	if err != nil || !ok || flag.ID != "abc" || flag.Title != "abc" {
		t.Fatalf("id %+v %v %v", flag, ok, err)
	}
	if _, _, err := grokResumeFlag([]string{"--resume="}); err == nil {
		t.Fatal("empty resume was accepted")
	}
}

func TestGrokResumeReopensTheSessionWorktree(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	wt := filepath.Join(w.broker.Root, "sessions", "abc123", "worktree")
	if _, err := git(w.repo, "worktree", "add", "--quiet", "-b", "c3po/abc123", wt, "HEAD"); err != nil {
		t.Fatal(err)
	}
	meta := filepath.Join(w.home, ".grok", "agent-host", "sessions", "sess1")
	writeFile(t, filepath.Join(meta, "meta.json"), `{"sessionId":"sess1","title":"Hello","updatedAtMs":10,"isArchived":false,"workspacePaths":["`+wt+`"]}`+"\n")
	script := filepath.Join(t.TempDir(), "grok")
	writeFile(t, script, "#!/bin/sh\npwd\nprintf '%s\\n' \"$@\"\n")
	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}
	w.broker.Config.Agents["grok"] = agentConfig{Binary: script}
	var out, errb bytes.Buffer
	l := Launcher{Broker: w.broker, Dir: w.repo, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errb}
	if code := l.Launch("grok", []string{"--resume", "sess1"}); code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out.String(), errb.String())
	}
	if want := wt + "\n--rules\n" + agentPrompt + "\n--resume\nsess1\n"; out.String() != want {
		t.Fatalf("agent output %q stderr %s", out.String(), errb.String())
	}
	listed, err := git(w.repo, "worktree", "list")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(listed, "worktree") != 1 {
		t.Fatalf("resume opened another worktree:\n%s", listed)
	}
	out.Reset()
	errb.Reset()
	if code := l.Launch("grok", []string{"--resume", "sess1"}); code != 0 {
		t.Fatalf("second resume exit %d\n%s\n%s", code, out.String(), errb.String())
	}
	if !strings.Contains(out.String(), wt) {
		t.Fatalf("second resume output %q stderr %s", out.String(), errb.String())
	}
}

func TestGrokResumeFindsTheCLISummary(t *testing.T) {
	w := newWorld(t)
	wt := filepath.Join(w.broker.Root, "sessions", "abc123", "worktree")
	if _, err := git(w.repo, "worktree", "add", "--quiet", "-b", "c3po/abc123", wt, "HEAD"); err != nil {
		t.Fatal(err)
	}
	id := "01a26436-3e13-7e63-b139-f52573810479"
	summary := filepath.Join(w.home, ".grok", "sessions", "encoded-cwd", id, "summary.json")
	body := `{"info":{"id":"` + id + `","cwd":"` + wt + `"},"generated_title":"QA","updated_at":"2026-12-13T09:15:39.542388530Z","git_root_dir":"` + wt + `/"}` + "\n"
	writeFile(t, summary, body)
	got, ok, err := grokResumeWorktree(w.home, w.broker.Root, w.repo, []string{"--resume", id})
	if err != nil || !ok || got != wt {
		t.Fatalf("resume %q ok %v err %v", got, ok, err)
	}
}

func TestGrokResumeRefusesASessionOutsideTheHarness(t *testing.T) {
	w := newWorld(t)
	meta := filepath.Join(w.home, ".grok", "agent-host", "sessions", "other")
	writeFile(t, filepath.Join(meta, "meta.json"), `{"sessionId":"other","title":"Home","updatedAtMs":10,"isArchived":false,"workspacePaths":["`+w.repo+`"]}`+"\n")
	if _, _, err := grokResumeWorktree(w.home, w.broker.Root, w.repo, []string{"--resume", "other"}); err == nil {
		t.Fatal("a session in the main checkout was accepted")
	}
}

func TestGrokResumeInsideASessionDoesNotSpawn(t *testing.T) {
	w := newWorld(t)
	t.Setenv("C3PO_SESSION", "already")
	t.Setenv("C3PO_BROKER", "/no/such/socket")
	script := filepath.Join(t.TempDir(), "grok")
	writeFile(t, script, "#!/bin/sh\necho ran \"$@\"\n")
	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}
	w.broker.Config.Agents["grok"] = agentConfig{Binary: script}
	var out, errb bytes.Buffer
	l := Launcher{Broker: w.broker, Dir: w.repo, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errb}
	if code := l.Launch("grok", []string{"--resume", "28a65e78"}); code != 0 || strings.TrimSpace(out.String()) != "ran --resume 28a65e78" {
		t.Fatalf("exit %d out %q err %s", code, out.String(), errb.String())
	}
}
