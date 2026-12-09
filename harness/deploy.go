package harness

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

// A broker operation is executed only when it names its lever: verified,
// when the broker checked the request against a fixed rule before it ran,
// or reversible, when nothing live was written or a backup was kept. An
// operation with no lever is not executed; it is staged in the Session's
// deploy directory for the operator to apply.
const (
	leverVerified   = "verified"
	leverReversible = "reversible"
)

// lever is the Check that names an executed Step's lever.
func lever(kind string) Check {
	return Check{Name: "lever", Result: "passed", Detail: kind}
}

// deployDir holds what a Session staged for the operator. It sits beside the
// worktree in the Session's directory, which the sandbox cannot write.
func deployDir(worktree string) string {
	return filepath.Join(filepath.Dir(worktree), "deploy")
}

// makeDeployDir makes the Session's deploy directory, mode 0700, and
// refuses one that is not a plain directory.
func makeDeployDir(worktree string) (string, error) {
	dir := deployDir(worktree)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a directory", dir)
	}
	return dir, os.Chmod(dir, 0o700)
}

// writePrivate replaces path with body, mode 0600, by a rename in its
// directory.
func writePrivate(path string, body []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".stage-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(body); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// readStaged reads a file the broker staged. It must be a regular file.
func readStaged(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("nothing is staged at %s", path)
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	return os.ReadFile(path)
}

// unifiedDiff is a unified diff from the live file, or /dev/null when there
// is none, to the staged one.
func unifiedDiff(live, staged string) ([]byte, error) {
	from := live
	if _, err := os.Lstat(live); err != nil {
		from = os.DevNull
	}
	cmd := exec.Command("git", "diff", "--no-index", "--no-color", "--", from, staged)
	cmd.Env = gitEnv()
	out, err := cmd.Output()
	var exit *exec.ExitError
	if err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 1) {
		return nil, fmt.Errorf("diff %s %s: %v", from, staged, err)
	}
	return out, nil
}

// backupFile copies path to backup when path exists, and removes a stale
// backup when it does not.
func backupFile(path, backup string) error {
	body, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if err := os.Remove(backup); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if err != nil {
		return err
	}
	return writePrivate(backup, body)
}

// backupTree copies the directory src to dst once: when dst exists it is
// the backup already kept and is left alone. A missing src is nothing to
// keep. Symlinks are copied as symlinks.
func backupTree(src, dst string) error {
	if _, err := os.Lstat(dst); err == nil {
		return nil
	}
	src, err := filepath.EvalSymlinks(src)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	tmp := dst + ".partial"
	_ = os.RemoveAll(tmp)
	err = filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		to := filepath.Join(tmp, rel)
		switch {
		case info.IsDir():
			return os.MkdirAll(to, 0o700)
		case info.Mode()&os.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(target, to)
		case info.Mode().IsRegular():
			body, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			return os.WriteFile(to, body, info.Mode().Perm())
		}
		return nil
	})
	if err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

// parseApply is the session id of apply --session <id>.
func parseApply(command string, args []string) (string, error) {
	if len(args) != 3 || args[0] != "apply" || args[1] != "--session" || args[2] == "" || strings.HasPrefix(args[2], "-") {
		return "", fmt.Errorf("usage: c3po harness %s apply --session <id>", command)
	}
	return args[2], nil
}

// operatorApply runs apply for the operator, outside every Session: it
// refuses inside one, where the agent would be approving its own stage.
func operatorApply(command string, args []string, stderr io.Writer, apply func(*Broker, string) int) int {
	id, err := parseApply(command, args)
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 2
	}
	if brokerwire.Socket() != "" {
		fmt.Fprintf(stderr, "c3po harness %s apply: the operator applies a stage outside every Session\n", command)
		return 1
	}
	b, err := NewBroker()
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 1
	}
	return apply(b, id)
}

// stagedSession is the Session an operator apply names, or why it cannot be
// used.
func stagedSession(id string) (*Session, error) {
	s, err := loadSession(id)
	if err != nil {
		return nil, err
	}
	if s.Worktree == "" {
		return nil, fmt.Errorf("session %s has no worktree", id)
	}
	return s, nil
}
