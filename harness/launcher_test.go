package harness

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

const launcherBody = "#!/bin/sh\nexec chromium --auto-open-devtools-for-tabs \"$@\"\n"

// launcherWorld is a world whose Session's worktree holds a corrected
// launcher script, written through the broker as an agent would.
func launcherWorld(t *testing.T) (*world, *Session, string) {
	t.Helper()
	w := newWorld(t)
	s := w.session()
	writeFile(t, filepath.Join(s.Worktree, launcherScript), launcherBody)
	return w, s, filepath.Join(w.home, launcherScript)
}

// The agent types c3po harness launcher. The broker copies the worktree's
// script onto the live one under the operator's home, mode 0755 even over
// an existing file, prints the live path, and records a run Step.
func TestLauncherGoesThroughTheBroker(t *testing.T) {
	needLandlock(t)
	w, s, live := launcherWorld(t)
	writeFile(t, live, "#!/bin/sh\nold\n")
	out, code := w.inside(s, s.Worktree, w.broker.Self, "harness", "launcher")
	if code != 0 || out != live+"\n" {
		t.Fatalf("launcher: %d %q", code, out)
	}
	if got := readFile(t, live); got != launcherBody {
		t.Fatalf("live script: %q", got)
	}
	info, err := os.Stat(live)
	if err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("mode: %v %v", info.Mode(), err)
	}
	checks, err := stepChecks(s.ID, "run")
	if err != nil || len(checks) != 2 || checks[0] != (Check{Name: "launcher", Result: "allowed"}) || checks[1].Result != "passed" {
		t.Fatalf("checks: %+v %v", checks, err)
	}
}

// The live Hypr directory is made when it is missing.
func TestLauncherMakesTheHyprDirectory(t *testing.T) {
	needLandlock(t)
	w, s, live := launcherWorld(t)
	if out, code := w.inside(s, s.Worktree, w.broker.Self, "harness", "launcher"); code != 0 {
		t.Fatalf("launcher: %d %s", code, out)
	}
	if got := readFile(t, live); got != launcherBody {
		t.Fatalf("live script: %q", got)
	}
}

// The sandbox still holds: the agent cannot copy onto the live script.
func TestLauncherStillCannotWriteFromInside(t *testing.T) {
	needLandlock(t)
	w, s, live := launcherWorld(t)
	writeFile(t, live, "#!/bin/sh\nold\n")
	src := filepath.Join(s.Worktree, launcherScript)
	if out, code := w.inside(s, s.Worktree, "cp", src, live); code == 0 {
		t.Fatalf("copied onto the live script: %s", out)
	}
	if got := readFile(t, live); got != "#!/bin/sh\nold\n" {
		t.Fatalf("live script changed: %q", got)
	}
}

// With no script in the worktree the broker refuses, records the refusal,
// and writes nothing.
func TestLauncherWithoutASourceIsRefused(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	s := w.session()
	live := filepath.Join(w.home, launcherScript)
	out, code := w.inside(s, s.Worktree, w.broker.Self, "harness", "launcher")
	if code == 0 || !strings.Contains(out, "no "+launcherScript) {
		t.Fatalf("missing source: %d %s", code, out)
	}
	if _, err := os.Stat(live); !os.IsNotExist(err) {
		t.Fatalf("live script exists: %v", err)
	}
	checks, err := stepChecks(s.ID, "run")
	if err != nil || len(checks) != 1 || checks[0].Result != "refused" {
		t.Fatalf("checks: %+v %v", checks, err)
	}
}

// A symlink in the worktree is not followed as the source.
func TestLauncherRefusesASymlinkSource(t *testing.T) {
	w := newWorld(t)
	s := w.session()
	other := filepath.Join(t.TempDir(), "other.sh")
	writeFile(t, other, "#!/bin/sh\nother\n")
	src := filepath.Join(s.Worktree, launcherScript)
	writeFile(t, src, "")
	if err := os.Remove(src); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, src); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code, err := brokerwire.Call(s.Socket, brokerwire.Request{Op: "launcher", Dir: s.Worktree}, &stdout, &stderr)
	if err != nil || code == 0 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "not a regular file") {
		t.Fatalf("symlink: %d %v %q %q", code, err, stdout.String(), stderr.String())
	}
	if _, err := os.Stat(filepath.Join(w.home, launcherScript)); !os.IsNotExist(err) {
		t.Fatalf("live script exists: %v", err)
	}
}

// A request that names a source is refused and writes nothing.
func TestLauncherRefusesAnotherSource(t *testing.T) {
	_, s, live := launcherWorld(t)
	var stdout, stderr bytes.Buffer
	code, err := brokerwire.Call(s.Socket, brokerwire.Request{Op: "launcher", Args: []string{"/etc/passwd"}, Dir: s.Worktree}, &stdout, &stderr)
	if err != nil || code == 0 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "takes no source") {
		t.Fatalf("other source: %d %v %q %q", code, err, stdout.String(), stderr.String())
	}
	if _, err := os.Stat(live); !os.IsNotExist(err) {
		t.Fatalf("live script exists: %v", err)
	}
}

// Outside a Session there is no broker, and the command says to run it in
// one.
func TestLauncherOutsideASessionFails(t *testing.T) {
	t.Setenv("C3PO_BROKER", "")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"launcher"}, &stdout, &stderr); code != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "run it inside one") {
		t.Fatalf("outside: %d %q %q", code, stdout.String(), stderr.String())
	}
}
