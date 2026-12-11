package harness

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

// fakeThemeTesseract is tesseract apply theme <dir> that writes every file
// of dir onto the installed and the current theme, and exits 7 after the
// first when dir holds a file named fail. Any other command exits 9.
const fakeThemeTesseract = `#!/bin/sh
echo "fake tesseract $*"
echo "home=$HOME broker=${C3PO_BROKER:-none}"
[ "$1 $2" = "apply theme" ] || exit 9
for dest in "$HOME/.config/omarchy/themes/tesseract" "$HOME/.local/state/omarchy/current/theme"; do
	mkdir -p "$dest" && cp -R "$3/." "$dest/" || exit 6
	echo "wrote $dest"
	[ -e "$3/fail" ] && exit 7
done
exit 0
`

// themeWorld is a tesseractWorld whose tesseract writes themes, whose
// Session's worktree holds a theme/ with opacity 0.1, and whose home holds
// the installed theme with 0.5.
func themeWorld(t *testing.T) (*world, *Session) {
	t.Helper()
	w, fake := tesseractWorld(t)
	if err := os.WriteFile(fake, []byte(fakeThemeTesseract), 0o755); err != nil {
		t.Fatal(err)
	}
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

func themeRequest(t *testing.T, s *Session, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code, err := brokerwire.Call(s.Socket, brokerwire.Request{Op: "tesseract", Args: args, Dir: s.Worktree}, &stdout, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	return code, stdout.String(), stderr.String()
}

// assertThemeOpacity fails unless both installed themes' alacritty.toml
// set opacity.
func assertThemeOpacity(t *testing.T, w *world, opacity string) {
	t.Helper()
	installed, current := installedThemes(w.home)
	for _, dir := range []string{installed, current} {
		if got := readFile(t, filepath.Join(dir, "alacritty.toml")); got != "opacity = "+opacity+"\n" {
			t.Fatalf("%s/alacritty.toml: %q, want opacity %s", dir, got, opacity)
		}
	}
}

var themeHashRE = regexp.MustCompile(`sha256 [0-9a-f]{64}; the backup is kept in `)

// The agent edits theme/ in its worktree and runs tesseract apply theme.
// The broker copies those bytes into the deploy directory, keeps a diff
// and a copy of both installed themes, and runs tesseract apply theme on
// the copy outside the sandbox, so both installed themes are written in
// the same request. It prints what it wrote and where the backup is, and
// no line for the operator. A second apply writes the new bytes and keeps
// the backup from before the first.
func TestTesseractApplyThemeAppliesTheWorktreeTheme(t *testing.T) {
	w, s := themeWorld(t)
	code, out, errOut := themeRequest(t, s, "apply", "theme")
	dir := deployDir(s.Worktree)
	pending := filepath.Join(dir, themePending)
	installed, current := installedThemes(w.home)
	if code != 0 || !strings.Contains(out, "fake tesseract apply theme "+pending+"\n") || !strings.Contains(out, "broker=none") ||
		!strings.Contains(out, "wrote "+installed+"\nwrote "+current+"\n") || !themeHashRE.MatchString(out) {
		t.Fatalf("apply theme: %d %q %q", code, out, errOut)
	}
	if strings.Contains(out+errOut, "operator") || strings.Contains(out+errOut, "c3po harness tesseract apply") {
		t.Fatalf("apply theme asked the operator: %q %q", out, errOut)
	}
	assertThemeOpacity(t, w, "0.1")
	if info, err := os.Stat(filepath.Join(installed, "hooks", "tesseract-theme")); err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("installed hook: %v %v", info, err)
	}
	if diff := readFile(t, filepath.Join(dir, themeDiff)); !strings.Contains(diff, "-opacity = 0.5") || !strings.Contains(diff, "+opacity = 0.1") {
		t.Fatalf("diff: %s", diff)
	}
	for _, path := range []string{filepath.Join(dir, tesseractPending), pending, filepath.Join(dir, tesseractHyprBackup)} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("a theme apply left %s: %v", path, err)
		}
	}
	writeFile(t, filepath.Join(s.Worktree, themeSource, "alacritty.toml"), "opacity = 0.9\n")
	if code, out, errOut := themeRequest(t, s, "apply", "theme"); code != 0 {
		t.Fatalf("second apply theme: %d %q %q", code, out, errOut)
	}
	assertThemeOpacity(t, w, "0.9")
	for _, path := range []string{filepath.Join(dir, themeBackup, "alacritty.toml"), filepath.Join(dir, themeCurrentBackup, "alacritty.toml")} {
		if got := readFile(t, path); got != "opacity = 0.5\n" {
			t.Fatalf("%s: %q", path, got)
		}
	}
}

// A tesseract apply theme that fails after writing the installed theme
// leaves both themes as they were, and says so.
func TestTesseractApplyThemeFailureLeavesThePreviousTheme(t *testing.T) {
	w, s := themeWorld(t)
	writeFile(t, filepath.Join(s.Worktree, themeSource, "fail"), "")
	code, out, errOut := themeRequest(t, s, "apply", "theme")
	installed, _ := installedThemes(w.home)
	if code != 7 || !strings.Contains(out, "wrote "+installed+"\n") || !strings.Contains(errOut, "exited 7; the previous theme is left in") {
		t.Fatalf("failed apply: %d %q %q", code, out, errOut)
	}
	assertThemeOpacity(t, w, "0.5")
	for _, name := range []string{"colors.toml", "fail", filepath.Join("hooks", "tesseract-theme")} {
		if _, err := os.Stat(filepath.Join(installed, name)); !os.IsNotExist(err) {
			t.Fatalf("a failed apply left %s: %v", name, err)
		}
	}
}

// A theme apply does not reach any other desktop command: apply desktop in
// the same Session is still only staged, stays staged across the theme
// apply, and c3po harness tesseract apply inside the Session refuses it.
// A theme stage left by an older c3po is refused by the operator's apply.
func TestTesseractApplyThemeLeavesDesktopToTheOperator(t *testing.T) {
	w, s := themeWorld(t)
	hash := stageHash([]byte(`["apply","desktop"]`))
	code, out, errOut := themeRequest(t, s, "apply", "desktop")
	if code != 0 || !strings.Contains(out, "operator applies with: c3po harness tesseract apply --session "+s.ID+" --expect-hash "+hash) {
		t.Fatalf("apply desktop: %d %q %q", code, out, errOut)
	}
	if code, out, errOut := themeRequest(t, s, "apply", "theme"); code != 0 {
		t.Fatalf("apply theme: %d %q %q", code, out, errOut)
	}
	pending := filepath.Join(deployDir(s.Worktree), tesseractPending)
	if got := readFile(t, pending); got != `["apply","desktop"]` {
		t.Fatalf("the desktop stage after a theme apply: %q", got)
	}
	if got := readFile(t, filepath.Join(w.home, ".config", "hypr", "hyprland.lua")); got != "-- main\n" {
		t.Fatalf("hyprland.lua: %q", got)
	}
	t.Setenv(brokerwire.SocketEnv, s.Socket)
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"tesseract", "apply", "--session", s.ID, "--expect-hash", hash}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "outside every Session") {
		t.Fatalf("apply inside the Session: %d %q %q", code, stdout.String(), stderr.String())
	}
	if got := readFile(t, pending); got != `["apply","desktop"]` {
		t.Fatalf("the desktop stage after a refused apply: %q", got)
	}
	theme := []byte(`["apply","theme","` + filepath.Join(deployDir(s.Worktree), themePending) + `"]`)
	writeFile(t, pending, string(theme))
	stdout.Reset()
	stderr.Reset()
	if code := w.broker.tesseractApply(s.ID, stageHash(theme), &stdout, &stderr); code != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "holds a theme stage") {
		t.Fatalf("an old theme stage: %d %q %q", code, stdout.String(), stderr.String())
	}
}

// apply theme names no directory, and a worktree without a theme, or with
// a symlink in it, writes nothing.
func TestTesseractApplyThemeReadsOnlyTheWorktreeTheme(t *testing.T) {
	w, s := themeWorld(t)
	if code, _, errOut := themeRequest(t, s, "apply", "theme", "/etc"); code != 2 || !strings.Contains(errOut, "takes no directory") {
		t.Fatalf("a named directory: %d %q", code, errOut)
	}
	if err := os.Symlink("/etc/passwd", filepath.Join(s.Worktree, themeSource, "passwd")); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := themeRequest(t, s, "apply", "theme"); code == 0 || !strings.Contains(errOut, "not a regular file") {
		t.Fatalf("a symlink: %d %q", code, errOut)
	}
	if err := os.RemoveAll(filepath.Join(s.Worktree, themeSource)); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := themeRequest(t, s, "apply", "theme"); code != 2 || !strings.Contains(errOut, "no theme/") {
		t.Fatalf("no theme: %d %q", code, errOut)
	}
	assertThemeOpacity(t, w, "0.5")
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
