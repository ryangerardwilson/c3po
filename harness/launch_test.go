package harness

import (
	"bytes"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ryangerardwilson/c3po/harness/internal/landlock"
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

// A kernel with Landlock gaps refuses a launch unless the operator passed
// --allow-kernel-gaps; no gaps never refuses.
func TestKernelGapsRefuseALaunch(t *testing.T) {
	gap := []string{"this kernel's Landlock cannot refuse a connection to a pathname UNIX socket"}
	for _, c := range []struct {
		gaps   []string
		allow  bool
		refuse bool
	}{{gap, false, true}, {gap, true, false}, {nil, false, false}, {nil, true, false}} {
		if got := refuseForGaps(c.gaps, c.allow); got != c.refuse {
			t.Errorf("refuseForGaps(%q, %v) = %v", c.gaps, c.allow, got)
		}
	}
	args, allow := stripAllowKernelGaps([]string{"--resume", "--allow-kernel-gaps", "s1"})
	if !allow || !slices.Equal(args, []string{"--resume", "s1"}) {
		t.Fatalf("strip: %q %v", args, allow)
	}
	if args, allow := stripAllowKernelGaps([]string{"-c", "x"}); allow || !slices.Equal(args, []string{"-c", "x"}) {
		t.Fatalf("strip without the flag: %q %v", args, allow)
	}
}

// What c3po harness gaps prints for this kernel: an empty list does not
// refuse, so c3po grok with no flag starts as before; a non-empty list
// refuses without --allow-kernel-gaps.
func TestThisKernelsGapsDecideTheLaunch(t *testing.T) {
	gaps := landlock.Gaps()
	t.Logf("landlock abi %d, gaps %q", landlock.ABI(), gaps)
	if refuseForGaps(gaps, false) != (len(gaps) > 0) || refuseForGaps(gaps, true) {
		t.Fatalf("gaps %q", gaps)
	}
}

// With --allow-kernel-gaps the agent starts, on any kernel, and does not
// see the flag; the broker carries it to c3po __confine.
func TestTheLaunchHonoursAllowKernelGaps(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	var out, errb bytes.Buffer
	l := Launcher{Broker: w.broker, Dir: w.repo, Stdout: &out, Stderr: &errb}
	code := l.Launch("claude", []string{"-c", "echo \"args=$*\"", "sh", "--allow-kernel-gaps"})
	if code != 0 || !strings.Contains(out.String(), "args=\n") || strings.Contains(out.String(), "allow-kernel-gaps") || !w.broker.AllowKernelGaps {
		t.Fatalf("launch %d: %q %q", code, out.String(), errb.String())
	}
}
