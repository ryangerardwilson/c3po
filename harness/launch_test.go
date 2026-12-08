package harness

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

// Task 1.1: c3po claude opens a Session, runs the agent confined in its
// worktree with its arguments unchanged, passes its exit status through,
// and closes the Session and its Task.
func TestLaunchRunsTheAgentConfined(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	sub := filepath.Join(w.repo, "sub")
	writeFile(t, filepath.Join(sub, "c.txt"), "c\n")
	if _, err := git(w.repo, "add", "-A"); err != nil {
		t.Fatal(err)
	}
	if _, err := git(w.repo, "-c", "commit.gpgsign=false", "commit", "-q", "-m", "sub"); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	l := Launcher{Broker: w.broker, Dir: sub, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errb}
	code := l.Launch("claude", []string{"-c", "pwd; echo x > c.txt || echo denied; echo \"$C3PO_ACTOR\"; exit 3"})
	if code != 3 {
		t.Fatalf("exit %d: %s %s", code, out.String(), errb.String())
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 || !strings.HasSuffix(lines[0], "/worktree/sub") || lines[1] != "denied" || lines[2] != "agent" {
		t.Fatalf("agent output %q (stderr %s)", lines, errb.String())
	}
	if readFile(t, filepath.Join(sub, "c.txt")) != "c\n" {
		t.Fatal("the repo changed")
	}
	if n, _ := countWhere("harness_session", "ended_at IS NULL"); n != 0 {
		t.Fatalf("%d sessions left open", n)
	}
	if n, _ := countWhere("harness_task", "status = 'ended'"); n != 1 {
		t.Fatal("the task did not end")
	}
	if strings.Contains(errb.String(), "bypass") {
		t.Fatalf("a bypass was reported: %s", errb.String())
	}
}

// Outside a git repository the launcher starts nothing.
func TestLaunchNeedsARepository(t *testing.T) {
	w := newWorld(t)
	var out, errb bytes.Buffer
	l := Launcher{Broker: w.broker, Dir: t.TempDir(), Stdout: &out, Stderr: &errb}
	if code := l.Launch("claude", []string{"-c", "echo ran"}); code != 1 || strings.Contains(out.String(), "ran") {
		t.Fatalf("exit %d %s", code, out.String())
	}
}
