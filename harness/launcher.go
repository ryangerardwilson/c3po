package harness

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

// launcherScript is the one live file c3po harness launcher stages and
// launcher apply writes: the script Super+B runs. The source is the same path in the Session's
// worktree and the destination is the same path under the operator's home.
const launcherScript = ".config/hypr/launch-chromium-devtools.sh"

// The files a launcher stage writes in the Session's deploy directory: the
// staged bytes, a unified diff against the live script, and a backup of the
// live script.
const (
	launcherPending = "launcher.pending"
	launcherDiff    = "launcher.diff"
	launcherBackup  = "launcher.backup"
)

// launcherCommand is c3po harness launcher. Inside a Session it takes no
// arguments: the broker stages the worktree's script for the operator.
// Outside one, apply --session <id> is the operator writing that stage onto
// the live script.
func launcherCommand(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "apply" {
		return operatorApply("launcher", args, stderr, func(b *Broker, id string) int {
			return b.launcherApply(id, stdout, stderr)
		})
	}
	if len(args) > 0 {
		fmt.Fprintf(stderr, "c3po harness launcher: takes no arguments; it stages %s from this Session's worktree\n", launcherScript)
		return 2
	}
	if brokerwire.Socket() == "" {
		fmt.Fprintln(stderr, "c3po harness launcher: not inside a harness Session; run it inside one, where the broker stages ~/"+launcherScript+", then apply it with c3po harness launcher apply --session <id>")
		return 1
	}
	return toBroker("launcher", nil, stdout, stderr)
}

// launcher stages the Session's worktree copy of launcherScript for the
// operator, outside the sandbox: the bytes, a unified diff against the live
// script, and a backup of the live script go in the Session's deploy
// directory, and the live script is not written. The source must be a
// regular file reached without a symlink; any other request is refused and
// nothing is written. The request is recorded as a run Step whose lever is
// reversible.
func (b *Broker) launcher(s *Session, req brokerwire.Request, stdout, stderr io.Writer) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	live := filepath.Join(b.Host.Home, launcherScript)
	detail := "stage launcher " + launcherScript + " for " + live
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
	dir, err := makeDeployDir(s.Worktree)
	if err != nil {
		return refuse(err.Error())
	}
	pending := filepath.Join(dir, launcherPending)
	if err := writePrivate(pending, body); err != nil {
		return refuse(err.Error())
	}
	diff, err := unifiedDiff(live, pending)
	if err == nil {
		err = writePrivate(filepath.Join(dir, launcherDiff), diff)
	}
	if err == nil {
		err = backupFile(live, filepath.Join(dir, launcherBackup))
	}
	if err != nil {
		_ = os.Remove(pending)
		return refuse(err.Error())
	}
	checks := []Check{{Name: "launcher", Result: "allowed"}, {Name: "stage", Result: "passed", Detail: pending}, lever(leverReversible)}
	if err := recordStep(s.ID, "run", "executed", detail, checks); err != nil {
		fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
	}
	fmt.Fprintf(stdout, "staged %s; operator applies with: c3po harness launcher apply --session %s\n", pending, s.ID)
	return 0
}

// launcherApply is the operator's c3po harness launcher apply --session
// <id>. It reads only the bytes the broker staged for that Session, keeps a
// backup of the live script, writes the stage onto it, mode 0755, and
// prints the live path. Nothing staged is a refusal. It is a run Step on
// the Session whose lever is reversible.
func (b *Broker) launcherApply(id string, stdout, stderr io.Writer) int {
	live := filepath.Join(b.Host.Home, launcherScript)
	detail := "apply launcher " + live
	s, err := stagedSession(id)
	if err != nil {
		fmt.Fprintln(stderr, "c3po harness launcher apply:", err)
		return 1
	}
	refuse := func(why string) int {
		fmt.Fprintln(stderr, "c3po harness launcher apply:", why)
		if err := refuseStep(s.ID, "run", detail, "launcher", why); err != nil {
			fmt.Fprintf(stderr, "c3po: record: %s\n", err)
		}
		return 1
	}
	dir := deployDir(s.Worktree)
	body, err := readStaged(filepath.Join(dir, launcherPending))
	if err != nil {
		return refuse(err.Error())
	}
	backup := filepath.Join(dir, launcherBackup)
	if err := backupFile(live, backup); err != nil {
		return refuse(err.Error())
	}
	if err := writeExecutable(live, body); err != nil {
		return refuse(err.Error())
	}
	checks := []Check{{Name: "launcher", Result: "allowed"}, {Name: "write", Result: "passed", Detail: live}, lever(leverReversible)}
	if err := recordStep(s.ID, "run", "executed", detail, checks); err != nil {
		fmt.Fprintf(stderr, "c3po: record: %s\n", err)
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
