package harness

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

// launcherScript is the one live file c3po harness launcher writes: the
// script Super+B runs. The source is the same path in the Session's
// worktree and the destination is the same path under the operator's home.
const launcherScript = ".config/hypr/launch-chromium-devtools.sh"

// launcherCommand is c3po harness launcher. It takes no arguments: the
// source and destination are fixed. Outside a Session there is no broker
// to ask.
func launcherCommand(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		fmt.Fprintf(stderr, "c3po harness launcher: takes no arguments; it writes %s from this Session's worktree\n", launcherScript)
		return 2
	}
	if brokerwire.Socket() == "" {
		fmt.Fprintln(stderr, "c3po harness launcher: not inside a harness Session; run it inside one, where the broker writes ~/"+launcherScript)
		return 1
	}
	return toBroker("launcher", nil, stdout, stderr)
}

// launcher writes the Session's worktree copy of launcherScript onto the
// operator's live one, mode 0755, outside the sandbox, and prints the live
// path. The source must be a regular file reached without a symlink; any
// other request is refused and nothing is written. The request is recorded
// as a run Step.
func (b *Broker) launcher(s *Session, req brokerwire.Request, stdout, stderr io.Writer) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	live := filepath.Join(b.Host.Home, launcherScript)
	detail := "launcher " + launcherScript + " -> " + live
	refuse := func(why string) int {
		fmt.Fprintf(stderr, "c3po: broker: %s\n", why)
		if err := refuseStep(s.ID, "run", detail, "launcher", why); err != nil {
			fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
		}
		return 2
	}
	if len(req.Args) > 0 {
		return refuse(fmt.Sprintf("launcher takes no source; the broker reads only %s in the Session's worktree, not %s", launcherScript, strings.Join(req.Args, " ")))
	}
	body, err := launcherSource(s.Worktree)
	if err != nil {
		return refuse(err.Error())
	}
	if err := writeExecutable(live, body); err != nil {
		return refuse(err.Error())
	}
	checks := []Check{{Name: "launcher", Result: "allowed"}, {Name: "write", Result: "passed", Detail: live}}
	if err := recordStep(s.ID, "run", "executed", detail, checks); err != nil {
		fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
	}
	fmt.Fprintln(stdout, live)
	return 0
}

// launcherSource reads launcherScript from the worktree. Neither the file
// nor a directory on the way to it may be a symlink, and it must be a
// regular file.
func launcherSource(worktree string) ([]byte, error) {
	root, err := filepath.EvalSymlinks(worktree)
	if err != nil {
		return nil, err
	}
	src := filepath.Join(root, launcherScript)
	info, err := os.Lstat(src)
	if err != nil {
		return nil, fmt.Errorf("no %s in this Session's worktree: %w", launcherScript, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s in this Session's worktree is not a regular file", launcherScript)
	}
	if real, err := filepath.EvalSymlinks(src); err != nil || real != src {
		return nil, fmt.Errorf("%s in this Session's worktree is reached through a symlink", launcherScript)
	}
	return os.ReadFile(src)
}

// writeExecutable replaces path with body, mode 0755, by a rename in its
// directory, which it makes when it is missing.
func writeExecutable(path string, body []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".launcher-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(body); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o755); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
