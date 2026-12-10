package harness

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

// themeWorld is a tesseractWorld whose Session's worktree holds a theme/
// with opacity 0.1, and whose home holds the installed theme with 0.5.
func themeWorld(t *testing.T) (*world, *Session) {
	t.Helper()
	w, _ := tesseractWorld(t)
	s := w.session()
	theme := filepath.Join(s.Worktree, themeSource)
	writeFile(t, filepath.Join(theme, "colors.toml"), "background = \"#000000\"\n")
	writeFile(t, filepath.Join(theme, "alacritty.toml"), "opacity = 0.1\n")
	writeFile(t, filepath.Join(theme, "hooks", "tesseract-theme"), "#!/bin/bash\n")
	if err := os.Chmod(filepath.Join(theme, "hooks", "tesseract-theme"), 0o755); err != nil {
		t.Fatal(err)
	}
	installed, current := installedThemes(w.home)
	writeFile(t, filepath.Join(installed, "alacritty.toml"), "opacity = 0.5\n")
	writeFile(t, filepath.Join(current, "alacritty.toml"), "opacity = 0.5\n")
	return w, s
}

func stageThemeRequest(t *testing.T, s *Session, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code, err := brokerwire.Call(s.Socket, brokerwire.Request{Op: "tesseract", Args: args, Dir: s.Worktree}, &stdout, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	return code, stdout.String(), stderr.String()
}

// The agent edits theme/ in its worktree and asks for tesseract apply
// theme. The broker copies those bytes into the deploy directory, stages
// apply theme <that copy>, keeps a diff and a copy of both installed
// themes, and prints a hash that covers the copy. Neither installed theme
// is written. An edit to the worktree after the stage does not reach the
// apply, which runs tesseract apply theme on the staged copy with the
// operator's environment and consumes the stage.
func TestTesseractApplyThemeStagesTheWorktreeTheme(t *testing.T) {
	w, s := themeWorld(t)
	code, out, errOut := stageThemeRequest(t, s, "apply", "theme")
	dir := deployDir(s.Worktree)
	pending := filepath.Join(dir, themePending)
	argv := readFile(t, filepath.Join(dir, tesseractPending))
	staged, err := themeStageBytes([]byte(argv), pending)
	if err != nil {
		t.Fatal(err)
	}
	hash := stageHash(staged)
	apply := "c3po harness tesseract apply --session " + s.ID + " --expect-hash " + hash
	if code != 0 || !strings.Contains(out, "sha256 "+hash+"; operator applies with: "+apply+"\n") {
		t.Fatalf("stage: %d %q %q", code, out, errOut)
	}
	if want := `["apply","theme","` + pending + `"]`; argv != want {
		t.Fatalf("argv %s, want %s", argv, want)
	}
	if got := readFile(t, filepath.Join(pending, "alacritty.toml")); got != "opacity = 0.1\n" {
		t.Fatalf("staged alacritty.toml: %q", got)
	}
	if info, err := os.Stat(filepath.Join(pending, "hooks", "tesseract-theme")); err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("staged hook: %v %v", info, err)
	}
	if diff := readFile(t, filepath.Join(dir, themeDiff)); !strings.Contains(diff, "-opacity = 0.5") || !strings.Contains(diff, "+opacity = 0.1") {
		t.Fatalf("diff: %s", diff)
	}
	installed, current := installedThemes(w.home)
	for _, path := range []string{
		filepath.Join(installed, "alacritty.toml"), filepath.Join(current, "alacritty.toml"),
		filepath.Join(dir, themeBackup, "alacritty.toml"), filepath.Join(dir, themeCurrentBackup, "alacritty.toml"),
	} {
		if got := readFile(t, path); got != "opacity = 0.5\n" {
			t.Fatalf("%s: %q", path, got)
		}
	}
	writeFile(t, filepath.Join(s.Worktree, themeSource, "alacritty.toml"), "opacity = 0.9\n")
	var stdout, stderr bytes.Buffer
	if code := w.broker.tesseractApply(s.ID, hash, &stdout, &stderr); code != 0 {
		t.Fatalf("apply: %d %s %s", code, stdout.String(), stderr.String())
	}
	if !strings.HasPrefix(stdout.String(), "apply theme "+pending+"\nfake tesseract apply theme "+pending+"\n") ||
		!strings.Contains(stdout.String(), "broker=none") {
		t.Fatalf("apply ran: %q", stdout.String())
	}
	for _, path := range []string{filepath.Join(dir, tesseractPending), pending} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("the applied stage is still at %s: %v", path, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, tesseractHyprBackup)); !os.IsNotExist(err) {
		t.Fatalf("a theme apply kept a Hypr backup: %v", err)
	}
}

// A staged theme file changed after the operator's review changes the
// hash: the apply with the reviewed hash runs nothing and names the
// current one.
func TestTesseractApplyThemePinsTheStagedFiles(t *testing.T) {
	w, s := themeWorld(t)
	if code, out, errOut := stageThemeRequest(t, s, "apply", "theme"); code != 0 {
		t.Fatalf("stage: %d %q %q", code, out, errOut)
	}
	dir := deployDir(s.Worktree)
	pending := filepath.Join(dir, themePending)
	argv := readFile(t, filepath.Join(dir, tesseractPending))
	reviewed, err := themeStageBytes([]byte(argv), pending)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(pending, "alacritty.toml"), "opacity = 0.0\n")
	now, err := themeStageBytes([]byte(argv), pending)
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := w.broker.tesseractApply(s.ID, stageHash(reviewed), &stdout, &stderr)
	if code == 0 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "sha256 "+stageHash(now)) {
		t.Fatalf("stale apply: %d %q %q", code, stdout.String(), stderr.String())
	}
	if _, err := os.Stat(filepath.Join(w.run, "tesseract-desktop")); !os.IsNotExist(err) {
		t.Fatalf("tesseract ran: %v", err)
	}
	assertRefused(t, s, "run", "tesseract")
}

// apply theme names no directory, and a worktree without a theme, or with
// a symlink in it, stages nothing.
func TestTesseractApplyThemeReadsOnlyTheWorktreeTheme(t *testing.T) {
	_, s := themeWorld(t)
	if code, _, errOut := stageThemeRequest(t, s, "apply", "theme", "/etc"); code != 2 || !strings.Contains(errOut, "takes no directory") {
		t.Fatalf("a named directory: %d %q", code, errOut)
	}
	if err := os.Symlink("/etc/passwd", filepath.Join(s.Worktree, themeSource, "passwd")); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := stageThemeRequest(t, s, "apply", "theme"); code == 0 || !strings.Contains(errOut, "not a regular file") {
		t.Fatalf("a symlink: %d %q", code, errOut)
	}
	if err := os.RemoveAll(filepath.Join(s.Worktree, themeSource)); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := stageThemeRequest(t, s, "apply", "theme"); code != 2 || !strings.Contains(errOut, "no theme/") {
		t.Fatalf("no theme: %d %q", code, errOut)
	}
	if _, err := os.Stat(filepath.Join(deployDir(s.Worktree), tesseractPending)); !os.IsNotExist(err) {
		t.Fatalf("a refused request staged: %v", err)
	}
	assertRefused(t, s, "run", "tesseract")
}

// watch goes to the broker like inbox and read: outside a Session it is
// refused as such, not as an unknown command, and inside one the broker
// answers it.
func TestWatchGoesToTheBroker(t *testing.T) {
	t.Setenv(brokerwire.SocketEnv, "")
	t.Setenv(brokerwire.RootSocketEnv, "")
	for _, args := range [][]string{{"watch", "1"}, {"watch", "jfdi", "1"}} {
		var stdout, stderr bytes.Buffer
		code := Run(args, &stdout, &stderr)
		if code != 1 || !strings.Contains(stderr.String(), "not inside a harness Session") || strings.Contains(stderr.String(), "unknown command") {
			t.Fatalf("%q outside a Session: %d %q", args, code, stderr.String())
		}
	}
	w := newWorld(t)
	s := w.session()
	t.Setenv(brokerwire.SocketEnv, s.Socket)
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"watch", "jfdi"}, &stdout, &stderr); code != 2 || !strings.Contains(stderr.String(), "usage: c3po harness watch jfdi <request>") {
		t.Fatalf("watch jfdi in a Session: %d %q", code, stderr.String())
	}
}
