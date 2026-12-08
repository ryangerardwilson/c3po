package harness

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

// fakeTesseract is the tesseract on the broker's PATH. It prints what it
// was given and where it runs, makes the desktop record's runtime
// directory, and writes the live Hypr files under $HOME, as apply desktop
// does. unregister exits 5.
const fakeTesseract = `#!/bin/sh
echo "fake tesseract $*"
echo "home=$HOME ssh=${SSH_AUTH_SOCK:-none} broker=${C3PO_BROKER:-none}"
[ "$1" = unregister ] && exit 5
mkdir -p "$XDG_RUNTIME_DIR/tesseract-desktop" || exit 3
printf 'o.rebind\n' > "$HOME/.config/hypr/tesseract.lua" || exit 4
printf 'guard\n' >> "$HOME/.config/hypr/hyprland.lua" || exit 4
`

// tesseractWorld is a world whose broker has a fake tesseract on PATH, the
// operator's XDG_RUNTIME_DIR, and a live hyprland.lua under its home.
func tesseractWorld(t *testing.T) (*world, string) {
	t.Helper()
	w := newWorld(t)
	bin := t.TempDir()
	fake := filepath.Join(bin, "tesseract")
	if err := os.WriteFile(fake, []byte(fakeTesseract), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(w.home, ".config", "hypr", "hyprland.lua"), "-- main\n")
	for i, kv := range w.broker.Env {
		if strings.HasPrefix(kv, "PATH=") {
			w.broker.Env[i] = "PATH=" + bin + ":" + strings.TrimPrefix(kv, "PATH=")
		}
	}
	w.broker.Env = append(w.broker.Env, "XDG_RUNTIME_DIR="+w.run)
	return w, fake
}

// The agent types tesseract apply desktop. The broker runs it outside the
// sandbox with the operator's HOME, runtime directory, and SSH agent, so
// the live Hypr files and the record directory are written, not the
// Session's worktree, and the request is a run Step.
func TestTesseractDesktopGoesThroughTheBroker(t *testing.T) {
	needLandlock(t)
	w, _ := tesseractWorld(t)
	s := w.session()
	out, code := w.inside(s, s.Worktree, "sh", "-c", "tesseract apply desktop")
	if code != 0 {
		t.Fatalf("apply desktop: %d %s", code, out)
	}
	sock := filepath.Join(w.run, "ssh-agent.sock")
	for _, want := range []string{"fake tesseract apply desktop", "home=" + w.home, "ssh=" + sock, "broker=none"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output lacks %q: %s", want, out)
		}
	}
	hypr := filepath.Join(w.home, ".config", "hypr")
	if got := readFile(t, filepath.Join(hypr, "hyprland.lua")); got != "-- main\nguard\n" {
		t.Fatalf("hyprland.lua: %q", got)
	}
	if got := readFile(t, filepath.Join(hypr, "tesseract.lua")); got != "o.rebind\n" {
		t.Fatalf("tesseract.lua: %q", got)
	}
	if _, err := os.Stat(filepath.Join(w.run, "tesseract-desktop")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(s.Worktree, ".config")); err == nil {
		t.Fatal("the broker wrote the Session's worktree")
	}
	checks, err := stepChecks(s.ID, "run")
	if err != nil {
		t.Fatal(err)
	}
	if len(checks) != 2 || checks[0] != (Check{Name: "tesseract", Result: "allowed"}) || checks[1].Result != "passed" {
		t.Fatalf("checks: %+v", checks)
	}
}

// The sandbox still holds: the agent cannot write the live Hypr files,
// cannot make the record's runtime directory, and has no SSH agent, so the
// real binary run directly fails.
func TestTesseractStillCannotWriteFromInside(t *testing.T) {
	needLandlock(t)
	w, fake := tesseractWorld(t)
	s := w.session()
	live := filepath.Join(w.home, ".config", "hypr", "hyprland.lua")
	if out, code := w.inside(s, s.Worktree, "sh", "-c", "echo x >> "+live); code == 0 {
		t.Fatalf("wrote the live hyprland.lua: %s", out)
	}
	out, code := w.inside(s, s.Worktree, fake, "apply", "desktop")
	if code != 3 || !strings.Contains(out, "ssh=none") {
		t.Fatalf("the direct binary: %d %s", code, out)
	}
	if got := readFile(t, live); got != "-- main\n" {
		t.Fatalf("hyprland.lua changed: %q", got)
	}
}

// A tesseract command that is not a desktop command runs inside the
// sandbox and is not a Step.
func TestOtherTesseractCommandsStayInside(t *testing.T) {
	needLandlock(t)
	w, _ := tesseractWorld(t)
	s := w.session()
	out, code := w.inside(s, s.Worktree, "sh", "-c", "tesseract space list")
	if code != 3 || !strings.Contains(out, "fake tesseract space list") || !strings.Contains(out, "broker="+s.Socket) || !strings.Contains(out, "ssh=none") {
		t.Fatalf("space list: %d %s", code, out)
	}
	if n, err := countWhere("harness_step", "session_id = "+q(s.ID)); err != nil || n != 0 {
		t.Fatalf("steps: %d %v", n, err)
	}
}

// The broker returns tesseract's exit status and records it.
func TestTesseractExitStatusComesBack(t *testing.T) {
	needLandlock(t)
	w, _ := tesseractWorld(t)
	s := w.session()
	out, code := w.inside(s, s.Worktree, "sh", "-c", "tesseract unregister bind 'SUPER + B'")
	if code != 5 || !strings.Contains(out, "fake tesseract unregister bind SUPER + B") {
		t.Fatalf("unregister: %d %s", code, out)
	}
	checks, err := stepChecks(s.ID, "run")
	if err != nil {
		t.Fatal(err)
	}
	if len(checks) != 2 || checks[1] != (Check{Name: "exit", Result: "failed", Detail: "exit 5"}) {
		t.Fatalf("checks: %+v", checks)
	}
}

// Without a broker a desktop command is refused and tesseract does not run.
func TestTesseractDesktopWithoutABrokerIsRefused(t *testing.T) {
	needLandlock(t)
	w, _ := tesseractWorld(t)
	s := w.session()
	out, code := w.inside(s, s.Worktree, "sh", "-c", "env -u C3PO_BROKER tesseract apply desktop")
	if code != 1 || !strings.Contains(out, "needs the harness broker") || strings.Contains(out, "fake tesseract") {
		t.Fatalf("no broker: %d %s", code, out)
	}
}

// A request for any other tesseract command is refused by the broker and
// recorded as a refused Step.
func TestTheBrokerRefusesOtherTesseractCommands(t *testing.T) {
	w, _ := tesseractWorld(t)
	s := w.session()
	var stdout, stderr bytes.Buffer
	code, err := brokerwire.Call(s.Socket, brokerwire.Request{Op: "tesseract", Args: []string{"space", "list"}, Dir: s.Worktree}, &stdout, &stderr)
	if err != nil || code != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "not a desktop command") {
		t.Fatalf("refusal: %d %v %q %q", code, err, stdout.String(), stderr.String())
	}
	checks, err := stepChecks(s.ID, "run")
	if err != nil || len(checks) != 1 || checks[0].Result != "refused" {
		t.Fatalf("checks: %+v %v", checks, err)
	}
}

func TestDesktopCommands(t *testing.T) {
	for argv, want := range map[string]bool{
		"set theme ember": true, "register bind SUPER+E nautilus": true, "unregister plugin x": true,
		"list desktop": true, "apply desktop": true, "snapshot desktop": true, "restore desktop": true,
		"apply": false, "list spaces": false, "restore": false, "space list": false, "km apply": false, "": false,
	} {
		if got := desktopCommand(strings.Fields(argv)); got != want {
			t.Errorf("%q: %v, want %v", argv, got, want)
		}
	}
}
