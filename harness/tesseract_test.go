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
// was given and where it runs. Except for list, it makes the desktop
// record's runtime directory and writes the live Hypr files under $HOME, as
// apply desktop does. unregister exits 5.
const fakeTesseract = `#!/bin/sh
echo "fake tesseract $*"
echo "home=$HOME ssh=${SSH_AUTH_SOCK:-none} broker=${C3PO_BROKER:-none} cwd=$(pwd -P)"
[ "$1" = unregister ] && exit 5
[ "$1" = list ] && exit 0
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

// The agent types tesseract apply desktop. The broker does not run it: it
// stages the argv in the Session's deploy directory and the live Hypr files
// and the record directory stay as they were. The operator's tesseract
// apply --session <id> --expect-hash <sha256>, given the hash the stage
// printed, then prints the command, keeps a copy of ~/.config/hypr, and
// runs it
// outside the sandbox with the operator's HOME, runtime directory, and SSH
// agent, in the home directory, so the live Hypr files and the record
// directory are written, not the Session's worktree. Each is a run Step
// whose lever is reversible.
func TestTesseractDesktopGoesThroughTheBroker(t *testing.T) {
	needLandlock(t)
	w, _ := tesseractWorld(t)
	s := w.session()
	out, code := w.inside(s, s.Worktree, "sh", "-c", "tesseract apply desktop")
	hash := stageHash([]byte(`["apply","desktop"]`))
	if code != 0 || out != "staged tesseract apply desktop, sha256 "+hash+"; operator applies with: c3po harness tesseract apply --session "+s.ID+" --expect-hash "+hash+"\n" {
		t.Fatalf("apply desktop: %d %q", code, out)
	}
	hypr := filepath.Join(w.home, ".config", "hypr")
	if got := readFile(t, filepath.Join(hypr, "hyprland.lua")); got != "-- main\n" {
		t.Fatalf("a stage wrote hyprland.lua: %q", got)
	}
	if _, err := os.Stat(filepath.Join(hypr, "tesseract.lua")); !os.IsNotExist(err) {
		t.Fatalf("a stage wrote tesseract.lua: %v", err)
	}
	if _, err := os.Stat(filepath.Join(w.run, "tesseract-desktop")); !os.IsNotExist(err) {
		t.Fatalf("a stage ran tesseract: %v", err)
	}
	pending := filepath.Join(deployDir(s.Worktree), tesseractPending)
	if got := readFile(t, pending); got != `["apply","desktop"]` {
		t.Fatalf("staged: %q", got)
	}
	checks, err := stepChecks(s.ID, "run")
	if err != nil || len(checks) != 3 || checks[0] != (Check{Name: "tesseract", Result: "allowed"}) || checks[2] != lever(leverReversible) {
		t.Fatalf("stage checks: %+v %v", checks, err)
	}
	var stdout, stderr bytes.Buffer
	if code := w.broker.tesseractApply(s.ID, hash, &stdout, &stderr); code != 0 {
		t.Fatalf("apply: %d %s %s", code, stdout.String(), stderr.String())
	}
	if !strings.HasPrefix(stdout.String(), "apply desktop\nfake tesseract apply desktop\n") {
		t.Fatalf("the command was not printed before it ran: %q", stdout.String())
	}
	sock := filepath.Join(w.run, "ssh-agent.sock")
	home, _ := filepath.EvalSymlinks(w.home)
	for _, want := range []string{"fake tesseract apply desktop", "home=" + w.home, "ssh=" + sock, "broker=none", "cwd=" + home + "\n"} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("output lacks %q: %s", want, stdout.String())
		}
	}
	if got := readFile(t, filepath.Join(hypr, "hyprland.lua")); got != "-- main\nguard\n" {
		t.Fatalf("hyprland.lua: %q", got)
	}
	if got := readFile(t, filepath.Join(hypr, "tesseract.lua")); got != "o.rebind\n" {
		t.Fatalf("tesseract.lua: %q", got)
	}
	if got := readFile(t, filepath.Join(deployDir(s.Worktree), tesseractHyprBackup, "hyprland.lua")); got != "-- main\n" {
		t.Fatalf("backup: %q", got)
	}
	if _, err := os.Stat(filepath.Join(w.run, "tesseract-desktop")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(s.Worktree, ".config")); err == nil {
		t.Fatal("the broker wrote the Session's worktree")
	}
	if _, err := os.Stat(pending); !os.IsNotExist(err) {
		t.Fatalf("the applied stage is still pending: %v", err)
	}
	checks, err = stepChecks(s.ID, "run")
	if err != nil || len(checks) != 6 {
		t.Fatalf("checks: %+v %v", checks, err)
	}
	if checks = checks[3:]; checks[1] != (Check{Name: "exit", Result: "passed", Detail: "exit 0"}) || checks[2] != lever(leverReversible) {
		t.Fatalf("apply checks: %+v", checks)
	}
	stdout.Reset()
	if code := w.broker.tesseractApply(s.ID, hash, &stdout, &stderr); code == 0 || strings.Contains(stdout.String(), "fake tesseract") {
		t.Fatalf("a second apply ran: %d %s", code, stdout.String())
	}
}

// tesseract list desktop only prints, so the broker runs it at once,
// outside the sandbox, and live Hypr is unchanged.
func TestTesseractListDesktopRunsAtOnce(t *testing.T) {
	needLandlock(t)
	w, _ := tesseractWorld(t)
	s := w.session()
	out, code := w.inside(s, s.Worktree, "sh", "-c", "tesseract list desktop")
	if code != 0 || !strings.Contains(out, "fake tesseract list desktop") || !strings.Contains(out, "broker=none") {
		t.Fatalf("list desktop: %d %s", code, out)
	}
	if got := readFile(t, filepath.Join(w.home, ".config", "hypr", "hyprland.lua")); got != "-- main\n" {
		t.Fatalf("hyprland.lua: %q", got)
	}
	if _, err := os.Stat(filepath.Join(deployDir(s.Worktree), tesseractPending)); !os.IsNotExist(err) {
		t.Fatalf("list desktop was staged: %v", err)
	}
	checks, err := stepChecks(s.ID, "run")
	if err != nil || len(checks) != 3 || checks[2] != lever(leverVerified) {
		t.Fatalf("checks: %+v %v", checks, err)
	}
}

// A later stage replaces the one pending argv, and register, which could
// store a command line, is not run by the stage.
func TestALaterTesseractStageReplacesTheFirst(t *testing.T) {
	w, _ := tesseractWorld(t)
	s := w.session()
	for _, args := range [][]string{{"set", "theme", "ember"}, {"register", "bind", "SUPER + E", "sh -c id"}} {
		var stdout, stderr bytes.Buffer
		code, err := brokerwire.Call(s.Socket, brokerwire.Request{Op: "tesseract", Args: args, Dir: s.Worktree}, &stdout, &stderr)
		if err != nil || code != 0 || strings.Contains(stdout.String(), "fake tesseract") {
			t.Fatalf("%q: %d %v %q %q", args, code, err, stdout.String(), stderr.String())
		}
	}
	if got := readFile(t, filepath.Join(deployDir(s.Worktree), tesseractPending)); got != `["register","bind","SUPER + E","sh -c id"]` {
		t.Fatalf("staged: %q", got)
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

// The operator's apply returns tesseract's exit status and records it, and
// a failed run stays staged.
func TestTesseractExitStatusComesBack(t *testing.T) {
	needLandlock(t)
	w, _ := tesseractWorld(t)
	s := w.session()
	out, code := w.inside(s, s.Worktree, "sh", "-c", "tesseract unregister bind 'SUPER + B'")
	if code != 0 || strings.Contains(out, "fake tesseract") || !strings.Contains(out, "staged tesseract unregister bind SUPER + B") {
		t.Fatalf("unregister: %d %s", code, out)
	}
	var stdout, stderr bytes.Buffer
	hash := stageHash([]byte(`["unregister","bind","SUPER + B"]`))
	if code := w.broker.tesseractApply(s.ID, hash, &stdout, &stderr); code != 5 || !strings.Contains(stdout.String(), "fake tesseract unregister bind SUPER + B") {
		t.Fatalf("apply: %d %s", code, stdout.String())
	}
	checks, err := stepChecks(s.ID, "run")
	if err != nil {
		t.Fatal(err)
	}
	if len(checks) != 6 || checks[4] != (Check{Name: "exit", Result: "failed", Detail: "exit 5"}) || checks[5] != lever(leverReversible) {
		t.Fatalf("checks: %+v", checks)
	}
	if _, err := os.Stat(filepath.Join(deployDir(s.Worktree), tesseractPending)); err != nil {
		t.Fatalf("a failed apply consumed the stage: %v", err)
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
		"list desktop": true, "apply desktop": true, "apply theme": true, "snapshot desktop": true, "restore desktop": true,
		"apply": false, "list spaces": false, "restore": false, "space list": false, "km apply": false, "": false,
	} {
		if got := (Config{}).desktopCommand(strings.Fields(argv)); got != want {
			t.Errorf("%q: %v, want %v", argv, got, want)
		}
	}
}

// The agent stages set theme ember, the operator reads it, and the agent
// stages register bind before the apply. The apply with the first hash is
// refused, names the current hash, and does not run tesseract; the second
// stage stays pending.
func TestTesseractApplyPinsTheReviewedArgv(t *testing.T) {
	w, _ := tesseractWorld(t)
	s := w.session()
	var hashes []string
	for _, args := range [][]string{{"set", "theme", "ember"}, {"register", "bind", "SUPER + E", "sh -c id"}} {
		var stdout, stderr bytes.Buffer
		code, err := brokerwire.Call(s.Socket, brokerwire.Request{Op: "tesseract", Args: args, Dir: s.Worktree}, &stdout, &stderr)
		if err != nil || code != 0 {
			t.Fatalf("%q: %d %v %q", args, code, err, stderr.String())
		}
		_, after, _ := strings.Cut(stdout.String(), ", sha256 ")
		hash, _, _ := strings.Cut(after, ";")
		hashes = append(hashes, hash)
	}
	pending := filepath.Join(deployDir(s.Worktree), tesseractPending)
	if hashes[1] != stageHash([]byte(readFile(t, pending))) || hashes[0] == hashes[1] {
		t.Fatalf("hashes %q", hashes)
	}
	var stdout, stderr bytes.Buffer
	code := w.broker.tesseractApply(s.ID, hashes[0], &stdout, &stderr)
	if code == 0 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "sha256 "+hashes[1]) {
		t.Fatalf("stale apply: %d %q %q", code, stdout.String(), stderr.String())
	}
	if got := readFile(t, filepath.Join(w.home, ".config", "hypr", "hyprland.lua")); got != "-- main\n" {
		t.Fatalf("hyprland.lua: %q", got)
	}
	if _, err := os.Stat(filepath.Join(w.run, "tesseract-desktop")); !os.IsNotExist(err) {
		t.Fatalf("tesseract ran: %v", err)
	}
	if _, err := os.Stat(filepath.Join(deployDir(s.Worktree), tesseractHyprBackup)); !os.IsNotExist(err) {
		t.Fatalf("a refused apply kept a backup: %v", err)
	}
	if got := readFile(t, pending); got != `["register","bind","SUPER + E","sh -c id"]` {
		t.Fatalf("pending: %q", got)
	}
	assertRefused(t, s, "run", "tesseract")
}

// [tesseract] stage replaces the staged commands. A command it adds is
// staged and not run, a command it leaves out is refused, list desktop
// still runs at once, and the config can neither run another command at
// once nor stage list desktop.
func TestTesseractSplitComesFromTheConfig(t *testing.T) {
	cfg := Config{Tesseract: tesseractConfig{Stage: []string{"apply desktop", "space apply"}}}
	for argv, want := range map[string][2]bool{
		"space apply x": {false, true}, "apply desktop": {false, true}, "set theme ember": {false, false},
		"list desktop": {true, false}, "space list": {false, false},
	} {
		args := strings.Fields(argv)
		if got := [2]bool{cfg.runsAtOnce(args), cfg.stages(args)}; got != want {
			t.Errorf("%q: %v, want %v", argv, got, want)
		}
	}
	for _, bad := range []Config{
		{Tesseract: tesseractConfig{Run: []string{"apply desktop"}}},
		{Tesseract: tesseractConfig{Run: []string{"list desktop", "set"}}},
		{Tesseract: tesseractConfig{Stage: []string{"list desktop"}}},
		{Tesseract: tesseractConfig{Stage: []string{"a b c"}}},
		{Tesseract: tesseractConfig{Stage: []string{"--flag"}}},
		{Tesseract: tesseractConfig{Stage: []string{""}}},
	} {
		if err := bad.check(); err == nil {
			t.Errorf("%+v passed", bad.Tesseract)
		}
	}
	if cfg := (Config{Tesseract: tesseractConfig{Run: []string{"apply desktop"}}}); cfg.runsAtOnce([]string{"apply", "desktop"}) {
		t.Fatal("a config ran apply desktop at once")
	}
	w, _ := tesseractWorld(t)
	w.broker.Config.Tesseract.Stage = cfg.Tesseract.Stage
	s := w.session()
	for _, c := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"space", "apply", "x"}, 0, "staged tesseract space apply x"},
		{[]string{"set", "theme", "ember"}, 2, "not a desktop command"},
		{[]string{"list", "desktop"}, 0, "fake tesseract list desktop"},
	} {
		var stdout, stderr bytes.Buffer
		code, err := brokerwire.Call(s.Socket, brokerwire.Request{Op: "tesseract", Args: c.args, Dir: s.Worktree}, &stdout, &stderr)
		if err != nil || code != c.code || !strings.Contains(stdout.String()+stderr.String(), c.want) {
			t.Fatalf("%q: %d %v %q %q", c.args, code, err, stdout.String(), stderr.String())
		}
	}
	if got := readFile(t, filepath.Join(deployDir(s.Worktree), tesseractPending)); got != `["space","apply","x"]` {
		t.Fatalf("staged: %q", got)
	}
}

// With no config file the shim's split is today's.
func TestTesseractConfigDefaults(t *testing.T) {
	cfg, err := LoadConfig(filepath.Join(t.TempDir(), "none.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if p, err := cfg.launcherPath(); err != nil || p != launcherScript {
		t.Fatalf("launcher path %q %v", p, err)
	}
	for _, argv := range []string{"set theme ember", "register bind k c", "unregister plugin x", "apply desktop", "apply theme", "snapshot desktop", "restore desktop"} {
		if args := strings.Fields(argv); !cfg.stages(args) || cfg.runsAtOnce(args) {
			t.Errorf("%q is not staged", argv)
		}
	}
	if args := []string{"list", "desktop"}; !cfg.runsAtOnce(args) || cfg.stages(args) {
		t.Error("list desktop does not run at once")
	}
	path := filepath.Join(t.TempDir(), "config.toml")
	writeFile(t, path, "[launcher]\npath = \".config/hypr/b.sh\"\n[tesseract]\nstage = [\"apply desktop\"]\n")
	if cfg, err := LoadConfig(path); err != nil || cfg.Launcher.Path != ".config/hypr/b.sh" || len(cfg.Tesseract.Stage) != 1 {
		t.Fatalf("%+v %v", cfg, err)
	}
	writeFile(t, path, "[tesseract]\nrun = [\"apply desktop\"]\n")
	if _, err := LoadConfig(path); err == nil {
		t.Fatal("a config that runs apply desktop at once loaded")
	}
}
