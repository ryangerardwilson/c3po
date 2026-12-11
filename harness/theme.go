package harness

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

// themeSource is the tesseract theme directory in a Session's worktree that
// tesseract apply theme applies. The agent never names it.
const themeSource = "theme"

// The files a theme apply keeps in the Session's deploy directory: the
// copy it applies, removed afterward, a diff against the installed theme,
// and copies of the installed and the current theme kept before the first
// apply.
const (
	themePending       = "theme.pending"
	themeDiff          = "theme.diff"
	themeBackup        = "theme.backup"
	themeCurrentBackup = "theme-current.backup"
)

// themeCommand reports whether argv is tesseract apply theme.
func themeCommand(argv []string) bool {
	return len(argv) >= 2 && argv[0] == "apply" && argv[1] == "theme"
}

// installedThemes are the two copies tesseract apply theme writes: the one
// install.sh copies theme/ to, and Omarchy's copy of the live theme, which
// Alacritty and the background read.
func installedThemes(home string) (installed, current string) {
	return filepath.Join(home, ".config", "omarchy", "themes", "tesseract"),
		filepath.Join(home, ".local", "state", "omarchy", "current", "theme")
}

// applyTheme applies the Session's own theme/ in the same request: it
// copies the worktree's theme directory into the deploy directory, writes
// a diff against the installed theme, keeps a copy of both installed
// themes unless one is already kept, and runs tesseract apply theme <that
// copy> outside the sandbox with the operator's environment in the home
// directory, so the bytes written are the ones the agent edited, never the
// main checkout's. A theme is only copied files and a background reload,
// so no operator apply line is printed; any other desktop command is still
// staged for the operator. A failed apply puts back every file it touched.
// The step records the SHA-256 over the argv and every copied file. The
// caller holds b.mu.
func (b *Broker) applyTheme(s *Session, req brokerwire.Request, dir string, refuse func(string, int) int, stdout, stderr io.Writer) int {
	if len(req.Args) != 2 {
		return refuse(fmt.Sprintf("apply theme takes no directory; the broker applies only %s/ in this Session's worktree, not %s", themeSource, strings.Join(req.Args[2:], " ")), 2)
	}
	src, err := themeSourceDir(s.Worktree)
	if err != nil {
		return refuse(err.Error(), 2)
	}
	pending := filepath.Join(dir, themePending)
	if err := copyThemeTree(src, pending); err != nil {
		return refuse(err.Error(), 1)
	}
	defer os.RemoveAll(pending)
	argv := []string{"apply", "theme", pending}
	body, err := json.Marshal(argv)
	if err != nil {
		return refuse(err.Error(), 1)
	}
	staged, err := themeStageBytes(body, pending)
	if err != nil {
		return refuse(err.Error(), 1)
	}
	installed, current := installedThemes(b.Host.Home)
	if err := keepThemeDiff(installed, pending, dir); err != nil {
		return refuse(err.Error(), 1)
	}
	if err := keepThemeBackups(installed, current, dir); err != nil {
		return refuse(err.Error(), 1)
	}
	before, err := snapshotTheme(pending, installed, current)
	if err != nil {
		return refuse(err.Error(), 1)
	}
	hash := stageHash(staged)
	code, err := b.runTesseract(argv, stdout, stderr)
	if err != nil {
		return refuse(err.Error(), 127)
	}
	detail := fmt.Sprintf("apply tesseract theme from %s, sha256 %s", src, hash)
	checks := []Check{{Name: "tesseract", Result: "allowed"}, exitCheck(code)}
	backups := fmt.Sprintf("%s and %s", filepath.Join(dir, themeBackup), filepath.Join(dir, themeCurrentBackup))
	if code != 0 {
		restore := Check{Name: "restore", Result: "passed"}
		if err := restoreTheme(before); err != nil {
			restore = Check{Name: "restore", Result: "failed", Detail: err.Error()}
			fmt.Fprintf(stderr, "c3po: broker: tesseract apply theme exited %d and the previous theme was not put back: %v; the backup is kept in %s\n", code, err, backups)
		} else {
			fmt.Fprintf(stderr, "c3po: broker: tesseract apply theme exited %d; the previous theme is left in %s and %s\n", code, installed, current)
		}
		checks = append(checks, restore)
	} else {
		fmt.Fprintf(stdout, "applied tesseract theme from %s, sha256 %s; the backup is kept in %s, the diff in %s\n", src, hash, backups, filepath.Join(dir, themeDiff))
	}
	if err := recordStep(s.ID, "run", "executed", detail, append(checks, lever(leverReversible))); err != nil {
		fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
	}
	return code
}

// themeFile is a file an apply theme may write, as it was before: its
// bytes and mode, or had false when it did not exist.
type themeFile struct {
	path string
	body []byte
	perm fs.FileMode
	had  bool
}

// snapshotTheme reads, under each destination, every file of the theme
// at pending, so a failed apply can put them back. A path that is neither
// a regular file nor missing is not a file the apply can write, and is
// left out.
func snapshotTheme(pending string, dests ...string) ([]themeFile, error) {
	var files []themeFile
	err := filepath.WalkDir(pending, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(pending, path)
		if err != nil {
			return err
		}
		for _, dest := range dests {
			f, ok, err := readThemeFile(filepath.Join(dest, rel))
			if err != nil {
				return err
			}
			if ok {
				files = append(files, f)
			}
		}
		return nil
	})
	return files, err
}

func readThemeFile(path string) (themeFile, bool, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return themeFile{path: path}, true, nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return themeFile{}, false, err
	}
	body, err := os.ReadFile(path)
	if err != nil {
		return themeFile{}, false, err
	}
	return themeFile{path: path, body: body, perm: info.Mode().Perm(), had: true}, true, nil
}

// restoreTheme puts every snapshotted file back as it was: a file that did
// not exist is removed, and one that changed is replaced by a rename in
// its directory. A file already as it was is not touched.
func restoreTheme(files []themeFile) error {
	var errs []error
	for _, f := range files {
		now, _, err := readThemeFile(f.path)
		switch {
		case err != nil:
			errs = append(errs, err)
		case !f.had:
			if err := os.Remove(f.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
				errs = append(errs, err)
			}
		case !now.had || now.perm != f.perm || !bytes.Equal(now.body, f.body):
			if err := writePrivate(f.path, f.body); err != nil {
				errs = append(errs, err)
			} else if err := os.Chmod(f.path, f.perm); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

// themeSourceDir is the worktree's theme directory. Neither it nor the
// worktree path below the root may be a symlink, and it must hold
// colors.toml.
func themeSourceDir(worktree string) (string, error) {
	root, err := filepath.EvalSymlinks(worktree)
	if err != nil {
		return "", err
	}
	src := filepath.Join(root, themeSource)
	info, err := os.Lstat(src)
	if err != nil {
		return "", fmt.Errorf("no %s/ in this Session's worktree: %w", themeSource, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s in this Session's worktree is not a directory", themeSource)
	}
	if _, err := os.Lstat(filepath.Join(src, "colors.toml")); err != nil {
		return "", fmt.Errorf("%s/ in this Session's worktree is not a tesseract theme: %w", themeSource, err)
	}
	return src, nil
}

// copyThemeTree replaces dst with a copy of the theme directory src,
// without .git. A file is 0755 when any execute bit is set and 0644
// otherwise; a symlink or any other kind of file is refused and dst is
// left as it was.
func copyThemeTree(src, dst string) error {
	tmp := dst + ".partial"
	_ = os.RemoveAll(tmp)
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		to := filepath.Join(tmp, rel)
		switch {
		case d.IsDir() && d.Name() == ".git":
			return filepath.SkipDir
		case d.IsDir():
			return os.MkdirAll(to, 0o700)
		case !d.Type().IsRegular():
			return fmt.Errorf("%s/%s in this Session's worktree is not a regular file", themeSource, rel)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(to, body, themeFileMode(info.Mode()))
	})
	if err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	if err := os.RemoveAll(dst); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

func themeFileMode(mode fs.FileMode) fs.FileMode {
	if mode.Perm()&0o111 != 0 {
		return 0o755
	}
	return 0o644
}

// themeEntry is one copied theme file in the bytes a theme apply's hash
// covers.
type themeEntry struct {
	Path   string `json:"path"`
	Mode   string `json:"mode"`
	SHA256 string `json:"sha256"`
}

// themeStageBytes are the bytes a theme apply's hash covers: the argv,
// then a JSON list of every file under the copied theme with its mode and
// SHA-256, so the step names exactly the bytes applied. A symlink or any
// other kind of file is refused.
func themeStageBytes(argv []byte, pending string) ([]byte, error) {
	var entries []themeEntry
	err := filepath.WalkDir(pending, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("%s is not a regular file", path)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(pending, path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(body)
		entries = append(entries, themeEntry{Path: filepath.ToSlash(rel), Mode: fmt.Sprintf("%04o", info.Mode().Perm()), SHA256: hex.EncodeToString(sum[:])})
		return nil
	})
	if err != nil {
		return nil, err
	}
	list, err := json.Marshal(entries)
	if err != nil {
		return nil, err
	}
	return append(append(append([]byte{}, argv...), '\n'), list...), nil
}

// keepThemeDiff writes a diff from the installed theme, or from nothing
// when there is none, to the copied one.
func keepThemeDiff(installed, pending, dir string) error {
	from := installed
	if _, err := os.Lstat(installed); err != nil {
		empty, err := os.MkdirTemp(dir, ".empty-*")
		if err != nil {
			return err
		}
		defer os.Remove(empty)
		from = empty
	}
	diff, err := unifiedDiff(from, pending)
	if err != nil {
		return err
	}
	return writePrivate(filepath.Join(dir, themeDiff), diff)
}

// keepThemeBackups keeps a copy of the installed and the current theme in
// the deploy directory unless one is already kept.
func keepThemeBackups(installed, current, dir string) error {
	if err := backupTree(installed, filepath.Join(dir, themeBackup)); err != nil {
		return fmt.Errorf("backup %s: %w", installed, err)
	}
	if err := backupTree(current, filepath.Join(dir, themeCurrentBackup)); err != nil {
		return fmt.Errorf("backup %s: %w", current, err)
	}
	return nil
}
