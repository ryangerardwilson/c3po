package harness

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ryangerardwilson/c3po/clippy"
	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

// A broker operation is executed only when it names its lever: verified,
// when the broker checked the outcome (a merge whose checks passed on the
// merged result, a gh pr merge re-read as MERGED) or the effect is a fixed
// read-only command (a gh read or run watch, tesseract list desktop), or
// reversible, when it is a content-bearing change the broker did not judge
// and can be undone: a commit on the Session's branch, a stage, an apply
// that kept a backup, gh pr create, or a merge that failed and was
// reversed. An operation with no lever is not executed; it is staged in the
// Session's deploy directory for the operator to apply.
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

// stageHash is the SHA-256 of the exact staged bytes, in lowercase hex. A
// stage prints it and an apply must be given it back.
func stageHash(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

var stageHashRE = regexp.MustCompile(`^[0-9a-f]{64}$`)

// parseApply is the session id and expected hash of apply --session <id>
// --expect-hash <sha256>.
func parseApply(command string, args []string) (string, string, error) {
	if len(args) != 5 || args[0] != "apply" || args[1] != "--session" || args[2] == "" || strings.HasPrefix(args[2], "-") ||
		args[3] != "--expect-hash" {
		return "", "", fmt.Errorf("usage: c3po harness %s apply --session <id> --expect-hash <sha256>", command)
	}
	if !stageHashRE.MatchString(args[4]) {
		return "", "", fmt.Errorf("--expect-hash %q is not 64 lowercase hex digits", args[4])
	}
	return args[2], args[4], nil
}

// operatorApply runs apply for the operator, outside every Session: it
// refuses inside one, where the agent would be approving its own stage.
func operatorApply(command string, args []string, stderr io.Writer, apply func(b *Broker, id, hash string) int) int {
	if brokerwire.Socket() != "" {
		fmt.Fprintf(stderr, "c3po harness %s apply: the operator applies a stage outside every Session\n", command)
		return 1
	}
	id, hash, err := parseApply(command, args)
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 2
	}
	b, err := NewBroker()
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 1
	}
	return apply(b, id, hash)
}

// checkStageHash refuses staged bytes whose hash is not the one the
// operator reviewed, and names the hash they have now.
func checkStageHash(body []byte, want string) error {
	if got := stageHash(body); got != want {
		return fmt.Errorf("the stage changed since it was reviewed: sha256 %s, not --expect-hash %s; nothing was applied", got, want)
	}
	return nil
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

// copyApplyLine puts line, the apply command a stage printed, on the
// operator's clipboard with wl-copy, run outside the sandbox with the
// broker's environment, so its WAYLAND_DISPLAY. line is always the one the
// broker wrote, never agent text. Without a WAYLAND_DISPLAY there is no
// clipboard and nothing is said; otherwise it says on stderr whether the
// line was copied. A failed copy never fails the stage.
func (b *Broker) copyApplyLine(line string, stderr io.Writer) {
	env := operatorEnv(b.Env)
	if envValue(env, "WAYLAND_DISPLAY") == "" {
		return
	}
	bin, err := agentBinary("wl-copy", envValue(env, "PATH"))
	if err == nil {
		err = clippy.WLCopy{Bin: bin, Env: env}.Copy(line, nil)
	}
	if err != nil {
		fmt.Fprintf(stderr, "c3po: broker: the apply line was not copied: %v\n", err)
		return
	}
	fmt.Fprintln(stderr, "c3po: broker: the apply line is on the clipboard")
}
