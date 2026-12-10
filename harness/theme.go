package harness

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

// themeSource is the tesseract theme directory in a Session's worktree that
// tesseract apply theme stages. The agent never names it.
const themeSource = "theme"

// The files a theme stage keeps in the Session's deploy directory beside
// tesseractPending: the staged theme, a diff against the installed theme,
// and copies of the installed and the current theme kept before the first
// stage.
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

// stageTheme stages tesseract apply theme with the Session's own theme/:
// it copies the worktree's theme directory into the deploy directory and
// stages the argv apply theme <that copy>, so the apply writes the bytes
// the agent edited, never the main checkout's. It writes a diff against
// the installed theme, keeps a copy of both installed themes unless one is
// already kept, prints the SHA-256 that covers the argv and every staged
// file, and copies the apply line to the operator's clipboard. Neither
// installed theme is written. The caller holds b.mu.
func (b *Broker) stageTheme(s *Session, req brokerwire.Request, dir string, refuse func(string, int) int, stdout, stderr io.Writer) int {
	if len(req.Args) != 2 {
		return refuse(fmt.Sprintf("apply theme takes no directory; the broker stages only %s/ in this Session's worktree, not %s", themeSource, strings.Join(req.Args[2:], " ")), 2)
	}
	src, err := themeSourceDir(s.Worktree)
	if err != nil {
		return refuse(err.Error(), 2)
	}
	pending := filepath.Join(dir, themePending)
	if err := copyThemeTree(src, pending); err != nil {
		return refuse(err.Error(), 1)
	}
	argv, err := json.Marshal([]string{"apply", "theme", pending})
	if err != nil {
		return refuse(err.Error(), 1)
	}
	staged, err := themeStageBytes(argv, pending)
	if err != nil {
		return refuse(err.Error(), 1)
	}
	argvPath := filepath.Join(dir, tesseractPending)
	if err := writePrivate(argvPath, argv); err != nil {
		return refuse(err.Error(), 1)
	}
	installed, current := installedThemes(b.Host.Home)
	if err := keepThemeDiff(installed, pending, dir); err != nil {
		return refuse(err.Error(), 1)
	}
	if err := keepThemeBackups(installed, current, dir); err != nil {
		return refuse(err.Error(), 1)
	}
	detail := "stage tesseract apply theme from " + src
	checks := []Check{{Name: "tesseract", Result: "allowed"}, {Name: "stage", Result: "passed", Detail: pending}, lever(leverReversible)}
	if err := recordStep(s.ID, "run", "executed", detail, checks); err != nil {
		fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
	}
	hash := stageHash(staged)
	apply := fmt.Sprintf("c3po harness tesseract apply --session %s --expect-hash %s", s.ID, hash)
	fmt.Fprintf(stdout, "staged tesseract apply theme from %s in %s, sha256 %s; operator applies with: %s\n", src, pending, hash, apply)
	b.copyApplyLine(apply, stderr)
	return 0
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

// themeEntry is one staged theme file in the bytes a theme stage's hash
// covers.
type themeEntry struct {
	Path   string `json:"path"`
	Mode   string `json:"mode"`
	SHA256 string `json:"sha256"`
}

// themeStageBytes are the bytes a theme stage's hash covers: the staged
// argv, then a JSON list of every file under the staged theme with its
// mode and SHA-256, so an edit to the staged copy after review changes the
// hash. A symlink or any other kind of file is refused.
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
// when there is none, to the staged one.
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
